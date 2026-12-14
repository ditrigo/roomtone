package com.roomtone.app.ui

import android.net.Uri
import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.PlaylistAdd
import androidx.compose.material.icons.automirrored.filled.PlaylistPlay
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.MoreHoriz
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.WifiOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.util.UnstableApi
import coil3.compose.AsyncImage
import com.roomtone.app.R
import com.roomtone.app.data.ArtistCredit
import com.roomtone.app.data.Page
import com.roomtone.app.data.Track
import java.io.IOException

internal class Resource<T> {
    var data by mutableStateOf<T?>(null)
    var pending by mutableStateOf(true)
    var error by mutableStateOf<String?>(null)
    var generation by mutableIntStateOf(0)
        private set

    fun reload() {
        ++generation
    }
}

@Composable
internal fun <T> resource(key: Any, load: suspend () -> T): Resource<T> {
    val room = LocalRoom.current
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    val loader by rememberUpdatedState(load)
    val state = remember(key) { Resource<T>() }
    LaunchedEffect(state.generation, key, online) {
        if (!online && state.data != null) return@LaunchedEffect
        state.pending = true
        state.error = null
        try {
            state.data = loader()
        } catch (error: IOException) {
            state.error = localizedFailure(room.graph.context, error)
        } finally {
            state.pending = false
        }
    }
    return state
}

internal class Pagination<T>(val initial: Resource<Page<T>>) {
    var rest by mutableStateOf<Page<T>?>(null)
    var loading by mutableStateOf(false)
    var failure by mutableStateOf<String?>(null)
    val items: List<T>
        get() = rest?.items ?: initial.data?.items.orEmpty()
    val hasMore: Boolean
        get() = rest?.hasMore ?: initial.data?.hasMore ?: false
}

@Composable
internal fun <T> paginated(key: Any, load: suspend (offset: Int) -> Page<T>): Pair<Pagination<T>, () -> Unit> {
    val room = LocalRoom.current
    val initial = resource(key) { load(0) }
    val state = remember(key) { Pagination(initial) }
    return state to {
        if (!state.loading) {
            state.loading = true
            state.failure = null
            room.action {
                try {
                    val next = load(state.items.size)
                    state.rest = Page(state.items + next.items, next.hasMore)
                } catch (error: IOException) {
                    state.failure = localizedFailure(room.graph.context, error)
                } finally {
                    state.loading = false
                }
            }
        }
    }
}

@Composable
internal fun LoadingBlock() {
    Box(Modifier.fillMaxWidth().heightIn(min = 150.dp), contentAlignment = Alignment.Center) {
        CircularProgressIndicator(Modifier.size(29.dp), strokeWidth = 3.dp)
    }
}

@Composable
internal fun NoticeBlock(
    title: String,
    detail: String? = null,
    icon: ImageVector = Icons.Default.MusicNote,
    retry: (() -> Unit)? = null
) {
    Column(
        Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 28.dp).clip(RoundedCornerShape(16.dp))
            .background(PanelTone).padding(22.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Icon(icon, null, Modifier.size(31.dp), tint = AccentTone)
        Text(title, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center)
        detail?.let { Text(it, color = MutedTone, textAlign = TextAlign.Center) }
        retry?.let { OutlinedButton(onClick = it) { Text(stringResource(R.string.try_again)) } }
    }
}

@Composable
internal fun <T> Resource<T>.Show(empty: String? = null, content: @Composable (T) -> Unit) {
    val value = data
    when {
        value != null -> content(value)
        pending -> LoadingBlock()
        error != null -> NoticeBlock(stringResource(R.string.view_unavailable), error, Icons.Default.WifiOff, ::reload)
        else -> NoticeBlock(empty ?: stringResource(R.string.empty_view))
    }
}

@Composable
internal fun MoreButton(state: Pagination<*>, onClick: () -> Unit) {
    if (state.hasMore) {
        Column(Modifier.fillMaxWidth().padding(14.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            state.failure?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            OutlinedButton(onClick = onClick, enabled = !state.loading) {
                Text(stringResource(if (state.loading) R.string.loading else R.string.load_more))
            }
        }
    }
}

@Composable
internal fun Tabs(labels: List<String>, selected: Int, onSelect: (Int) -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 3.dp),
        horizontalArrangement = Arrangement.spacedBy(7.dp)
    ) {
        labels.forEachIndexed { index, label ->
            FilterChip(selected = index == selected, onClick = {
                onSelect(index)
            }, label = { Text(label, maxLines = 1) })
        }
    }
}

@Composable
internal fun Artwork(id: String, modifier: Modifier, size: Int = 320, round: Boolean = false) {
    val room = LocalRoom.current
    Box(
        modifier.clip(if (round) CircleShape else RoundedCornerShape(10.dp))
            .background(Brush.linearGradient(listOf(Color(0xFF684650), Color(0xFF352A42)))),
        contentAlignment = Alignment.Center
    ) {
        Icon(Icons.Default.Album, null, Modifier.size(if (size == 96) 23.dp else 40.dp), tint = Color(0xFFCA9BAA))
        val uri = room.graph.api.artworkUri(room.account, id, size)
        if (uri !=
            null
        ) {
            AsyncImage(
                uri,
                contentDescription = null,
                modifier = Modifier.matchParentSize(),
                contentScale = ContentScale.Crop
            )
        }
    }
}

@Composable
internal fun SectionLabel(title: String) {
    Text(
        title,
        Modifier.padding(start = 18.dp, top = 17.dp, bottom = 10.dp),
        style = MaterialTheme.typography.headlineSmall
    )
}

@Composable
internal fun FavoriteControl(kind: String, id: String, title: String, initial: Boolean, edited: () -> Unit = {}) {
    val room = LocalRoom.current
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    var starred by remember(id, initial) { mutableStateOf(initial) }
    var pending by remember(id) { mutableStateOf(false) }
    IconButton(enabled = online && !pending, onClick = {
        pending = true
        room.action {
            try {
                room.graph.api.favorite(kind, id, !starred)
                starred = !starred
                edited()
            } finally {
                pending = false
            }
        }
    }) {
        Icon(
            if (starred) Icons.Default.Favorite else Icons.Default.FavoriteBorder,
            stringResource(if (starred) R.string.favorite_remove else R.string.favorite_add, title),
            tint = if (starred) AccentTone else MutedTone
        )
    }
}

internal data class TrackAction(val label: String, val run: () -> Unit)

@OptIn(UnstableApi::class)
@Composable
internal fun TrackRow(
    track: Track,
    onPlay: () -> Unit,
    extra: List<TrackAction> = emptyList(),
    favoriteEdited: () -> Unit = {}
) {
    var show by remember(track.id) { mutableStateOf(false) }
    val scope = LocalRoom.current
    val playing by scope.graph.playback.view.collectAsStateWithLifecycle()
    Column {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 14.dp).defaultMinSize(minHeight = 60.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                Modifier.weight(1f).clip(RoundedCornerShape(7.dp)).clickable(onClick = onPlay).padding(vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Artwork(track.artworkId, Modifier.size(43.dp), size = 96)
                Column(Modifier.weight(1f).padding(start = 9.dp)) {
                    Text(
                        track.title,
                        style = MaterialTheme.typography.titleMedium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        color = if (playing.track?.id == track.id) AccentTone else MaterialTheme.colorScheme.onSurface
                    )
                    Text(
                        track.artist.ifBlank {
                            stringResource(R.string.unknown_artist)
                        },
                        color = MutedTone,
                        style = MaterialTheme.typography.bodySmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            Text(formatTime(track.durationMs), color = MutedTone, style = MaterialTheme.typography.labelSmall)
            FavoriteControl("tracks", track.id, track.title, track.favorite, favoriteEdited)
            IconButton(onClick = { show = true }) {
                Icon(Icons.Default.MoreHoriz, stringResource(R.string.more_actions_for, track.title))
            }
        }
        HorizontalDivider(Modifier.padding(horizontal = 17.dp), color = DividerTone)
    }
    if (show) TrackActions(track, extra) { show = false }
}

@OptIn(UnstableApi::class)
@Composable
private fun TrackActions(track: Track, extra: List<TrackAction>, close: () -> Unit) {
    val room = LocalRoom.current
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    val downloads by room.graph.offline.tracks.collectAsStateWithLifecycle()
    val saved = downloads.any { it.scope == room.account.scope && it.track.id == track.id }
    val spaceError = stringResource(R.string.download_space)
    var choosing by remember { mutableStateOf(false) }
    val noSimilar = stringResource(R.string.no_similar)
    val playingNext = stringResource(R.string.queue_next_notice)
    val queueAdded = stringResource(R.string.queue_added_notice)
    val queueFull = stringResource(R.string.queue_full)
    fun enqueue(next: Boolean) {
        if (room.graph.playback.enqueue(room.controller, track, next)) {
            room.notify(if (next) playingNext else queueAdded)
        } else {
            room.notify(queueFull)
        }
        close()
    }
    if (choosing) {
        val playlists = resource("track-playlists") { room.graph.api.playlists().filter { it.editable } }
        AlertDialog(
            onDismissRequest = close,
            title = { Text(stringResource(R.string.playlist_add_to)) },
            text = {
                playlists.Show { items ->
                    if (items.isEmpty()) {
                        Text(stringResource(R.string.playlist_create_first))
                    } else {
                        LazyColumn(Modifier.heightIn(max = 360.dp)) {
                            items(items, key = { it.id }) { playlist ->
                                TextButton(onClick = {
                                    room.action {
                                        room.graph.api.appendToPlaylist(playlist.id, listOf(track.id))
                                        room.notify(
                                            room.graph.context.getString(R.string.playlist_added_to, playlist.name)
                                        )
                                        close()
                                    }
                                }, modifier = Modifier.fillMaxWidth()) { Text(playlist.name) }
                            }
                        }
                    }
                }
            },
            confirmButton = { TextButton(onClick = close) { Text(stringResource(R.string.close)) } }
        )
    } else {
        AlertDialog(
            onDismissRequest = close,
            title = { Text(track.title) },
            text = {
                Column {
                    ArtistActions(track.artists, online, close)
                    ActionLine(stringResource(R.string.queue_play_next), Icons.AutoMirrored.Filled.PlaylistPlay) {
                        enqueue(true)
                    }
                    ActionLine(
                        stringResource(R.string.play_similar),
                        Icons.AutoMirrored.Filled.PlaylistAdd,
                        enabled = online
                    ) {
                        close()
                        room.action {
                            val next = room.graph.api.similar(track.id)
                            if (next.isEmpty()) {
                                room.notify(noSimilar)
                            } else {
                                room.graph.playback.play(
                                    room.controller,
                                    listOf(track.copy(albumGainDb = null)) + next,
                                    preserveOrder = true
                                )
                            }
                        }
                    }
                    ActionLine(stringResource(R.string.queue_add), Icons.AutoMirrored.Filled.PlaylistAdd) {
                        enqueue(false)
                    }
                    ActionLine(
                        stringResource(R.string.playlist_add_to),
                        Icons.AutoMirrored.Filled.PlaylistAdd,
                        enabled = online
                    ) {
                        choosing =
                            true
                    }
                    ActionLine(
                        stringResource(if (saved) R.string.download_remove else R.string.save_to_device),
                        Icons.Default.Download,
                        enabled =
                        saved || online
                    ) {
                        if (saved) {
                            room.graph.offline.remove(room.account, track)
                        } else if (room.graph.offline.hasSpace()) {
                            room.requestNotifications()
                            room.graph.offline.save(room.account, track)
                        } else {
                            room.notify(spaceError)
                        }
                        close()
                    }
                    if (track.albumId.isNotBlank()) {
                        ActionLine(stringResource(R.string.open_album), Icons.Default.Album, enabled = online) {
                            room.nav.navigate("album/${Uri.encode(track.albumId)}")
                            close()
                        }
                    }
                    extra.forEach { action ->
                        ActionLine(action.label, Icons.Default.MusicNote) {
                            action.run()
                            close()
                        }
                    }
                }
            },
            confirmButton = { TextButton(onClick = close) { Text(stringResource(R.string.close)) } }
        )
    }
}

@Composable
private fun ArtistActions(artists: List<ArtistCredit>, online: Boolean, close: () -> Unit) {
    val room = LocalRoom.current
    artists.forEach { artist ->
        ActionLine(artist.name, Icons.Default.MusicNote, enabled = online) {
            close()
            room.nav.navigate("artist/${Uri.encode(artist.id)}")
        }
    }
}

@Composable
internal fun ActionLine(label: String, icon: ImageVector, enabled: Boolean = true, onClick: () -> Unit) {
    TextButton(onClick = onClick, enabled = enabled, modifier = Modifier.fillMaxWidth()) {
        Row(
            Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Icon(icon, null, Modifier.size(20.dp))
            Text(label)
        }
    }
}

internal fun formatTime(ms: Long): String {
    val seconds = ms.coerceAtLeast(0) / 1000
    val hours = seconds / 3600
    val minutes = (seconds / 60) % 60
    val rest = (seconds % 60).toString().padStart(2, '0')
    return if (hours == 0L) "$minutes:$rest" else "$hours:${minutes.toString().padStart(2, '0')}:$rest"
}

@Composable
internal fun trackCountLabel(count: Int): String = pluralStringResource(R.plurals.track_count, count, count)
