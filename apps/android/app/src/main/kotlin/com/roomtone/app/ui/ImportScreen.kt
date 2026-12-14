package com.roomtone.app.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.FileUpload
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.util.UnstableApi
import com.roomtone.app.R
import com.roomtone.app.data.UploadRow
import java.io.FileNotFoundException

@Composable
internal fun ImportEntry() {
    val room = LocalRoom.current
    if (room.account.user.role != "admin") return
    TextButton(onClick = { room.nav.navigate("imports") }) { Text(stringResource(R.string.import_title)) }
}

@Composable
internal fun ImportScreen() {
    val room = LocalRoom.current
    val uploads = room.graph.uploads
    val rows by uploads.rows.collectAsStateWithLifecycle()
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    var target by rememberSaveable { mutableStateOf<String?>(null) }
    var targetTitle by rememberSaveable { mutableStateOf("") }
    val picking = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) {
        uploads.add(room.account, it, target)
    }
    val busy = rows.any { it.result == null && it.uploadError == null }
    LazyColumn(contentPadding = PaddingValues(18.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        item {
            Column(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).background(PanelTone).padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                PlaylistDestination(targetTitle, enabled = online && !busy) { playlist ->
                    target = playlist?.id
                    targetTitle = playlist?.name.orEmpty()
                }
                HorizontalDivider(color = DividerTone)
                Text(
                    stringResource(R.string.import_description),
                    color = MutedTone,
                    style = MaterialTheme.typography.bodyMedium
                )
                Button(modifier = Modifier.fillMaxWidth(), enabled = online && !busy, onClick = {
                    picking.launch(arrayOf("audio/*", "application/ogg"))
                }) {
                    Icon(Icons.Default.FileUpload, null)
                    Text(stringResource(R.string.import_choose), Modifier.padding(start = 8.dp))
                }
            }
            if (rows.any { it.uploadError != null }) {
                TextButton(enabled = online && !busy, onClick = { uploads.retryFailed(room.account) }) {
                    Text(stringResource(R.string.import_retry_failed))
                }
            }
        }
        items(rows, key = { it.uri.toString() }) { UploadStatus(it, online) }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun UploadStatus(item: UploadRow, online: Boolean) {
    val context = LocalContext.current
    val result = item.result
    val status = item.statusLabel()
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(
            item.file?.name?.takeIf(String::isNotBlank) ?: result?.fileName
                ?: stringResource(R.string.import_untitled_file),
            style = MaterialTheme.typography.titleMedium
        )
        val error = item.uploadError ?: item.statusError
        val message = when (error) {
            is SecurityException, is FileNotFoundException -> stringResource(R.string.import_file_unreadable)
            null -> stringResource(status)
            else -> localizedFailure(context, error)
        }
        Text(message, color = if (error == null) MutedTone else MaterialTheme.colorScheme.error)
        if (item.working || result?.status == "indexing" && error == null) {
            LinearProgressIndicator(Modifier.fillMaxWidth())
        }
        UploadActions(item, online)
        HorizontalDivider(Modifier.padding(top = 5.dp), color = DividerTone)
    }
}

private fun UploadRow.statusLabel(): Int {
    val result = result
    return when {
        result?.playlistStatus == "added" -> R.string.import_in_playlist
        result?.playlistStatus == "failed" -> R.string.import_playlist_failed
        result?.playlistStatus == "pending" && result.status == "ready" -> R.string.import_playlist_pending
        result?.status == "ready" && result.duplicate -> R.string.import_duplicate
        result?.status == "ready" -> R.string.import_ready
        result?.status == "index_error" -> R.string.import_index_error
        result?.status == "indexing" -> R.string.import_indexing
        working -> R.string.import_uploading
        else -> R.string.import_queued
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun UploadActions(item: UploadRow, online: Boolean) {
    val room = LocalRoom.current
    val result = item.result
    if (result?.status == "index_error" || item.statusError != null) {
        TextButton(enabled = online, onClick = {
            room.graph.uploads.refresh(room.account, item.uri, retry = result?.status == "index_error")
        }) { Text(stringResource(R.string.import_refresh)) }
    }
    result?.trackId?.let { trackId ->
        TextButton(enabled = online && room.controller != null, onClick = {
            room.action {
                val track = room.graph.api.track(trackId)
                room.graph.playback.play(room.controller, listOf(track))
            }
        }) { Text(stringResource(R.string.import_play)) }
    }
}
