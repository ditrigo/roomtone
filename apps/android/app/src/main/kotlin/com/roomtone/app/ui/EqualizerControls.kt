package com.roomtone.app.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Slider
import androidx.compose.material3.Switch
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
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.roomtone.app.R
import com.roomtone.app.playback.EqualizerPreset
import com.roomtone.app.playback.equalizerBands
import kotlin.math.roundToInt

@Composable
internal fun EqualizerControls() {
    val settings = LocalRoom.current.graph.equalizer
    val profile by settings.profile.collectAsStateWithLifecycle()
    val title = stringResource(R.string.equalizer)
    SectionLabel(title)
    Column(Modifier.padding(horizontal = 17.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(stringResource(R.string.equalizer_enable), Modifier.weight(1f))
            Switch(
                checked = profile.enabled,
                onCheckedChange = { enabled -> settings.update { it.copy(enabled = enabled) } },
                modifier = Modifier.semantics { contentDescription = title }
            )
        }
        if (profile.enabled) {
            EqualizerPresetSetting(EqualizerPreset.entries.find { it.gains == profile.gains }) { preset ->
                settings.update { it.copy(gains = preset.gains) }
            }
            equalizerBands.forEachIndexed { index, frequency ->
                val label = if (frequency < 1000) {
                    stringResource(R.string.equalizer_hz, frequency)
                } else {
                    stringResource(R.string.equalizer_khz, frequency / 1000)
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(label, Modifier.width(62.dp))
                    Slider(
                        value = profile.gains[index].toFloat(),
                        onValueChange = { value ->
                            val gain = value.roundToInt()
                            settings.update { active ->
                                active.copy(gains = active.gains.mapIndexed { i, old -> if (i == index) gain else old })
                            }
                        },
                        modifier = Modifier.weight(1f).semantics { contentDescription = label },
                        valueRange = -12f..12f,
                        steps = 23
                    )
                    Text(stringResource(R.string.equalizer_gain, profile.gains[index]), Modifier.width(52.dp))
                }
            }
            TextButton(onClick = { settings.update { it.copy(gains = EqualizerPreset.FLAT.gains) } }) {
                Text(stringResource(R.string.equalizer_reset))
            }
        }
    }
}

@Composable
private fun EqualizerPresetSetting(preset: EqualizerPreset?, onSelect: (EqualizerPreset) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val label = stringResource(R.string.equalizer_preset)
    val selected = stringResource(preset.labelResource())
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(label, Modifier.weight(1f))
        Column {
            TextButton(
                onClick = { open = true },
                modifier = Modifier.semantics { contentDescription = "$label, $selected" }
            ) {
                Text(selected)
            }
            DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
                EqualizerPreset.entries.forEach { option ->
                    DropdownMenuItem(
                        text = { Text(stringResource(option.labelResource())) },
                        onClick = {
                            open = false
                            onSelect(option)
                        }
                    )
                }
            }
        }
    }
}

private fun EqualizerPreset?.labelResource(): Int = when (this) {
    EqualizerPreset.FLAT -> R.string.equalizer_preset_flat
    EqualizerPreset.BASS -> R.string.equalizer_preset_bass
    EqualizerPreset.TREBLE -> R.string.equalizer_preset_treble
    EqualizerPreset.VOCALS -> R.string.equalizer_preset_vocals
    EqualizerPreset.ROCK -> R.string.equalizer_preset_rock
    EqualizerPreset.POP -> R.string.equalizer_preset_pop
    EqualizerPreset.ELECTRONIC -> R.string.equalizer_preset_electronic
    EqualizerPreset.JAZZ -> R.string.equalizer_preset_jazz
    EqualizerPreset.CLASSICAL -> R.string.equalizer_preset_classical
    null -> R.string.equalizer_preset_custom
}
