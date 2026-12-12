package com.roomtone.app.ui

import androidx.annotation.OptIn
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material.icons.filled.RepeatOne
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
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
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.util.UnstableApi
import com.roomtone.app.R
import com.roomtone.app.playback.PlaybackView

@OptIn(UnstableApi::class)
@Composable
fun MiniPlayer() {
    val room = LocalRoom.current
    val state by room.graph.playback.view.collectAsStateWithLifecycle()
    val track = state.track ?: return
    Column(Modifier.background(PanelTone)) {
        LinearProgressIndicator(
            progress = { fraction(state) },
            modifier = Modifier.fillMaxWidth(),
            trackColor = DividerTone
        )
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Row(
                Modifier.weight(
                    1f
                ).clip(RoundedCornerShape(8.dp)).clickable(onClickLabel = stringResource(R.string.open_now_playing)) {
                    room.nav.navigate("now")
                }.padding(4.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Artwork(track.artworkId, Modifier.size(40.dp), size = 96)
                Column(Modifier.weight(1f).padding(start = 8.dp)) {
                    Text(
                        track.title,
                        style = MaterialTheme.typography.titleMedium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    Text(
                        state.error ?: track.artist,
                        color = if (state.error ==
                            null
                        ) {
                            MutedTone
                        } else {
                            MaterialTheme.colorScheme.error
                        },
                        style = MaterialTheme.typography.bodySmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            IconButton(enabled = room.controller != null, onClick = { room.graph.playback.toggle(room.controller) }) {
                PlayGlyph(state)
            }
            IconButton(onClick = { room.nav.navigate("queue") }) {
                Icon(
                    Icons.AutoMirrored.Filled.QueueMusic,
                    stringResource(R.string.open_queue),
                    tint = if (state.conflict ==
                        null
                    ) {
                        MutedTone
                    } else {
                        AccentTone
                    }
                )
            }
        }
    }
}

private fun fraction(state: PlaybackView): Float =
    if (state.durationMs > 0) (state.queue.positionMs.toFloat() / state.durationMs).coerceIn(0f, 1f) else 0f

@Composable
private fun PlayGlyph(state: PlaybackView) {
    val buffering = stringResource(R.string.playback_buffering)
    if (state.buffering) {
        CircularProgressIndicator(
            Modifier.size(21.dp).semantics {
                contentDescription = buffering
            },
            strokeWidth = 2.dp
        )
    } else {
        Icon(
            if (state.playing) Icons.Default.Pause else Icons.Default.PlayArrow,
            stringResource(if (state.playing) R.string.playback_pause else R.string.play)
        )
    }
}

@OptIn(UnstableApi::class)
@Composable
fun NowPlayingScreen() {
    val room = LocalRoom.current
    val state by room.graph.playback.view.collectAsStateWithLifecycle()
    val track = state.track
    if (track == null) {
        NoticeBlock(stringResource(R.string.playback_nothing), stringResource(R.string.playback_choose_track))
        return
    }
    var dragged by remember(track.id) { mutableStateOf<Float?>(null) }
    val positionLabel = stringResource(R.string.playback_position)
    val position = dragged ?: state.queue.positionMs.toFloat()
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 21.dp, vertical = 12.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(13.dp)
    ) {
        Artwork(track.artworkId, Modifier.widthIn(max = 380.dp).fillMaxWidth().aspectRatio(1f), size = 960)
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(track.title, style = MaterialTheme.typography.headlineMedium)
                Text(
                    listOf(track.artist, track.album).filter {
                        it.isNotBlank()
                    }.joinToString(" · "),
                    color = MutedTone
                )
            }
            FavoriteControl("tracks", track.id, track.title, track.favorite)
        }
        Slider(
            value = position.coerceIn(0f, state.durationMs.coerceAtLeast(1).toFloat()),
            valueRange = 0f..state.durationMs.coerceAtLeast(1).toFloat(),
            onValueChange = { dragged = it },
            onValueChangeFinished = {
                dragged?.let { room.controller?.seekTo(it.toLong()) }
                dragged = null
            },
            enabled = state.durationMs > 0 && room.controller != null,
            modifier = Modifier.semantics { contentDescription = positionLabel }
        )
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(formatTime(position.toLong()), color = MutedTone)
            Text(formatTime(state.durationMs), color = MutedTone)
        }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            IconButton(onClick = { room.graph.playback.toggleShuffle(room.controller) }) {
                Icon(
                    Icons.Default.Shuffle,
                    stringResource(if (state.queue.shuffle) R.string.shuffle_on else R.string.shuffle_off),
                    tint = if (state.queue.shuffle) AccentTone else MutedTone
                )
            }
            IconButton(onClick = {
                room.controller?.seekToPrevious()
            }) { Icon(Icons.Default.SkipPrevious, stringResource(R.string.previous_track)) }
            FilledIconButton(onClick = {
                room.graph.playback.toggle(room.controller)
            }, modifier = Modifier.size(58.dp), shape = CircleShape) {
                PlayGlyph(state)
            }
            IconButton(onClick = {
                room.controller?.seekToNextMediaItem()
            }) { Icon(Icons.Default.SkipNext, stringResource(R.string.next_track)) }
            IconButton(onClick = { room.graph.playback.cycleRepeat(room.controller) }) {
                Icon(
                    if (state.queue.repeat ==
                        "one"
                    ) {
                        Icons.Default.RepeatOne
                    } else {
                        Icons.Default.Repeat
                    },
                    stringResource(
                        when (state.queue.repeat) {
                            "one" -> R.string.repeat_one
                            "all" -> R.string.repeat_all
                            else -> R.string.repeat_off
                        }
                    ),
                    tint = if (state.queue.repeat == "off") MutedTone else AccentTone
                )
            }
        }
        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
        SyncStatus(state)
        TextButton(onClick = { room.nav.navigate("queue") }) {
            Icon(Icons.AutoMirrored.Filled.QueueMusic, null)
            Text(stringResource(R.string.open_queue), Modifier.padding(start = 7.dp))
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
fun QueueScreen() {
    val room = LocalRoom.current
    val state by room.graph.playback.view.collectAsStateWithLifecycle()
    val tracks = state.queue.tracks
    LazyColumn(contentPadding = PaddingValues(bottom = 16.dp)) {
        item { SyncStatus(state) }
        if (tracks.isEmpty()) {
            item { NoticeBlock(stringResource(R.string.queue_empty), stringResource(R.string.queue_empty_help)) }
        } else {
            item {
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 17.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(trackCountLabel(tracks.size), Modifier.weight(1f), color = MutedTone)
                    TextButton(onClick = {
                        room.controller?.clearMediaItems()
                    }) { Text(stringResource(R.string.queue_clear)) }
                }
            }
            itemsIndexed(tracks) { index, track ->
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        Modifier.weight(1f).clip(RoundedCornerShape(8.dp)).clickable {
                            room.controller?.apply {
                                seekToDefaultPosition(index)
                                play()
                            }
                        }.padding(vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Artwork(track.artworkId, Modifier.size(43.dp), size = 96)
                        Column(Modifier.weight(1f).padding(start = 8.dp)) {
                            Text(
                                track.title,
                                color = if (index ==
                                    state.queue.index
                                ) {
                                    AccentTone
                                } else {
                                    MaterialTheme.colorScheme.onSurface
                                },
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                            Text(
                                track.artist,
                                color = MutedTone,
                                style = MaterialTheme.typography.bodySmall,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                    }
                    IconButton(enabled = index > 0, onClick = { room.controller?.moveMediaItem(index, index - 1) }) {
                        Icon(Icons.Default.ExpandLess, stringResource(R.string.queue_move_up, track.title))
                    }
                    IconButton(enabled = index < tracks.lastIndex, onClick = {
                        room.controller?.moveMediaItem(
                            index,
                            index + 1
                        )
                    }) {
                        Icon(Icons.Default.ExpandMore, stringResource(R.string.queue_move_down, track.title))
                    }
                    IconButton(onClick = {
                        room.controller?.removeMediaItem(index)
                    }) { Icon(Icons.Default.Close, stringResource(R.string.queue_remove, track.title)) }
                }
                HorizontalDivider(Modifier.padding(horizontal = 12.dp), color = DividerTone)
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun SyncStatus(state: PlaybackView) {
    val room = LocalRoom.current
    val conflict = state.conflict
    if (conflict != null) {
        Column(
            Modifier.fillMaxWidth().padding(
                horizontal = 9.dp
            ).clip(RoundedCornerShape(9.dp)).background(PanelTone).padding(10.dp)
        ) {
            val device = conflict.device.ifBlank { stringResource(R.string.queue_other_device) }
            Text(stringResource(R.string.queue_updated, device))
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                TextButton(onClick = room.graph.playback::loadRemote) {
                    Text(stringResource(R.string.queue_load_remote))
                }
                TextButton(onClick = room.graph.playback::keepLocal) { Text(stringResource(R.string.queue_keep_local)) }
            }
        }
    } else {
        state.syncError?.let {
            Text(stringResource(R.string.save_sync_local, it), Modifier.padding(10.dp), color = MutedTone)
        }
    }
}
