package com.roomtone.app.playback

import android.content.Context
import androidx.media3.common.C
import androidx.media3.common.audio.AudioProcessor
import androidx.media3.common.audio.BaseAudioProcessor
import androidx.media3.common.util.UnstableApi
import java.nio.ByteBuffer
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.log10
import kotlin.math.pow
import kotlin.math.roundToInt
import kotlin.math.sin
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

internal val equalizerBands = listOf(60, 250, 1000, 4000, 12000)

internal enum class EqualizerPreset(val gains: List<Int>) {
    FLAT(listOf(0, 0, 0, 0, 0)),
    BASS(listOf(6, 3, 0, 0, 0)),
    TREBLE(listOf(0, 0, 0, 3, 5)),
    VOCALS(listOf(-3, -2, 2, 4, 0)),
    ROCK(listOf(4, 1, -2, 3, 3)),
    POP(listOf(-1, 2, 3, 2, -1)),
    ELECTRONIC(listOf(5, 0, -2, 1, 5)),
    JAZZ(listOf(2, 1, 0, 2, 3)),
    CLASSICAL(listOf(2, 0, -1, 1, 4))
}

internal data class EqualizerProfile(val enabled: Boolean, val gains: List<Int>)

internal class EqualizerSettings(context: Context) {
    private val preferences = context.getSharedPreferences("roomtone_equalizer", Context.MODE_PRIVATE)
    private val current = MutableStateFlow(
        EqualizerProfile(
            preferences.getBoolean("enabled", false),
            equalizerBands.map { preferences.getInt("band_$it", 0).coerceIn(-12, 12) }
        )
    )
    val profile = current.asStateFlow()

    fun activeGains(): List<Int> = current.value.let { if (it.enabled) it.gains else emptyList() }

    fun update(change: (EqualizerProfile) -> EqualizerProfile) {
        val profile = change(current.value)
        if (profile == current.value) return
        current.value = profile
        preferences.edit().apply {
            putBoolean("enabled", profile.enabled)
            equalizerBands.forEachIndexed { index, frequency -> putInt("band_$frequency", profile.gains[index]) }
        }.apply()
    }
}

@UnstableApi
internal class EqualizerProcessor(private val currentGains: () -> List<Int>) : BaseAudioProcessor() {
    private var applied: List<Int>? = null
    private var current = EqualizerFilterBank(emptyList(), 1.0)
    private var previous: EqualizerFilterBank? = null
    private var transitionFrames = 0
    private var channel = 0

    override fun onConfigure(inputAudioFormat: AudioProcessor.AudioFormat): AudioProcessor.AudioFormat =
        if (inputAudioFormat.encoding == C.ENCODING_PCM_16BIT) inputAudioFormat else AudioProcessor.AudioFormat.NOT_SET

    override fun onFlush(streamMetadata: AudioProcessor.StreamMetadata) {
        applied = null
        previous = null
        transitionFrames = 0
        channel = 0
    }

    private fun update(gains: List<Int>) {
        val rate = inputAudioFormat.sampleRate
        val bands = equalizerBands.zip(gains)
            .filter { (frequency, gain) -> frequency < rate * 0.49 && gain != 0 }
            .map { (frequency, gain) -> PeakingBand(rate, frequency, gain) }
        if (applied != null && (!current.isFlat || bands.isNotEmpty())) {
            previous = current
        }
        current = EqualizerFilterBank(
            bands.map { band -> Array(inputAudioFormat.channelCount) { PeakingFilter(band) } },
            equalizerPreamp(bands, rate)
        )
        applied = gains
    }

    override fun queueInput(inputBuffer: ByteBuffer) {
        if (!inputBuffer.hasRemaining()) return
        val gains = currentGains()
        if (previous == null && gains != applied) update(gains)
        val output = replaceOutputBuffer(inputBuffer.remaining())
        val channels = inputAudioFormat.channelCount
        if (current.isFlat && previous == null) {
            channel = (channel + inputBuffer.remaining() / Short.SIZE_BYTES) % channels
            output.put(inputBuffer)
        } else {
            val frames = maxOf(1, inputAudioFormat.sampleRate / 100)
            while (inputBuffer.remaining() >= Short.SIZE_BYTES) {
                val old = previous
                val input = inputBuffer.short.toDouble()
                val sample = current.apply(input, channel)
                val mixed = if (old == null) {
                    sample
                } else {
                    val mix = transitionFrames.toDouble() / frames
                    old.apply(input, channel) * (1 - mix) + sample * mix
                }
                output.putShort(mixed.roundToInt().coerceIn(-32768, 32767).toShort())
                channel = (channel + 1) % channels
                if (old != null && channel == 0 && ++transitionFrames == frames) {
                    previous = null
                    transitionFrames = 0
                }
            }
        }
        output.flip()
    }
}

private class EqualizerFilterBank(private val filters: List<Array<PeakingFilter>>, private val preamp: Double) {
    val isFlat get() = filters.isEmpty()

    fun apply(input: Double, channel: Int): Double {
        var sample = input * preamp
        for (band in filters) sample = band[channel].apply(sample)
        return sample
    }
}

private val responseFrequencies = equalizerBands.zipWithNext().flatMap { (frequency, next) ->
    List(8) { step -> frequency * (next.toDouble() / frequency).pow(step / 8.0) }
} + equalizerBands.last().toDouble()

private fun equalizerPreamp(bands: List<PeakingBand>, sampleRate: Int): Double {
    if (bands.none { it.gain > 0 }) return 1.0

    // Each band's dB response is monotone between adjacent points that include its center.
    // Sum the endpoint maxima to bound the combined boost throughout each interval.
    var peakDb = 0.0
    var previous = bands.map { 0.0 }
    for (frequency in responseFrequencies) {
        if (frequency >= sampleRate / 2.0) break
        val angle = 2 * PI * frequency / sampleRate
        val cosine = cos(angle)
        val sine = sin(angle)
        val response = bands.map { it.responseDb(cosine, sine) }
        peakDb = maxOf(peakDb, response.indices.sumOf { maxOf(response[it], previous[it]) })
        previous = response
    }
    peakDb = maxOf(peakDb, previous.sumOf { maxOf(it, 0.0) })
    return 10.0.pow(-peakDb / 20)
}

private class PeakingBand(sampleRate: Int, frequency: Int, val gain: Int) {
    private val a = 10.0.pow(gain / 40.0)
    private val angle = 2 * PI * frequency / sampleRate
    val cosine = cos(angle)
    val boost = sin(angle) / (2 * 0.9) * a
    val cut = sin(angle) / (2 * 0.9) / a

    fun responseDb(cosine: Double, sine: Double): Double {
        val difference = (cosine - this.cosine) * (cosine - this.cosine)
        val numerator = boost * sine
        val denominator = cut * sine
        return 10 * log10((difference + numerator * numerator) / (difference + denominator * denominator))
    }
}

// Transposed direct form II with independent filter state per audio channel.
private class PeakingFilter(band: PeakingBand) {
    private val scale = 1 + band.cut
    private val b0 = (1 + band.boost) / scale
    private val b1 = -2 * band.cosine / scale
    private val b2 = (1 - band.boost) / scale
    private val a2 = (1 - band.cut) / scale
    private var z1 = 0.0
    private var z2 = 0.0

    fun apply(input: Double): Double {
        val output = input * b0 + z1
        z1 = input * b1 - output * b1 + z2
        z2 = input * b2 - output * a2
        return output
    }
}
