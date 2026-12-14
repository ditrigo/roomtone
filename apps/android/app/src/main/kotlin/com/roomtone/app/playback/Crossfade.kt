package com.roomtone.app.playback

import android.content.Context
import android.os.SystemClock
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.sin

/** Keep the incoming player audible until the session player has caught up. */
@UnstableApi
internal class Crossfade(
    private val context: Context,
    private val source: DataSource.Factory,
    private val main: ExoPlayer,
    private val equalizer: () -> List<Int> = { emptyList() }
) : Player.Listener {
    private var incoming: ExoPlayer? = null
    private var destination: MediaItem? = null
    private var duration = 0L
    private var handingOff = false
    private var handoffSeek = false
    private var handoffStart = 0L
    private var alignments = 0
    private var preloading = false
    private var failedItem: MediaItem? = null

    init {
        main.addListener(this)
    }

    fun close() {
        main.removeListener(this)
        cancel()
    }

    private fun cancel() {
        incoming?.release()
        incoming = null
        destination = null
        duration = 0
        handingOff = false
        handoffSeek = false
        handoffStart = 0
        alignments = 0
        main.volume = 1f
    }

    override fun onPlayWhenReadyChanged(playWhenReady: Boolean, reason: Int) {
        if (!playWhenReady) cancel()
    }

    override fun onPositionDiscontinuity(
        oldPosition: Player.PositionInfo,
        newPosition: Player.PositionInfo,
        reason: Int
    ) {
        if (reason == Player.DISCONTINUITY_REASON_AUTO_TRANSITION) return
        if (handoffSeek && reason == Player.DISCONTINUITY_REASON_SEEK) {
            handoffSeek = false
            return
        }
        cancel()
    }

    override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
        failedItem = null
        val second = incoming ?: return
        if (reason != Player.MEDIA_ITEM_TRANSITION_REASON_AUTO || mediaItem != destination || !second.isPlaying) {
            cancel()
            return
        }
        handingOff = true
        main.volume = 0f
        second.volume = 1f
        align(second)
    }

    private fun align(second: ExoPlayer) {
        alignments++
        handoffSeek = true
        main.seekTo(second.currentPosition)
    }

    fun tick(enabled: Boolean) {
        if (preloading != enabled) {
            preloading = enabled
            main.preloadConfiguration = if (enabled) {
                ExoPlayer.PreloadConfiguration(6_000_000)
            } else {
                ExoPlayer.PreloadConfiguration.DEFAULT
            }
        }
        val allowed =
            enabled && main.playWhenReady && main.playbackSuppressionReason == Player.PLAYBACK_SUPPRESSION_REASON_NONE
        when {
            !allowed -> if (incoming != null) cancel()
            handingOff -> finishHandoff()
            main.isPlaying -> prepareNext()
        }
    }

    private fun finishHandoff() {
        val second = incoming ?: return
        if (!second.isPlaying) {
            cancel()
            return
        }
        if (!main.isPlaying) {
            handoffStart = 0
            main.volume = 0f
            second.volume = 1f
            return
        }
        val now = SystemClock.elapsedRealtime()
        if (handoffStart == 0L) {
            if (alignments < 3 &&
                second.duration - second.currentPosition > 350 &&
                abs(second.currentPosition - main.currentPosition) > 120
            ) {
                align(second)
                return
            }
            handoffStart = now
        }
        // These are two copies of the same recording, so a linear ramp keeps their sum steady.
        val phase = ((now - handoffStart) / 120f).coerceIn(0f, 1f)
        main.volume = phase
        second.volume = 1f - phase
        if (phase == 1f) cancel()
    }

    private fun prepareNext() {
        val next = main.nextMediaItemIndex
        if (main.repeatMode == Player.REPEAT_MODE_ONE || next == C.INDEX_UNSET || main.duration <= 0) {
            if (incoming != null) cancel()
            return
        }
        val item = main.getMediaItemAt(next)
        val left = main.duration - main.currentPosition
        if (incoming != null && item != destination) cancel()
        if (left !in 0..8000 || failedItem == item) return
        val second = incoming ?: ExoPlayer.Builder(context, NormalizingRenderers(context, equalizer))
            .setMediaSourceFactory(DefaultMediaSourceFactory(source))
            .setAudioAttributes(main.audioAttributes, false)
            .build().also {
                destination = item
                incoming = it
                it.volume = 0f
                it.setMediaItem(item)
                it.prepare()
            }
        mix(second, item, left)
    }

    private fun mix(second: ExoPlayer, item: MediaItem, left: Long) {
        if (second.playerError != null) {
            failedItem = item
            cancel()
            return
        }
        if (second.duration <= 0 || second.playbackState != Player.STATE_READY) return
        val window = minOf(5000, main.duration / 2, second.duration / 2)
        if (left > window || window <= 0) return
        if (!second.playWhenReady) {
            duration = left.coerceAtLeast(1)
            second.play()
        }
        if (second.isPlaying) {
            val phase = (second.currentPosition.toDouble() / duration).coerceIn(0.0, 1.0) * PI / 2
            main.volume = cos(phase).toFloat()
            second.volume = sin(phase).toFloat()
        }
    }
}
