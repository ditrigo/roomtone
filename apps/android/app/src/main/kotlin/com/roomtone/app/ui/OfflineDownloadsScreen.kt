package com.roomtone.app.ui

import android.text.format.Formatter
import androidx.annotation.OptIn
import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.offline.Download
import com.roomtone.app.R
import com.roomtone.app.data.Track
import com.roomtone.app.playback.OfflineCollection
import com.roomtone.app.playback.OfflineTrack

@OptIn(UnstableApi::class)
@Composable
fun DownloadsScreen() {
    val room = LocalRoom.current
    val context = LocalContext.current
    val all by room.graph.offline.tracks.collectAsStateWithLifecycle()
    val collections by room.graph.offline.collections.collectAsStateWithLifecycle()
    val items = remember(all, room.account.scope) { all.filter { it.scope == room.account.scope } }
    val ready =
        remember(items) {
            items.filter { it.status == Download.STATE_COMPLETED }.map { it.track }
        }
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    val missing = remember(ready, collections) {
        (ready + collections.flatMap { it.tracks }).filter { it.gainDb == null }.map { it.id }.toSet()
    }
    LaunchedEffect(online, missing) {
        if (online && missing.isNotEmpty()) {
            try {
                room.graph.offline.refreshMissingLevels(room.account, missing)
            } catch (
                _: java.io.IOException
            ) { /* Retry on reconnect. */ }
        }
    }
    val completed = remember(ready) { ready.withIndex().associate { it.value.id to it.index } }
    if (items.isEmpty() && collections.isEmpty()) {
        NoticeBlock(
            stringResource(R.string.download_empty),
            stringResource(R.string.download_empty_help),
            Icons.Default.Download
        )
        return
    }
    LazyColumn(contentPadding = PaddingValues(bottom = 16.dp)) {
        item {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = 17.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(Modifier.weight(1f)) {
                    Text(pluralStringResource(R.plurals.saved_tracks, ready.size, ready.size), color = MutedTone)
                    val bytes = Formatter.formatFileSize(context, items.sumOf { it.bytes })
                    Text(stringResource(R.string.downloads_storage, bytes), color = MutedTone)
                }
                Button(enabled = ready.isNotEmpty() && room.controller != null, onClick = {
                    room.graph.playback.play(room.controller, ready)
                }) {
                    Icon(Icons.Default.PlayArrow, null)
                    Text(stringResource(R.string.play_all))
                }
            }
        }
        if (collections.isNotEmpty()) item { SectionLabel(stringResource(R.string.downloads_collection)) }
        items(collections, key = OfflineCollection::key) { collection ->
            val saved = collection.tracks.filter { it.id in completed }
            Column(Modifier.fillMaxWidth().padding(horizontal = 17.dp, vertical = 6.dp)) {
                Text(collection.title, style = MaterialTheme.typography.titleMedium)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    TextButton(
                        enabled = saved.isNotEmpty() && room.controller != null,
                        onClick = { room.graph.playback.play(room.controller, saved) }
                    ) { Text(stringResource(R.string.play_saved)) }
                    CollectionStatus(collection, items, R.string.save_to_device)
                }
            }
        }
        if (collections.isNotEmpty()) item { SectionLabel(stringResource(R.string.tracks)) }
        items(items, key = { it.track.id }) { item ->
            val position = completed[item.track.id]
            if (position != null) {
                TrackRow(item.track, { room.graph.playback.play(room.controller, ready, position) })
            } else {
                DownloadProgress(item)
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
internal fun CollectionDownloadAction(key: String, title: String, tracks: List<Track>, @StringRes saveLabel: Int) {
    if (tracks.isEmpty()) return
    val room = LocalRoom.current
    val all by room.graph.offline.tracks.collectAsStateWithLifecycle()
    val items = remember(all, room.account.scope) { all.filter { it.scope == room.account.scope } }
    val collection = remember(key, title, tracks) { OfflineCollection(key, title, tracks) }
    Column(Modifier.fillMaxWidth().padding(horizontal = 17.dp, vertical = 4.dp)) {
        CollectionStatus(collection, items, saveLabel)
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun CollectionStatus(collection: OfflineCollection, downloads: List<OfflineTrack>, @StringRes saveLabel: Int) {
    val room = LocalRoom.current
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    val collections by room.graph.offline.collections.collectAsStateWithLifecycle()
    val saved = collections.find { it.key == collection.key }
    val statuses = remember(collection, downloads) {
        val indexed = downloads.associateBy { it.track.id }
        collection.tracks.distinctBy(Track::id).map { indexed[it.id]?.status }
    }
    val complete = statuses.count { it == Download.STATE_COMPLETED }
    val downloading = statuses.any { it in setOf(Download.STATE_QUEUED, Download.STATE_DOWNLOADING) }
    val insufficient = downloads.any { item -> item.storageFull && collection.tracks.any { it.id == item.track.id } }
    val spaceError = stringResource(R.string.download_space)
    Column {
        if (saved != null) {
            Text(
                stringResource(R.string.download_collection_progress, complete, statuses.size),
                color = MutedTone,
                style = MaterialTheme.typography.labelLarge
            )
        }
        if (saved == null || complete < statuses.size && !downloading) {
            TextButton(enabled = online, onClick = {
                if (!room.graph.offline.hasSpace()) {
                    room.notify(spaceError)
                } else {
                    room.requestNotifications()
                    room.graph.offline.saveCollection(room.account, collection)
                }
            }) {
                Text(stringResource(if (saved == null) saveLabel else R.string.download_collection_wait))
            }
        }
        if (insufficient) Text(spaceError, color = MaterialTheme.colorScheme.error)
        if (saved != null && downloading) {
            LinearProgressIndicator(progress = { complete.toFloat() / statuses.size }, Modifier.fillMaxWidth())
        }
        if (saved != null) {
            TextButton(onClick = { room.graph.offline.removeCollection(room.account, saved) }) {
                Text(stringResource(R.string.download_remove_collection))
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun DownloadProgress(item: OfflineTrack) {
    val room = LocalRoom.current
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    val spaceError = stringResource(R.string.download_space)
    val text = when (item.status) {
        Download.STATE_FAILED -> if (item.storageFull) spaceError else stringResource(R.string.download_failed)
        Download.STATE_DOWNLOADING -> if (item.percent >= 0f) {
            stringResource(R.string.download_percent, item.percent.toInt())
        } else {
            stringResource(R.string.download_progress)
        }
        Download.STATE_REMOVING -> stringResource(R.string.download_removing)
        else -> stringResource(if (online) R.string.download_queued else R.string.download_waiting)
    }
    Column(
        Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 9.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(item.track.title)
                Text(text, color = MutedTone, style = MaterialTheme.typography.bodySmall)
            }
            if (item.status == Download.STATE_FAILED) {
                TextButton(enabled = online, onClick = {
                    if (room.graph.offline.hasSpace()) {
                        room.graph.offline.retry(room.account, item.track)
                    } else {
                        room.notify(spaceError)
                    }
                }) { Text(stringResource(R.string.retry)) }
            }
            IconButton(onClick = { room.graph.offline.remove(room.account, item.track) }) {
                Icon(Icons.Default.Close, stringResource(R.string.download_remove))
            }
        }
        if (item.status == Download.STATE_DOWNLOADING) {
            if (item.percent >= 0) {
                LinearProgressIndicator(
                    progress = { (item.percent / 100f).coerceIn(0f, 1f) },
                    modifier = Modifier.fillMaxWidth()
                )
            } else {
                LinearProgressIndicator(Modifier.fillMaxWidth())
            }
        }
    }
}
