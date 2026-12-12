package com.roomtone.app.ui

import android.net.Uri
import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.DeleteOutline
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.media3.common.util.UnstableApi
import com.roomtone.app.R
import com.roomtone.app.data.Playlist
import java.io.IOException

@Composable
fun PlaylistsPane() {
    val room = LocalRoom.current
    val data = resource("playlists", room.graph.api::playlists)
    var creating by remember { mutableStateOf(false) }
    Column {
        TextButton(onClick = { creating = true }, modifier = Modifier.padding(horizontal = 17.dp)) {
            Icon(Icons.Default.Add, null)
            Text(stringResource(R.string.playlist_new), Modifier.padding(start = 6.dp))
        }
        data.Show { playlists ->
            if (playlists.isEmpty()) {
                NoticeBlock(stringResource(R.string.playlist_first), stringResource(R.string.playlist_first_help))
            } else {
                LazyVerticalGrid(
                    columns = GridCells.Adaptive(135.dp),
                    modifier = Modifier.testTag("playlists-grid"),
                    contentPadding = PaddingValues(17.dp),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(17.dp)
                ) {
                    items(playlists) { list ->
                        CardArtwork(list.name, trackCountLabel(list.trackCount), list.artworkId) {
                            room.nav.navigate("playlist/${Uri.encode(list.id)}")
                        }
                    }
                }
            }
        }
    }
    if (creating) {
        PlaylistName(null, { creating = false }) { item ->
            data.reload()
            room.nav.navigate("playlist/${Uri.encode(item.id)}")
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
fun PlaylistScreen(id: String) {
    val room = LocalRoom.current
    val data = resource(id) { room.graph.api.playlist(id) }
    var dialog by remember { mutableStateOf("") }
    var saving by remember { mutableStateOf(false) }
    data.Show { list ->
        fun order(ids: List<String>) {
            if (saving) return
            saving = true
            room.action {
                try {
                    data.data = room.graph.api.orderPlaylist(id, ids, list.revision)
                } finally {
                    saving = false
                    data.reload()
                }
            }
        }
        LazyColumn(
            modifier = Modifier.testTag("playlist-tracks-list"),
            contentPadding = PaddingValues(bottom = 18.dp)
        ) {
            item {
                Row(
                    Modifier.fillMaxWidth().padding(
                        17.dp
                    ).clip(RoundedCornerShape(16.dp)).background(PanelTone).padding(14.dp),
                    horizontalArrangement = Arrangement.spacedBy(13.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Artwork(list.artworkId, Modifier.size(101.dp).aspectRatio(1f), size = 640)
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            stringResource(R.string.playlist),
                            color = AccentTone,
                            style = MaterialTheme.typography.labelMedium
                        )
                        Text(
                            list.name,
                            style = MaterialTheme.typography.headlineMedium,
                            maxLines = 3,
                            overflow = TextOverflow.Ellipsis
                        )
                        Text("${list.owner} · ${trackCountLabel(list.trackCount)}", color = MutedTone)
                        Button(
                            enabled = list.tracks.isNotEmpty() && room.controller != null,
                            onClick = { room.graph.playback.play(room.controller, list.tracks) }
                        ) {
                            Icon(Icons.Default.PlayArrow, null)
                            Text(stringResource(R.string.play_playlist))
                        }
                    }
                }
            }
            item { CollectionDownloadAction("playlist:${list.id}", list.name, list.tracks, R.string.download_playlist) }
            if (list.editable) {
                item { AddPlaylistTracks(list, data::reload) }
                item {
                    Row(Modifier.fillMaxWidth().padding(horizontal = 13.dp), horizontalArrangement = Arrangement.End) {
                        IconButton(onClick = {
                            dialog = "rename"
                        }) { Icon(Icons.Default.Edit, stringResource(R.string.playlist_rename)) }
                        IconButton(onClick = {
                            dialog = "delete"
                        }) { Icon(Icons.Default.DeleteOutline, stringResource(R.string.playlist_delete)) }
                    }
                }
            }
            item { SectionLabel(stringResource(R.string.tracks)) }
            itemsIndexed(list.tracks) { index, track ->
                val edits = if (list.editable && !saving) listActions(list, index, ::order) else emptyList()
                TrackRow(track, { room.graph.playback.play(room.controller, list.tracks, index) }, extra = edits)
            }
            if (list.tracks.isEmpty()) {
                item {
                    NoticeBlock(
                        stringResource(R.string.playlist_no_tracks),
                        stringResource(R.string.playlist_no_tracks_help)
                    )
                }
            }
        }
        when (dialog) {
            "rename" -> PlaylistName(list, { dialog = "" }) { data.data = it }
            "delete" -> AlertDialog(
                onDismissRequest = { if (!saving) dialog = "" },
                title = { Text(stringResource(R.string.playlist_delete_title)) },
                text = { Text(stringResource(R.string.playlist_deleted_warning, list.name)) },
                dismissButton = {
                    TextButton(enabled = !saving, onClick = { dialog = "" }) { Text(stringResource(R.string.cancel)) }
                },
                confirmButton = {
                    TextButton(enabled = !saving, onClick = {
                        saving = true
                        room.action {
                            try {
                                room.graph.api.deletePlaylist(id)
                                room.nav.popBackStack()
                            } finally {
                                saving = false
                            }
                        }
                    }) { Text(stringResource(R.string.playlist_delete), color = MaterialTheme.colorScheme.error) }
                }
            )
        }
    }
}

@Composable
private fun listActions(list: Playlist, index: Int, order: (List<String>) -> Unit): List<TrackAction> = buildList {
    fun move(to: Int) {
        val result = list.tracks.map { it.id }.toMutableList()
        val moved = result.removeAt(index)
        result.add(to, moved)
        order(result)
    }
    if (index > 0) add(TrackAction(stringResource(R.string.playlist_move_up)) { move(index - 1) })
    if (index < list.tracks.lastIndex) add(TrackAction(stringResource(R.string.playlist_move_down)) { move(index + 1) })
    add(
        TrackAction(stringResource(R.string.playlist_remove_track)) {
            order(list.tracks.mapIndexedNotNull { i, track -> track.id.takeIf { i != index } })
        }
    )
}

@Composable
private fun PlaylistName(initial: Playlist?, close: () -> Unit, saved: (Playlist) -> Unit) {
    val room = LocalRoom.current
    var name by remember { mutableStateOf(initial?.name.orEmpty()) }
    var pending by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    AlertDialog(
        onDismissRequest = { if (!pending) close() },
        title = {
            Text(
                if (initial ==
                    null
                ) {
                    stringResource(R.string.playlist_new)
                } else {
                    stringResource(R.string.playlist_rename)
                }
            )
        },
        text = {
            Column {
                OutlinedTextField(
                    name,
                    { name = it.take(120) },
                    label = { Text(stringResource(R.string.playlist_name)) },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                    enabled = !pending
                )
                error?.let {
                    Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(top = 9.dp))
                }
            }
        },
        dismissButton = { TextButton(enabled = !pending, onClick = close) { Text(stringResource(R.string.cancel)) } },
        confirmButton = {
            TextButton(enabled = name.isNotBlank() && !pending, onClick = {
                pending = true
                error = null
                room.action {
                    try {
                        val result = if (initial == null) {
                            room.graph.api.createPlaylist(name.trim())
                        } else {
                            room.graph.api.renamePlaylist(initial.id, name.trim())
                        }
                        saved(result)
                        close()
                    } catch (failure: IOException) {
                        error = localizedFailure(room.graph.context, failure)
                    } finally {
                        pending = false
                    }
                }
            }) {
                Text(
                    if (initial ==
                        null
                    ) {
                        stringResource(R.string.playlist_create)
                    } else {
                        stringResource(R.string.playlist_save_name)
                    }
                )
            }
        }
    )
}
