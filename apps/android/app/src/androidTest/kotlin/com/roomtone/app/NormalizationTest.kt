package com.roomtone.app

import android.content.Context
import android.net.Uri
import android.os.Bundle
import androidx.annotation.OptIn
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import androidx.media3.common.audio.AudioProcessor
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultDataSource
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.audio.DefaultAudioSink
import androidx.media3.exoplayer.audio.TeeAudioProcessor
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.roomtone.app.playback.Crossfade
import com.roomtone.app.playback.EqualizerProcessor
import com.roomtone.app.playback.Normalization
import java.io.File
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.roundToInt
import kotlin.math.sin
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
@OptIn(UnstableApi::class)
class NormalizationTest {
    @Test
    fun decodedPcmUsesEachItemsGainAcrossGaplessTransition() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val amplitudes = ConcurrentHashMap.newKeySet<Int>()
        val probe = TeeAudioProcessor(object : TeeAudioProcessor.AudioBufferSink {
            override fun flush(sampleRateHz: Int, channelCount: Int, encoding: Int) = Unit
            override fun handleBuffer(buffer: ByteBuffer) {
                val samples = buffer.duplicate().order(ByteOrder.LITTLE_ENDIAN).asShortBuffer()
                while (samples.hasRemaining()) amplitudes.add(abs(samples.get().toInt()))
            }
        })
        val renderers = object : DefaultRenderersFactory(context) {
            override fun buildAudioSink(
                context: Context,
                enableFloatOutput: Boolean,
                enableAudioTrackPlaybackParams: Boolean
            ): AudioSink = DefaultAudioSink.Builder(context).setAudioProcessors(arrayOf(Normalization(), probe)).build()
        }
        val finished = CountDownLatch(1)
        lateinit var player: ExoPlayer
        val wav = File.createTempFile("roomtone-gain", ".wav", context.cacheDir)
        try {
            writeTone(wav, 8000)
            val items = listOf(6.0206, -6.0206).mapIndexed { index, db ->
                MediaItem.Builder().setMediaId("gain-$index").setUri(Uri.fromFile(wav))
                    .setMediaMetadata(
                        MediaMetadata.Builder().setExtras(
                            Bundle().apply {
                                putDouble("gainDb", db)
                            }
                        ).build()
                    ).build()
            }
            instrumentation.runOnMainSync {
                player = ExoPlayer.Builder(context, renderers).build()
                player.addListener(object : Player.Listener {
                    override fun onPlaybackStateChanged(playbackState: Int) {
                        if (playbackState == Player.STATE_ENDED) finished.countDown()
                    }
                })
                player.setMediaItems(items)
                player.prepare()
                player.play()
            }
            assertTrue("Decoder did not finish", finished.await(20, TimeUnit.SECONDS))
            assertEquals(setOf(500, 2000), amplitudes.filter { it != 0 }.toSet())
        } finally {
            instrumentation.runOnMainSync { player.release() }
            wav.delete()
        }
    }

    @Test
    fun crossfadeOverlapsAndResumesAtIncomingPosition() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val wav = File.createTempFile("roomtone-crossfade", ".wav", context.cacheDir)
        writeTone(wav, 64000)
        lateinit var player: ExoPlayer
        lateinit var crossfade: Crossfade
        try {
            instrumentation.runOnMainSync {
                player = ExoPlayer.Builder(context).build()
                crossfade = Crossfade(context, DefaultDataSource.Factory(context), player)
                player.setMediaItems(
                    listOf("first", "second").map { id ->
                        MediaItem.Builder().setMediaId(id).setUri(Uri.fromFile(wav)).build()
                    }
                )
                player.prepare()
                player.play()
            }
            var overlapped = false
            var handoff = false
            val deadline = android.os.SystemClock.elapsedRealtime() + 15000
            while (!handoff && android.os.SystemClock.elapsedRealtime() < deadline) {
                instrumentation.runOnMainSync {
                    crossfade.tick(true)
                    if (player.currentMediaItemIndex == 0 &&
                        player.isPlaying &&
                        player.volume in 0.1f..0.85f
                    ) {
                        overlapped = true
                    }
                    if (player.currentMediaItemIndex == 1) {
                        handoff = player.currentPosition in 900..3500 && player.isPlaying && player.volume == 1f
                        assertTrue("Second track restarted after the overlap", player.currentPosition >= 800)
                    }
                }
                Thread.sleep(40)
            }
            assertTrue("Both tracks must play during the fade", overlapped)
            assertTrue("Session player must resume the incoming track", handoff)
            var start = 0L
            instrumentation.runOnMainSync { start = player.currentPosition }
            repeat(8) {
                Thread.sleep(50)
                instrumentation.runOnMainSync {
                    crossfade.tick(true)
                    assertEquals(1, player.currentMediaItemIndex)
                    assertTrue("Playback buffered after the handoff", player.isPlaying)
                    assertEquals(1f, player.volume)
                    assertTrue("Incoming playback position went backwards", player.currentPosition >= start)
                }
            }
        } finally {
            instrumentation.runOnMainSync {
                crossfade.close()
                player.release()
            }
            wav.delete()
        }
    }

    @Test
    fun equalizerAttenuatesItsBandAndUpdatesWithoutReconfiguringAudio() {
        var gains = listOf(0, 0, -12, 0, 0)
        val processor = EqualizerProcessor { gains }
        processor.configure(AudioProcessor.AudioFormat(48_000, 1, C.ENCODING_PCM_16BIT))
        processor.flush(AudioProcessor.StreamMetadata.DEFAULT)
        processor.queueInput(AudioProcessor.EMPTY_BUFFER)
        fun amplitude(frequency: Int): Int {
            val input = ByteBuffer.allocateDirect(9600).order(ByteOrder.nativeOrder())
            repeat(4800) { sample ->
                input.putShort((4000 * sin(2 * PI * frequency * sample / 48_000)).roundToInt().toShort())
            }
            input.flip()
            processor.queueInput(input)
            val samples = processor.output.order(ByteOrder.nativeOrder()).asShortBuffer()
            samples.position(2400)
            var peak = 0
            while (samples.hasRemaining()) peak = maxOf(peak, abs(samples.get().toInt()))
            return peak
        }
        assertTrue(amplitude(1000) in 990..1020)
        assertTrue(amplitude(100) > 3700)
        gains = emptyList()
        assertTrue(amplitude(1000) == 4000)
    }

    @Test
    fun equalizerAccountsForOverlappingBoostsAndKeepsChannelsIndependent() {
        val processor = EqualizerProcessor { listOf(12, 12, 12, 12, 12) }
        processor.configure(AudioProcessor.AudioFormat(48_000, 2, C.ENCODING_PCM_16BIT))
        processor.flush(AudioProcessor.StreamMetadata.DEFAULT)
        val input = ByteBuffer.allocateDirect(4800 * 4).order(ByteOrder.nativeOrder())
        repeat(4800) { sample ->
            input.putShort((32_000 * sin(2 * PI * sample / 48)).roundToInt().toShort())
            input.putShort(0)
        }
        input.flip()
        processor.queueInput(input)

        val samples = processor.output.order(ByteOrder.nativeOrder()).asShortBuffer()
        samples.position(2400 * 2)
        var peak = 0
        while (samples.hasRemaining()) {
            peak = maxOf(peak, abs(samples.get().toInt()))
            assertTrue(samples.get().toInt() == 0)
        }
        assertTrue("Unexpected peak $peak", peak in 27_000..32_000)
    }

    private fun writeTone(wav: File, frames: Int) {
        val pcm = ByteBuffer.allocate(44 + frames * 2).order(ByteOrder.LITTLE_ENDIAN)
        pcm.put("RIFF".toByteArray()).putInt(pcm.capacity() - 8).put("WAVEfmt ".toByteArray()).putInt(16)
        pcm.putShort(1).putShort(1).putInt(16000).putInt(32000).putShort(2).putShort(16)
        pcm.put("data".toByteArray()).putInt(frames * 2)
        repeat(frames) { pcm.putShort(if (it % 32 < 16) 1000 else -1000) }
        wav.writeBytes(pcm.array())
    }
}
