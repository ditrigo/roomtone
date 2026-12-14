package com.roomtone.app.playback

import android.content.Context
import android.os.Bundle
import android.os.SystemClock
import androidx.core.net.toUri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.Timeline
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import com.roomtone.app.R
import com.roomtone.app.RoomtoneGraph
import com.roomtone.app.data.Account
import com.roomtone.app.data.ApiFailure
import com.roomtone.app.data.AudioQuality
import com.roomtone.app.data.ListenEvent
import com.roomtone.app.data.ListenOutbox
import com.roomtone.app.data.PendingListen
import com.roomtone.app.data.PlaybackState
import com.roomtone.app.data.Track
import com.roomtone.app.data.roomtoneJson
import com.roomtone.app.ui.localizedFailure
import java.io.IOException
import java.util.UUID
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

const val QUEUE_LIMIT = 10_000

data class PlaybackView(
    val queue: PlaybackState = PlaybackState(),
    val durationMs: Long = 0,
    val playing: Boolean = false,
    val buffering: Boolean = false,
    val error: String? = null,
    val syncError: String? = null,
    val conflict: PlaybackState? = null
) {
    val track: Track?
        get() = queue.tracks.getOrNull(queue.index)
}

@Serializable
internal data class LocalPlayback(
    val queue: PlaybackState = PlaybackState(),
    val dirty: Boolean = false,
    val listens: List<PendingListen> = emptyList(),
    val queueDirty: Boolean = dirty
)

private data class Sample(val time: Long, val position: Long)
private data class Draft(
    val id: String,
    val track: Track,
    val startedAt: Long,
    var listened: Long = 0,
    var queued: Long = 0
)

internal fun listeningThreshold(durationMs: Long): Long =
    if (durationMs > 0) (durationMs / 2).coerceIn(500, 30_000) else 30_000

@UnstableApi
class PlaybackCoordinator(private val graph: RoomtoneGraph) : Player.Listener {
    private val preferences = graph.context.getSharedPreferences("roomtone_player", Context.MODE_PRIVATE)
    private val mutable = MutableStateFlow(PlaybackView())
    val view = mutable.asStateFlow()
    private var owner: Account? = null
    private var audio: ExoPlayer? = null
    private var observation: Job? = null
    private var qualityObservation: Job? = null
    private var crossfade: Crossfade? = null
    private var flow: Any? = null
    private var extendingFlow = false
    private var nextFlowAttempt = 0L
    private var clock: Job? = null
    private var applying = false
    private var dirty = false
    private var queueDirty = false
    private var epoch = 0L
    private var queueEpoch = 0L
    private var timelineChanged = false
    private var writing = false
    private var recording = false
    private var syncing = false
    private val listens = ListenOutbox(graph.context)
    private var draft: Draft? = null
    private var sample: Sample? = null

    fun attach(player: ExoPlayer) {
        audio = player
        crossfade = Crossfade(graph.context, graph.offline.dataSource, player, graph.equalizer::activeGains)
        player.addListener(this)
        bind(graph.vault.account.value)
        observation = graph.scope.launch {
            graph.vault.account.collect(::bind)
        }
        qualityObservation = graph.scope.launch {
            combine(
                graph.settings,
                graph.connectivity.useMobileProfile,
                graph.offline.savedAudio
            ) { settings, mobile, _ ->
                settings.streamingQuality(mobile)
            }.collect { refreshQueueQuality(player, it) }
        }
        clock = graph.scope.launch {
            var tick = 0
            while (isActive) {
                delay(50)
                crossfade?.tick(graph.settings.value.crossfade)
                if (++tick % 10 != 0) continue
                extendFlow()
                readPosition()
                sampleListening()
                if (tick % 80 == 0) {
                    rememberListen()
                    persist()
                    updateCloud(pull = tick % 240 == 0)
                }
            }
        }
        updateCloud(pull = true)
    }

    fun detach() {
        rememberListen()
        persist()
        observation?.cancel()
        qualityObservation?.cancel()
        clock?.cancel()
        crossfade?.close()
        crossfade = null
        flow = null
        audio?.removeListener(this)
        audio = null
        owner = null
        sample = null
        draft = null
    }

    private fun bind(account: Account?) {
        if (account?.scope == owner?.scope) {
            owner = account
            return
        }
        rememberListen()
        persist()
        owner = account
        draft = null
        sample = null
        val local = account?.let {
            preferences.getString(it.scope, null)?.let { text ->
                runCatching { roomtoneJson.decodeFromString<LocalPlayback>(text) }.getOrNull()
            }
        } ?: LocalPlayback()
        if (account != null && local.listens.isNotEmpty()) {
            listens.rememberAll(account.scope, local.listens)
            preferences.edit().putString(
                account.scope,
                roomtoneJson.encodeToString(local.copy(listens = emptyList()))
            ).apply()
        }
        mutable.value = PlaybackView()
        apply(local.queue)
        dirty = local.dirty
        queueDirty = local.queueDirty
        if (account != null) updateCloud(pull = true)
    }

    private fun apply(queue: PlaybackState) {
        flow = null
        val player = audio ?: return
        applying = true
        try {
            player.playWhenReady = false
            val account = owner
            if (queue.index in queue.tracks.indices && account != null) {
                player.setMediaItems(queue.tracks.map { mediaItem(account, it) }, queue.index, queue.positionMs)
                player.repeatMode = repeatMode(queue.repeat)
                player.prepare()
            } else {
                player.clearMediaItems()
                player.stop()
            }
            dirty = false
            queueDirty = false
            ++epoch
            draft = null
            sample = null
            mutable.value = PlaybackView(queue, queue.tracks.getOrNull(queue.index)?.durationMs ?: 0)
        } finally {
            applying = false
        }
    }

    private fun activeQuality(): AudioQuality =
        graph.settings.value.streamingQuality(graph.connectivity.useMobileProfile.value)

    private fun mediaItem(account: Account, track: Track, quality: AudioQuality = activeQuality()): MediaItem {
        val selected = graph.offline.savedQuality(account, track) ?: quality
        return MediaItem.Builder()
            .setMediaId(track.id)
            .setUri(graph.api.mediaUri(account, track.id, selected).toUri())
            .setCustomCacheKey(graph.offline.cacheKey(account, track, selected))
            .setMediaMetadata(
                MediaMetadata.Builder()
                    .setTitle(track.title)
                    .setArtist(track.artist)
                    .setAlbumTitle(track.album)
                    .setArtworkUri(graph.api.artworkUri(account, track.artworkId, 640)?.toUri())
                    .setExtras(
                        Bundle().apply {
                            putString("track", roomtoneJson.encodeToString(track))
                            putDouble(
                                "gainDb",
                                track.albumGainDb ?: track.gainDb ?: 0.0
                            )
                        }
                    )
                    .build()
            ).build()
    }

    private fun refreshQueueQuality(player: ExoPlayer, quality: AudioQuality) {
        val account = owner ?: return
        val tracks = mutable.value.queue.tracks
        if (tracks.isEmpty() || tracks.size != player.mediaItemCount) return
        val current = player.currentMediaItemIndex
        val position = player.currentPosition
        val original = player.currentMediaItem
        fun replaceSources(start: Int, end: Int) {
            var firstChanged = -1
            val items = (start until end).map { index ->
                val track = tracks[index]
                val item = player.getMediaItemAt(index)
                val selected = graph.offline.savedQuality(account, track) ?: quality
                if (item.localConfiguration?.customCacheKey == graph.offline.cacheKey(account, track, selected)) {
                    item
                } else {
                    if (firstChanged == -1) firstChanged = index
                    mediaItem(account, track, selected)
                }
            }
            if (firstChanged == -1) return
            player.replaceMediaItems(firstChanged, end, items.drop(firstChanged - start))
            if (current in firstChanged until end && items[current - start] !== original) {
                player.seekTo(current, position)
            }
        }
        if (player.playWhenReady) {
            // Replace the upcoming queue and previous items, which may play again on repeat.
            replaceSources(current + 1, tracks.size)
            replaceSources(0, current)
        } else {
            replaceSources(0, tracks.size)
        }
    }

    internal fun resolveMedia(item: MediaItem): MediaItem? {
        val account = owner ?: return null
        val track = trackOf(item) ?: return null
        return mediaItem(account, track)
    }

    fun play(
        command: Player?,
        tracks: List<Track>,
        start: Int = 0,
        wholeCatalog: Boolean = false,
        preserveOrder: Boolean = false,
        flow: Boolean = false
    ) {
        val account = owner ?: return
        if (command == null) return
        val player = audio ?: return
        val selected = tracks.getOrNull(start) ?: return
        if (!wholeCatalog && tracks.size > QUEUE_LIMIT) {
            mutable.value = mutable.value.copy(error = graph.context.getString(R.string.queue_overflow))
            return
        }
        rememberListen()
        draft = null
        sample = null
        var queue = tracks
        var index = start
        this.flow = if (flow) Any() else null
        nextFlowAttempt = 0L
        if (flow) player.repeatMode = Player.REPEAT_MODE_OFF
        val shuffle = !preserveOrder && mutable.value.queue.shuffle
        if (shuffle) {
            queue = listOf(selected) + queue.filterIndexed { i, _ -> i != index }.shuffled()
            index = 0
        }
        replaceQueue(mutable.value.queue.copy(tracks = queue, index = index, positionMs = 0, shuffle = shuffle))
        player.setMediaItems(queue.map { mediaItem(account, it) }, index, 0)
        player.prepare()
        player.play()
    }

    private fun extendFlow() {
        val token = flow ?: return
        val player = audio ?: return
        val account = owner ?: return
        if (player.mediaItemCount == 0) {
            flow = null
            return
        }
        val atTail = player.playWhenReady && player.currentMediaItemIndex >= player.mediaItemCount - 3
        val available = graph.connectivity.online.value && SystemClock.elapsedRealtime() >= nextFlowAttempt
        if (!atTail || extendingFlow || !available) return
        extendingFlow = true
        graph.scope.launch {
            try {
                val last = mutable.value.queue.tracks.takeLast(100).map { it.id }
                val tracks = graph.api.mix("flow", last)
                if (flow !== token || owner?.scope != account.scope || tracks.isEmpty()) return@launch
                appendFlowTracks(player, account, tracks)
            } catch (_: IOException) {
                nextFlowAttempt = SystemClock.elapsedRealtime() + 5000
            } finally {
                extendingFlow = false
            }
        }
    }

    private fun appendFlowTracks(player: ExoPlayer, account: Account, tracks: List<Track>) {
        val ended = player.playbackState == Player.STATE_ENDED
        val drop = (player.mediaItemCount + tracks.size - QUEUE_LIMIT).coerceIn(0, player.currentMediaItemIndex)
        if (drop > 0) player.removeMediaItems(0, drop)
        val first = player.mediaItemCount
        player.addMediaItems(tracks.map { mediaItem(account, it) })
        if (ended) {
            player.seekToDefaultPosition(first)
            player.prepare()
            player.play()
        }
    }

    fun enqueue(command: Player?, track: Track, next: Boolean): Boolean {
        val account = owner ?: return false
        val player = command ?: return false
        if (player.mediaItemCount >= QUEUE_LIMIT) return false
        val index = if (next && player.mediaItemCount > 0) player.currentMediaItemIndex + 1 else player.mediaItemCount
        player.addMediaItem(index, mediaItem(account, track.copy(albumGainDb = null)))
        if (player.playbackState == Player.STATE_IDLE) player.prepare()
        return true
    }

    fun toggle(command: Player?) {
        command ?: return
        if (command.playWhenReady && command.playbackState != Player.STATE_ENDED) {
            command.pause()
        } else {
            if (command.playbackState == Player.STATE_IDLE) command.prepare()
            if (command.playbackState == Player.STATE_ENDED) command.seekToDefaultPosition()
            command.play()
        }
    }

    fun cycleRepeat(command: Player?) {
        command ?: return
        command.repeatMode = when (command.repeatMode) {
            Player.REPEAT_MODE_OFF -> Player.REPEAT_MODE_ALL
            Player.REPEAT_MODE_ALL -> Player.REPEAT_MODE_ONE
            else -> Player.REPEAT_MODE_OFF
        }
    }

    fun toggleShuffle(command: Player?) {
        if (command == null) return
        val player = audio ?: return
        val state = mutable.value.queue
        val next = !state.shuffle
        val first = state.index + 1
        if (next && first < state.tracks.lastIndex && state.tracks.size == player.mediaItemCount) {
            val order = (first until player.mediaItemCount).shuffled()
            val tracks = state.tracks.take(first) + order.map(state.tracks::get)
            replaceQueue(state.copy(shuffle = next, tracks = tracks))
            player.replaceMediaItems(first, player.mediaItemCount, order.map(player::getMediaItemAt))
        } else {
            replaceQueue(state.copy(shuffle = next))
        }
        persist()
        updateCloud()
    }

    fun loadRemote() {
        val remote = mutable.value.conflict ?: return
        rememberListen()
        apply(remote)
        persist()
    }

    fun keepLocal() {
        val remote = mutable.value.conflict ?: return
        mutable.value = mutable.value.copy(conflict = null)
        queueDirty = true
        ++queueEpoch
        replaceQueue(mutable.value.queue.copy(revision = remote.revision))
        persist()
        updateCloud()
    }

    override fun onEvents(player: Player, events: Player.Events) {
        val readTracks = timelineChanged
        timelineChanged = false
        if (applying || owner == null) return
        val previous = mutable.value
        val queue = readQueue(player, previous.queue, readTracks)
        replaceQueue(queue)
        val duration = player.duration.takeIf { it >= 0 } ?: queue.tracks.getOrNull(queue.index)?.durationMs ?: 0
        mutable.value = mutable.value.copy(
            durationMs = duration,
            playing = player.isPlaying,
            buffering = player.playWhenReady && player.playbackState == Player.STATE_BUFFERING,
            error = player.playerError?.let {
                previous.error ?: graph.context.getString(R.string.playback_interrupted)
            }
        )
        if (events.contains(Player.EVENT_POSITION_DISCONTINUITY)) sample = null
        if (events.containsAny(
                Player.EVENT_MEDIA_ITEM_TRANSITION,
                Player.EVENT_IS_PLAYING_CHANGED,
                Player.EVENT_POSITION_DISCONTINUITY,
                Player.EVENT_TIMELINE_CHANGED,
                Player.EVENT_REPEAT_MODE_CHANGED
            )
        ) {
            rememberListen()
            persist()
            updateCloud()
        }
    }

    override fun onTimelineChanged(timeline: Timeline, reason: Int) {
        if (reason == Player.TIMELINE_CHANGE_REASON_PLAYLIST_CHANGED) timelineChanged = true
    }

    private fun readQueue(player: Player, previous: PlaybackState, timelineChanged: Boolean): PlaybackState {
        val tracks = if (timelineChanged) {
            List(player.mediaItemCount) { index -> trackOf(player.getMediaItemAt(index)) }.filterNotNull()
                .takeIf { it.size == player.mediaItemCount } ?: previous.tracks
        } else {
            previous.tracks
        }
        val index = player.currentMediaItemIndex.takeIf { it in tracks.indices } ?: -1
        val position = if (index < 0) 0 else player.currentPosition.coerceAtLeast(0)
        val repeat = when (player.repeatMode) {
            Player.REPEAT_MODE_ALL -> "all"
            Player.REPEAT_MODE_ONE -> "one"
            else -> "off"
        }
        return previous.copy(tracks = tracks, index = index, positionMs = position, repeat = repeat)
    }

    override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
        if (applying) return
        if (reason in PLAYBACK_TRANSITIONS || mediaItem?.mediaId != draft?.track?.id) {
            rememberListen()
            draft = null
            sample = null
        }
    }

    override fun onPlayerError(error: PlaybackException) {
        val account = owner ?: return
        val player = audio ?: return
        val item = player.currentMediaItem ?: return
        val track = trackOf(item) ?: return
        val canRetry = error.errorCode in DECODING_ERRORS &&
            graph.connectivity.online.value &&
            item.localConfiguration?.uri?.getQueryParameter("format") != "mp3" &&
            !graph.offline.isSaved(account, track)
        if (canRetry) {
            val at = player.currentPosition
            val index = player.currentMediaItemIndex
            graph.scope.launch {
                if (audio === player && owner?.scope == account.scope && player.currentMediaItem === item) {
                    player.replaceMediaItem(index, mediaItem(account, track, AudioQuality.COMPATIBLE))
                    player.seekTo(index, at)
                    player.prepare()
                }
            }
        } else {
            val message = if (graph.connectivity.online.value) {
                graph.context.getString(R.string.playback_unavailable)
            } else {
                graph.context.getString(R.string.playback_offline)
            }
            mutable.value = mutable.value.copy(error = message)
        }
    }

    private fun readPosition() {
        val player = audio ?: return
        val queue = mutable.value.queue
        if (queue.index >= 0 &&
            player.isPlaying
        ) {
            replaceQueue(queue.copy(positionMs = player.currentPosition.coerceAtLeast(0)))
        }
    }

    private fun replaceQueue(queue: PlaybackState) {
        val previous = mutable.value.queue
        if (queue == previous) return
        if (queue.tracks != previous.tracks) {
            queueDirty = true
            ++queueEpoch
        }
        ++epoch
        dirty = true
        mutable.value = mutable.value.copy(queue = queue)
    }

    private fun sampleListening() {
        val player = audio ?: return
        if (!player.isPlaying) {
            sample = null
            return
        }
        val track = mutable.value.track ?: return
        val now = Sample(SystemClock.elapsedRealtime(), player.currentPosition)
        val before = sample
        sample = now
        if (before == null) return
        val gain = (now.position - before.position).coerceAtMost((now.time - before.time) * 3 / 2)
        if (gain <= 0) return
        val current =
            draft ?: Draft(UUID.randomUUID().toString(), track, System.currentTimeMillis()).also { draft = it }
        current.listened += gain
    }

    private fun rememberListen() {
        val current = draft ?: return
        if (current.listened < listeningThreshold(current.track.durationMs) ||
            current.listened <= current.queued
        ) {
            return
        }
        val account = owner ?: return
        val item = PendingListen(current.id, ListenEvent(current.track.id, current.listened, current.startedAt))
        listens.remember(account.scope, item)
        current.queued = current.listened
    }

    private fun persist() {
        val account = owner ?: return
        preferences.edit().putString(
            account.scope,
            roomtoneJson.encodeToString(
                LocalPlayback(queue = mutable.value.queue, dirty = dirty, queueDirty = queueDirty)
            )
        ).apply()
    }

    fun updateCloud(pull: Boolean = false) {
        val account = owner ?: return
        if (!graph.connectivity.online.value) return
        graph.scope.launch {
            if (owner?.token != account.token) return@launch
            launch { writeListens(account) }
            if (pull) pullCloud(account)
            writeCloud(account)
        }
    }

    private suspend fun pullCloud(account: Account) {
        if (syncing || writing) return
        syncing = true
        try {
            val revision = mutable.value.queue.revision
            val remote = graph.api.playback(account, revision)
            val local = mutable.value
            val requestChanged = owner?.token != account.token || writing || revision != local.queue.revision
            if (!requestChanged && remote != null && remote.revision != revision) {
                if (dirty || local.playing) {
                    mutable.value = local.copy(conflict = remote, syncError = null)
                } else {
                    apply(remote)
                    persist()
                }
            }
        } catch (error: IOException) {
            if (owner?.token == account.token) {
                mutable.value = mutable.value.copy(syncError = localizedFailure(graph.context, error))
            }
        } finally {
            syncing = false
        }
    }

    private suspend fun writeCloud(account: Account) {
        if (writing || owner?.token != account.token) return
        writing = true
        try {
            saveQueue(account)
            persist()
        } catch (error: IOException) {
            if (owner?.token != account.token) return
            val conflict = (error as? ApiFailure)?.problem?.playback
            mutable.value =
                mutable.value.copy(
                    conflict = conflict ?: mutable.value.conflict,
                    syncError = if (conflict ==
                        null
                    ) {
                        localizedFailure(graph.context, error)
                    } else {
                        null
                    }
                )
        } finally {
            writing = false
        }
    }

    private suspend fun writeListens(account: Account) {
        if (recording || owner?.token != account.token) return
        recording = true
        try {
            graph.api.sendListens(account, listens) { owner?.token == account.token }
        } catch (_: IOException) {
            // The outbox retains events after a failed request and retries on the next sync.
        } finally {
            recording = false
        }
    }

    private suspend fun saveQueue(account: Account) {
        val local = mutable.value
        if (!dirty || local.conflict != null) return
        val at = epoch
        val queueAt = queueEpoch
        val saved = graph.api.saveQueue(account, local.queue, queueDirty)
        if (owner?.token != account.token) return
        dirty = at != epoch
        queueDirty = queueAt != queueEpoch
        val state = mutable.value.queue.copy(
            revision = saved.revision,
            device = saved.device,
            updatedAt = saved.updatedAt
        )
        mutable.value = mutable.value.copy(queue = state, syncError = null)
    }

    fun removeLocal(account: Account) {
        if (owner?.scope == account.scope) {
            draft = null
            sample = null
            owner = null
            apply(PlaybackState())
        }
        preferences.edit().remove(account.scope).apply()
        listens.remove(account.scope)
    }

    private fun trackOf(item: MediaItem): Track? = item.mediaMetadata.extras?.getString("track")?.let { text ->
        runCatching { roomtoneJson.decodeFromString<Track>(text) }.getOrNull()
    }

    private fun repeatMode(mode: String): Int = when (mode) {
        "all" -> Player.REPEAT_MODE_ALL
        "one" -> Player.REPEAT_MODE_ONE
        else -> Player.REPEAT_MODE_OFF
    }

    companion object {
        private val PLAYBACK_TRANSITIONS = setOf(
            Player.MEDIA_ITEM_TRANSITION_REASON_AUTO,
            Player.MEDIA_ITEM_TRANSITION_REASON_REPEAT,
            Player.MEDIA_ITEM_TRANSITION_REASON_SEEK
        )

        private val DECODING_ERRORS = setOf(
            PlaybackException.ERROR_CODE_DECODING_FORMAT_UNSUPPORTED,
            PlaybackException.ERROR_CODE_DECODER_INIT_FAILED,
            PlaybackException.ERROR_CODE_DECODING_FAILED
        )
    }
}
