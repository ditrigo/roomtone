package com.roomtone.app.ui

import android.net.Uri
import androidx.annotation.OptIn
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.util.UnstableApi
import com.roomtone.app.R
import com.roomtone.app.data.Album
import com.roomtone.app.data.Artist
import com.roomtone.app.data.Collection
import com.roomtone.app.data.RoomtoneApi
import com.roomtone.app.data.Track
import kotlinx.coroutines.delay

@OptIn(UnstableApi::class)
@Composable
fun HomeScreen() {
    val room = LocalRoom.current
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    if (!online) {
        TextButton(onClick = { room.nav.navigate("downloads") }, modifier = Modifier.padding(12.dp)) {
            Icon(Icons.Default.Download, null)
            Text(stringResource(R.string.downloads), Modifier.padding(start = 7.dp))
        }
        return
    }
    val home = resource("home") { room.graph.api.home() }
    home.Show { data ->
        if (data.newAlbums.isEmpty()) {
            Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                NoticeBlock(
                    stringResource(R.string.library_empty),
                    stringResource(
                        if (room.account.user.role == "admin") {
                            R.string.library_empty_admin
                        } else {
                            R.string.library_empty_listener
                        }
                    ),
                    retry = home::reload
                )
                ImportEntry()
            }
        } else {
            LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 20.dp)) {
                item {
                    SectionLabel(stringResource(R.string.listen_now))
                    PersonalMixButtons()
                    PlaySelection()
                    FeaturedAlbumRow(data.newAlbums.first())
                }
                if (data.recent.isNotEmpty()) {
                    item { SectionLabel(stringResource(R.string.recently_played)) }
                    itemsIndexed(data.recent) { index, track ->
                        TrackRow(track, { room.graph.playback.play(room.controller, data.recent, index) })
                    }
                }
                item {
                    SectionLabel(stringResource(R.string.recently_added))
                    AlbumStrip(data.newAlbums)
                }
                if (data.recent.isEmpty()) {
                    item {
                        SectionLabel(stringResource(R.string.recently_played))
                        NoticeBlock(
                            stringResource(R.string.nothing_played),
                            stringResource(R.string.history_empty_help)
                        )
                    }
                }
                item {
                    TextButton(onClick = { room.nav.navigate("downloads") }, modifier = Modifier.padding(12.dp)) {
                        Icon(Icons.Default.Download, null)
                        Text(stringResource(R.string.downloads), Modifier.padding(start = 7.dp))
                    }
                }
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun PersonalMixButtons() {
    val room = LocalRoom.current
    var loading by remember { mutableStateOf(false) }
    val empty = stringResource(R.string.no_tracks_to_play)
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 17.dp, vertical = 7.dp),
        horizontalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        listOf("flow" to R.string.my_radio, "daily" to R.string.daily_mix).forEach { (kind, label) ->
            val isFlow = kind == "flow"
            val colors = if (isFlow) {
                listOf(
                    Color(0xFF432836),
                    Color(0xFF78424C)
                )
            } else {
                listOf(Color(0xFF352A3D), Color(0xFF5C4A66))
            }
            Box(
                modifier = Modifier.weight(1f).clip(RoundedCornerShape(14.dp)).background(Brush.linearGradient(colors))
                    .clickable(enabled = !loading && room.controller != null, role = Role.Button, onClick = {
                        loading = true
                        room.action {
                            try {
                                val seed = room.graph.playback.view.value.track?.id.takeIf { isFlow }
                                val tracks = room.graph.api.mix(kind, listOfNotNull(seed))
                                if (tracks.isEmpty()) {
                                    room.notify(empty)
                                } else {
                                    room.graph.playback.play(
                                        room.controller,
                                        tracks,
                                        preserveOrder = true,
                                        flow =
                                        kind == "flow"
                                    )
                                }
                            } finally {
                                loading = false
                            }
                        }
                    })
            ) {
                Canvas(Modifier.matchParentSize()) {
                    val tint = if (isFlow) AccentTone else Color(0xFFDBBADA)
                    for (ring in 1..4) {
                        drawCircle(
                            tint.copy(alpha = 0.30f),
                            size.minDimension * ring / 6f,
                            Offset(size.width * 1.06f, size.height * 0.83f),
                            style = Stroke(width = 3.dp.toPx())
                        )
                    }
                }
                Column(
                    Modifier.fillMaxWidth().heightIn(min = 132.dp).padding(14.dp),
                    verticalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(stringResource(label), style = MaterialTheme.typography.titleLarge)
                    Icon(
                        Icons.Default.PlayArrow,
                        null,
                        Modifier.size(32.dp),
                        tint = if (isFlow) AccentTone else Color(0xFFEDD5EB)
                    )
                }
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun PlaySelection(selection: List<Track>? = null) {
    val room = LocalRoom.current
    var loading by remember { mutableStateOf(false) }
    val empty = stringResource(R.string.no_tracks_to_play)
    Button(
        modifier = Modifier.padding(horizontal = 17.dp, vertical = 6.dp),
        enabled = room.controller != null && !loading && selection?.isEmpty() != true,
        onClick = {
            loading = true
            room.action {
                try {
                    val tracks = selection ?: room.graph.api.playSelection(null)
                    if (tracks.isEmpty()) {
                        room.notify(
                            empty
                        )
                    } else {
                        room.graph.playback.play(room.controller, tracks, wholeCatalog = true)
                    }
                } finally {
                    loading = false
                }
            }
        }
    ) {
        Icon(Icons.Default.PlayArrow, null)
        Text(stringResource(R.string.play_all))
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun FeaturedAlbumRow(album: Album) {
    val room = LocalRoom.current
    Row(
        Modifier.fillMaxWidth().padding(
            horizontal = 17.dp
        ).clip(RoundedCornerShape(12.dp)).background(PanelTone).padding(9.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Row(
            Modifier.weight(1f).clickable { room.nav.navigate("album/${Uri.encode(album.id)}") },
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Artwork(album.artworkId, Modifier.size(48.dp), size = 96)
            Column {
                Text(
                    stringResource(R.string.album_featured),
                    style = MaterialTheme.typography.labelSmall,
                    color = MutedTone
                )
                Text(
                    album.title,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.titleSmall
                )
                Text(
                    album.artist,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.bodySmall,
                    color = MutedTone
                )
            }
        }
        IconButton(enabled = album.trackCount > 0 && room.controller != null, onClick = {
            room.action { room.graph.playback.play(room.controller, room.graph.api.album(album.id).tracks) }
        }) { Icon(Icons.Default.PlayArrow, stringResource(R.string.play_album)) }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun AlbumHero(album: Album, favoriteEdited: () -> Unit) {
    val room = LocalRoom.current
    Row(
        Modifier.padding(horizontal = 17.dp).fillMaxWidth().heightIn(min = 184.dp)
            .clip(RoundedCornerShape(17.dp))
            .background(Brush.linearGradient(listOf(Color(0xFF4D3243), Color(0xFF281F2B), Color(0xFF1D1721))))
            .padding(15.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                stringResource(R.string.album),
                style = MaterialTheme.typography.labelMedium,
                color = AccentTone
            )
            Text(
                album.title,
                style = MaterialTheme.typography.headlineMedium,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis
            )
            val artistLabel = listOfNotNull(
                album.artist.takeIf {
                    it.isNotBlank()
                },
                album.year.takeIf { it > 0 }?.toString()
            ).joinToString(" · ")
            val artistClick = if (album.artistId.isNotBlank()) {
                Modifier.clickable { room.nav.navigate("artist/${Uri.encode(album.artistId)}") }
            } else {
                Modifier
            }
            Text(artistLabel, artistClick, color = MutedTone, maxLines = 2, overflow = TextOverflow.Ellipsis)
            Row(verticalAlignment = Alignment.CenterVertically) {
                Button(enabled = album.trackCount > 0 && room.controller != null, onClick = {
                    room.graph.playback.play(room.controller, album.tracks)
                }) {
                    Icon(Icons.Default.PlayArrow, null, Modifier.size(20.dp))
                    Text(stringResource(R.string.play_album))
                }
                FavoriteControl("albums", album.id, album.title, album.favorite, favoriteEdited)
            }
        }
        Artwork(album.artworkId, Modifier.size(102.dp), size = 640)
    }
}

@Composable
internal fun CardArtwork(
    title: String,
    detail: String,
    artworkId: String,
    modifier: Modifier = Modifier,
    round: Boolean = false,
    onClick: () -> Unit
) {
    Column(modifier.clip(RoundedCornerShape(10.dp)).clickable(onClick = onClick)) {
        Artwork(artworkId, Modifier.fillMaxWidth().aspectRatio(1f), round = round)
        Text(
            title,
            Modifier.padding(top = 8.dp),
            style = MaterialTheme.typography.titleMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
        Text(
            detail,
            color = MutedTone,
            style = MaterialTheme.typography.bodySmall,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
    }
}

@Composable
internal fun AlbumStrip(albums: List<Album>) {
    val room = LocalRoom.current
    LazyRow(contentPadding = PaddingValues(horizontal = 18.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        items(albums) { album ->
            CardArtwork(album.title, album.artist, album.artworkId, Modifier.width(135.dp)) {
                room.nav.navigate("album/${Uri.encode(album.id)}")
            }
        }
    }
}

@Composable
private fun ArtistStrip(artists: List<Artist>) {
    val room = LocalRoom.current
    LazyRow(contentPadding = PaddingValues(horizontal = 18.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        items(artists) { artist ->
            CardArtwork(
                artist.name,
                trackCountLabel(artist.trackCount),
                artist.artworkId,
                Modifier.width(127.dp),
                round = true
            ) {
                room.nav.navigate("artist/${Uri.encode(artist.id)}")
            }
        }
    }
}

@Composable
fun LibraryScreen() {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val room = LocalRoom.current
    Column {
        Tabs(listOf(R.string.albums, R.string.artists, R.string.playlists).map { stringResource(it) }, tab) { tab = it }
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            TextButton(onClick = { room.nav.navigate("downloads") }) {
                Icon(Icons.Default.Download, null, Modifier.size(18.dp))
                Text(stringResource(R.string.downloads), Modifier.padding(start = 6.dp))
            }
            ImportEntry()
        }
        Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            TextButton(onClick = { room.nav.navigate("tracks") }) { Text(stringResource(R.string.catalog_all_tracks)) }
            TextButton(onClick = { room.nav.navigate("recently-uploaded") }) {
                Text(stringResource(R.string.catalog_recent_tracks))
            }
        }
        when (tab) {
            0 -> AlbumsPane()
            1 -> ArtistsPane()
            else -> PlaylistsPane()
        }
    }
}

private val sorts = linkedMapOf(
    "title" to R.string.album_filter_title,
    "artist" to R.string.album_filter_artist,
    "newest" to R.string.album_filter_newest,
    "recent" to R.string.album_filter_recent,
    "frequent" to R.string.album_filter_frequent
)

@Composable
private fun AlbumsPane() {
    val room = LocalRoom.current
    var sort by rememberSaveable { mutableStateOf("title") }
    var selecting by remember { mutableStateOf(false) }
    val (state, more) = paginated(sort) { room.graph.api.albums(sort, it) }
    Column {
        Box(Modifier.padding(start = 16.dp, bottom = 4.dp)) {
            TextButton(onClick = {
                selecting = true
            }) { Text(stringResource(R.string.album_sort, stringResource(sorts.getValue(sort)))) }
            DropdownMenu(expanded = selecting, onDismissRequest = { selecting = false }) {
                sorts.forEach { (value, label) ->
                    DropdownMenuItem(text = { Text(stringResource(label)) }, onClick = {
                        sort = value
                        selecting = false
                    })
                }
            }
        }
        state.initial.Show {
            if (state.items.isEmpty()) {
                NoticeBlock(stringResource(R.string.albums_empty))
            } else {
                LazyVerticalGrid(
                    columns = GridCells.Adaptive(136.dp),
                    contentPadding = PaddingValues(17.dp),
                    horizontalArrangement = Arrangement.spacedBy(13.dp),
                    verticalArrangement = Arrangement.spacedBy(18.dp)
                ) {
                    items(state.items) { album ->
                        CardArtwork(album.title, album.artist, album.artworkId) {
                            room.nav.navigate("album/${Uri.encode(album.id)}")
                        }
                    }
                    item(span = { GridItemSpan(maxLineSpan) }) { MoreButton(state, more) }
                }
            }
        }
    }
}

@Composable
private fun ArtistsPane() {
    val room = LocalRoom.current
    val (state, more) = paginated("artists", room.graph.api::artists)
    state.initial.Show {
        if (state.items.isEmpty()) {
            NoticeBlock(stringResource(R.string.artists_empty))
        } else {
            LazyVerticalGrid(
                columns = GridCells.Adaptive(135.dp),
                contentPadding = PaddingValues(16.dp),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
                verticalArrangement = Arrangement.spacedBy(18.dp)
            ) {
                items(state.items) { artist ->
                    CardArtwork(artist.name, trackCountLabel(artist.trackCount), artist.artworkId, round = true) {
                        room.nav.navigate("artist/${Uri.encode(artist.id)}")
                    }
                }
                item(span = { GridItemSpan(maxLineSpan) }) { MoreButton(state, more) }
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
fun AlbumScreen(id: String) {
    val room = LocalRoom.current
    val data = resource(id) { room.graph.api.album(id) }
    data.Show { album ->
        LazyColumn(contentPadding = PaddingValues(bottom = 18.dp)) {
            item { AlbumHero(album, favoriteEdited = data::reload) }
            item { CollectionDownloadAction("album:${album.id}", album.title, album.tracks, R.string.download_album) }
            item { SectionLabel(stringResource(R.string.tracks)) }
            itemsIndexed(album.tracks) { index, track ->
                TrackRow(track, { room.graph.playback.play(room.controller, album.tracks, index) })
            }
            if (album.tracks.isEmpty()) item { NoticeBlock(stringResource(R.string.tracks_empty)) }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
fun ArtistScreen(id: String) {
    val room = LocalRoom.current
    val data = resource(id) { room.graph.api.artist(id) }
    val tracks = resource(id) { room.graph.api.playSelection(id) }
    var tab by rememberSaveable(id) { mutableIntStateOf(0) }
    data.Show { artist ->
        val songs = tracks.data
        LazyColumn(contentPadding = PaddingValues(bottom = 18.dp)) {
            item {
                Row(
                    Modifier.fillMaxWidth().padding(
                        17.dp
                    ).clip(RoundedCornerShape(17.dp)).background(PanelTone).padding(14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    Artwork(artist.artworkId, Modifier.size(104.dp), size = 640, round = true)
                    Column(Modifier.weight(1f)) {
                        Text(artist.name, style = MaterialTheme.typography.headlineMedium)
                        Text(
                            listOfNotNull(
                                songs?.let {
                                    pluralStringResource(R.plurals.artist_track_count, it.size, it.size)
                                },
                                pluralStringResource(R.plurals.artist_album_count, artist.albumCount, artist.albumCount)
                            ).joinToString(" · "),
                            color = MutedTone
                        )
                    }
                    FavoriteControl("artists", artist.id, artist.name, artist.favorite, data::reload)
                }
            }
            item {
                PlaySelection(songs.orEmpty())
                val labels = listOf(stringResource(R.string.catalog_all_tracks), stringResource(R.string.albums))
                Tabs(labels, tab) { tab = it }
            }
            when {
                tab == 1 -> item {
                    if (artist.albums.isEmpty()) {
                        NoticeBlock(stringResource(R.string.albums_empty))
                    } else {
                        AlbumStrip(artist.albums)
                    }
                }
                songs == null -> item {
                    val error = tracks.error
                    if (error == null) {
                        LoadingBlock()
                    } else {
                        NoticeBlock(stringResource(R.string.view_unavailable), error, retry = tracks::reload)
                    }
                }
                songs.isEmpty() -> item { NoticeBlock(stringResource(R.string.tracks_empty)) }
                else -> itemsIndexed(songs, key = { _, track -> track.id }) { index, track ->
                    TrackRow(track, {
                        room.graph.playback.play(room.controller, songs, index, wholeCatalog = true)
                    }, favoriteEdited = tracks::reload)
                }
            }
        }
    }
}

@Composable
fun SearchScreen() {
    var text by rememberSaveable { mutableStateOf("") }
    var query by rememberSaveable { mutableStateOf("") }
    LaunchedEffect(text) {
        delay(245)
        query = text.trim()
    }
    Column {
        OutlinedTextField(
            value = text,
            onValueChange = { text = it.take(120) },
            singleLine = true,
            modifier = Modifier.padding(horizontal = 17.dp).fillMaxWidth(),
            label = { Text(stringResource(R.string.search_library)) },
            leadingIcon = { Icon(Icons.Default.Search, null) }
        )
        if (query.isBlank()) {
            NoticeBlock(
                stringResource(R.string.search_prompt),
                stringResource(R.string.search_help),
                Icons.Default.Search
            )
        } else {
            SearchResults(query)
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun SearchResults(query: String) {
    val room = LocalRoom.current
    val first = resource(query) { room.graph.api.search(query, 0) }
    var more by remember(query) { mutableStateOf<Collection?>(null) }
    var offset by remember(query) { mutableIntStateOf(RoomtoneApi.PAGE_SIZE) }
    var pending by remember(query) { mutableStateOf(false) }
    first.Show { loaded ->
        val all = more ?: loaded
        if (all.tracks.isEmpty() && all.albums.isEmpty() && all.artists.isEmpty()) {
            NoticeBlock(
                stringResource(R.string.search_no_results, query),
                stringResource(R.string.search_spelling),
                Icons.Default.Search
            )
        } else {
            LazyColumn(contentPadding = PaddingValues(bottom = 16.dp)) {
                if (all.tracks.isNotEmpty()) {
                    item { SectionLabel(stringResource(R.string.tracks)) }
                    itemsIndexed(all.tracks) { index, track ->
                        TrackRow(track, { room.graph.playback.play(room.controller, all.tracks, index) })
                    }
                }
                if (all.albums.isNotEmpty()) {
                    item {
                        SectionLabel(stringResource(R.string.albums))
                        AlbumStrip(all.albums)
                    }
                }
                if (all.artists.isNotEmpty()) {
                    item {
                        SectionLabel(stringResource(R.string.artists))
                        ArtistStrip(all.artists)
                    }
                }
                if (all.hasMore) {
                    item {
                        TextButton(
                            enabled = !pending,
                            modifier = Modifier.padding(15.dp),
                            onClick = {
                                pending = true
                                room.action {
                                    try {
                                        val next = room.graph.api.search(query, offset)
                                        more =
                                            Collection(
                                                all.tracks + next.tracks,
                                                all.albums + next.albums,
                                                all.artists + next.artists,
                                                next.hasMore
                                            )
                                        offset += RoomtoneApi.PAGE_SIZE
                                    } finally {
                                        pending = false
                                    }
                                }
                            }
                        ) { Text(stringResource(if (pending) R.string.loading else R.string.load_results)) }
                    }
                }
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
fun FavoritesScreen() {
    val room = LocalRoom.current
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val favorites = resource("favorites", room.graph.api::favorites)
    Column {
        Tabs(listOf(R.string.tracks, R.string.albums, R.string.artists).map { stringResource(it) }, tab) { tab = it }
        favorites.Show { data ->
            when (tab) {
                0 -> if (data.tracks.isEmpty()) {
                    NoticeBlock(stringResource(R.string.favorite_tracks_empty))
                } else {
                    LazyColumn {
                        itemsIndexed(data.tracks) { index, track ->
                            TrackRow(track, {
                                room.graph.playback.play(room.controller, data.tracks, index)
                            }, favoriteEdited = favorites::reload)
                        }
                    }
                }
                1 -> if (data.albums.isEmpty()) {
                    NoticeBlock(stringResource(R.string.favorite_albums_empty))
                } else {
                    Column {
                        SectionLabel("Albums")
                        AlbumStrip(data.albums)
                    }
                }
                else -> if (data.artists.isEmpty()) {
                    NoticeBlock(stringResource(R.string.favorite_artists_empty), icon = Icons.Default.Album)
                } else {
                    Column {
                        SectionLabel("Artists")
                        ArtistStrip(data.artists)
                    }
                }
            }
        }
    }
}
