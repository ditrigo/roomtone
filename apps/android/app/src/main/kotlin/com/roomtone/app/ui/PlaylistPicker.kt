package com.roomtone.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.roomtone.app.R
import com.roomtone.app.data.Playlist
import com.roomtone.app.data.Track

@Composable
internal fun AddPlaylistTracks(playlist: Playlist, reload: () -> Unit) {
    val room = LocalRoom.current
    var open by remember { mutableStateOf(false) }
    TextButton(onClick = { open = true }) { Text(stringResource(R.string.album_add_tracks)) }
    if (!open) return
    var selected by remember { mutableStateOf(emptySet<String>()) }
    var query by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    val existing = remember(playlist.revision) { playlist.tracks.map { it.id }.toSet() }
    val tracks = resource(playlist.id) { room.graph.api.playSelection(null) }
    var review by remember { mutableStateOf(false) }
    val additions = selected - existing
    val fits = playlist.tracks.size + additions.size <= 10000
    Dialog(onDismissRequest = {
        if (!busy) open = false
    }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        Surface(
            modifier = Modifier.widthIn(max = 600.dp).fillMaxWidth(.96f).fillMaxHeight(.90f),
            shape = RoundedCornerShape(16.dp),
            color = PanelTone
        ) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(stringResource(R.string.album_add_tracks), style = MaterialTheme.typography.titleLarge)
                Text(playlist.name, color = AccentTone, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(selected = !review, onClick = {
                        review = false
                    }, label = { Text(stringResource(R.string.library)) })
                    FilterChip(selected = review, onClick = { review = true }, label = {
                        Text(stringResource(R.string.picker_selected, additions.size))
                    })
                }
                if (!review) {
                    OutlinedTextField(
                        query,
                        { query = it },
                        modifier = Modifier.fillMaxWidth(),
                        singleLine = true,
                        label = { Text(stringResource(R.string.album_find_tracks)) }
                    )
                }
                Column(Modifier.weight(1f)) {
                    tracks.Show { all ->
                        val available = remember(all, existing) { all.filter { it.id !in existing } }
                        if (all.isEmpty()) {
                            Text(stringResource(R.string.library_empty), color = MutedTone)
                        } else {
                            PickerResults(available, additions, query, review, busy) { selected = it }
                        }
                    }
                }
                if (!fits) Text(stringResource(R.string.picker_capacity), color = MaterialTheme.colorScheme.error)
                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    TextButton(enabled = !busy, onClick = { open = false }) { Text(stringResource(R.string.cancel)) }
                    Button(enabled = fits && additions.isNotEmpty() && !busy, onClick = {
                        busy = true
                        room.action {
                            try {
                                room.graph.api.orderPlaylist(
                                    playlist.id,
                                    playlist.tracks.map {
                                        it.id
                                    } + additions,
                                    playlist.revision
                                )
                                open = false
                            } finally {
                                reload()
                                busy = false
                            }
                        }
                    }) { Text(stringResource(R.string.album_add_selected) + " (${additions.size})") }
                }
            }
        }
    }
}

@Composable
private fun PickerResults(
    available: List<Track>,
    selected: Set<String>,
    query: String,
    review: Boolean,
    busy: Boolean,
    change: (Set<String>) -> Unit
) {
    val matches = remember(available, query) {
        val terms = query.trim().split(Regex("""\s+"""))
        available.filter { track ->
            val fields = "${track.title} ${track.artist} ${track.album}"
            terms.all { fields.contains(it, ignoreCase = true) }
        }
    }
    val byId = remember(available) { available.associateBy { it.id } }
    val shown = if (review) selected.mapNotNull(byId::get) else matches
    val matchIds = matches.map { it.id }.toSet()
    val checked = matchIds.isNotEmpty() && selected.containsAll(matchIds)
    TextButton(enabled = shown.isNotEmpty() && !busy, onClick = {
        change(
            when {
                review -> emptySet()
                checked -> selected - matchIds
                else -> selected + matchIds
            }
        )
    }) {
        val label = when {
            review -> R.string.picker_clear
            checked -> R.string.album_clear_matches
            else -> R.string.album_select_matches
        }
        Text(stringResource(label) + " (${shown.size})")
    }
    if (shown.isEmpty()) PickerEmpty(review, available.isEmpty(), query)
    LazyColumn {
        items(shown, key = { it.id }) { track ->
            PickerTrack(track, track.id in selected, !busy) { checkedNow ->
                change(if (checkedNow) selected + track.id else selected - track.id)
            }
        }
    }
}

@Composable
private fun PickerEmpty(review: Boolean, allAdded: Boolean, query: String) {
    val message = when {
        review -> stringResource(R.string.picker_none)
        allAdded -> stringResource(R.string.picker_all_added)
        else -> stringResource(R.string.search_no_results, query)
    }
    Text(message, color = MutedTone)
}

@Composable
private fun PickerTrack(track: Track, selected: Boolean, enabled: Boolean, toggle: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().background(if (selected) AccentTone.copy(alpha = .09f) else PanelTone)
            .toggleable(value = selected, enabled = enabled, role = Role.Checkbox, onValueChange = toggle)
            .padding(vertical = 5.dp, horizontal = 4.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Checkbox(selected, onCheckedChange = null)
        Artwork(track.artworkId, Modifier.size(36.dp), size = 96)
        Column(Modifier.weight(1f)) {
            Text(track.title, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(
                listOf(track.artist, track.album).filter {
                    it.isNotBlank()
                }.joinToString(" · "),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                color = MutedTone,
                style = MaterialTheme.typography.bodySmall
            )
        }
        Text(formatTime(track.durationMs), color = MutedTone, style = MaterialTheme.typography.bodySmall)
    }
}

@Composable
internal fun PlaylistDestination(title: String, enabled: Boolean, change: (Playlist?) -> Unit) {
    val room = LocalRoom.current
    var open by remember { mutableStateOf(false) }
    TextButton(enabled = enabled, onClick = { open = true }) {
        Text(stringResource(R.string.upload_playlist) + " · " + title.ifBlank { stringResource(R.string.library_only) })
    }
    if (!open) return
    var name by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    val playlists = resource("import-playlists", room.graph.api::playlists)
    AlertDialog(
        onDismissRequest = { open = false },
        title = { Text(stringResource(R.string.upload_playlist)) },
        text = {
            Column {
                TextButton(onClick = {
                    change(null)
                    open = false
                }) { Text(stringResource(R.string.library_only)) }
                OutlinedTextField(name, {
                    name = it.take(120)
                }, singleLine = true, label = { Text(stringResource(R.string.playlist_name)) })
                playlists.Show { lists ->
                    LazyColumn(Modifier.heightIn(max = 260.dp)) {
                        items(lists.filter { it.editable }, key = { it.id }) { playlist ->
                            TextButton(onClick = {
                                change(playlist)
                                open = false
                            }) {
                                Text(playlist.name)
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(enabled = name.isNotBlank() && !busy, onClick = {
                busy = true
                room.action {
                    try {
                        change(room.graph.api.createPlaylist(name.trim()))
                        open = false
                    } finally {
                        busy =
                            false
                    }
                }
            }) { Text(stringResource(R.string.playlist_create)) }
        },
        dismissButton = { TextButton(onClick = { open = false }) { Text(stringResource(R.string.cancel)) } }
    )
}
