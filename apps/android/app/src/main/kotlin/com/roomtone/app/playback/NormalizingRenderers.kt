package com.roomtone.app.playback

import android.content.Context
import androidx.media3.common.C
import androidx.media3.common.Timeline
import androidx.media3.common.audio.AudioProcessor
import androidx.media3.common.audio.BaseAudioProcessor
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.audio.AudioSink
import androidx.media3.exoplayer.audio.DefaultAudioSink
import java.nio.ByteBuffer
import kotlin.math.pow
import kotlin.math.roundToInt

@UnstableApi
internal class NormalizingRenderers(context: Context, private val equalizer: () -> List<Int>) :
    DefaultRenderersFactory(context) {
    override fun buildAudioSink(
        context: Context,
        enableFloatOutput: Boolean,
        enableAudioTrackPlaybackParams: Boolean
    ): AudioSink = DefaultAudioSink.Builder(context)
        .setAudioProcessors(arrayOf(Normalization(), EqualizerProcessor(equalizer)))
        .build()
}

@UnstableApi
internal class Normalization : BaseAudioProcessor() {
    private var gain = 1.0

    override fun onConfigure(inputAudioFormat: AudioProcessor.AudioFormat): AudioProcessor.AudioFormat =
        if (inputAudioFormat.encoding == C.ENCODING_PCM_16BIT) inputAudioFormat else AudioProcessor.AudioFormat.NOT_SET

    override fun onFlush(streamMetadata: AudioProcessor.StreamMetadata) {
        val timeline = streamMetadata.timeline
        val uid = streamMetadata.periodUid
        val index = if (uid == null) C.INDEX_UNSET else timeline.getIndexOfPeriod(uid)
        val db = if (index == C.INDEX_UNSET) {
            0.0
        } else {
            val window = timeline.getPeriod(index, Timeline.Period()).windowIndex
            timeline.getWindow(window, Timeline.Window()).mediaItem.mediaMetadata.extras?.getDouble("gainDb") ?: 0.0
        }
        gain = 10.0.pow(db.coerceIn(-100.0, 60.0) / 20)
    }

    override fun queueInput(inputBuffer: ByteBuffer) {
        if (!inputBuffer.hasRemaining()) return
        val output = replaceOutputBuffer(inputBuffer.remaining())
        if (gain == 1.0) {
            output.put(inputBuffer)
        } else {
            while (inputBuffer.remaining() >= 2) {
                val value = (inputBuffer.short * gain).roundToInt().coerceIn(-32768, 32767)
                output.putShort(value.toShort())
            }
        }
        output.flip()
    }
}
