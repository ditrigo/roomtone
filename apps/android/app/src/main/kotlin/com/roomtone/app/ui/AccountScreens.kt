package com.roomtone.app.ui

import android.text.format.Formatter
import androidx.annotation.OptIn
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material.icons.filled.BarChart
import androidx.compose.material.icons.filled.Devices
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.PersonAdd
import androidx.compose.material.icons.filled.Security
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.common.util.UnstableApi
import com.roomtone.app.R
import com.roomtone.app.data.AudioQuality
import com.roomtone.app.data.Session
import java.text.NumberFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import kotlinx.serialization.json.JsonPrimitive

@Composable
private fun AudioQualitySetting(
    label: Int,
    quality: AudioQuality,
    enabled: Boolean,
    help: Int? = null,
    onSelect: (AudioQuality) -> Unit
) {
    var open by remember { mutableStateOf(false) }
    val options = mapOf(
        AudioQuality.ORIGINAL to R.string.settings_original,
        AudioQuality.COMPATIBLE to R.string.settings_compatible,
        AudioQuality.ECONOMY to R.string.settings_economy
    )
    Row(verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(stringResource(label), style = MaterialTheme.typography.titleMedium)
            if (help != null) {
                Text(stringResource(help), color = MutedTone, style = MaterialTheme.typography.bodySmall)
            }
        }
        Column {
            val labelText = stringResource(label)
            TextButton(
                enabled = enabled,
                onClick = { open = true },
                modifier = Modifier.semantics { contentDescription = labelText }
            ) {
                Text(stringResource(options.getValue(quality)))
            }
            DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
                options.forEach { (value, text) ->
                    DropdownMenuItem(text = { Text(stringResource(text)) }, onClick = {
                        open = false
                        if (value != quality) onSelect(value)
                    })
                }
            }
        }
    }
}

@Composable
fun SettingsScreen() {
    val room = LocalRoom.current
    val settings by room.graph.settings.collectAsStateWithLifecycle()
    val online by room.graph.connectivity.online.collectAsStateWithLifecycle()
    val sessions = resource("sessions", room.graph.api::sessions)
    var signedOut by remember { mutableStateOf(false) }
    var target by remember { mutableStateOf<Session?>(null) }
    var pending by remember { mutableStateOf(false) }
    val scrobble = stringResource(R.string.settings_scrobble)
    fun updateQuality(field: String, quality: AudioQuality) {
        pending = true
        room.action {
            try {
                room.graph.changeSetting(field, JsonPrimitive(quality.value))
            } finally {
                pending = false
            }
        }
    }
    LazyColumn(contentPadding = PaddingValues(bottom = 16.dp)) {
        item {
            Text(
                stringResource(R.string.settings_signed_in, room.account.user.name),
                Modifier.padding(horizontal = 18.dp),
                color = MutedTone
            )
            SectionLabel(stringResource(R.string.settings_playback))
            Column(Modifier.padding(horizontal = 17.dp)) {
                AudioQualitySetting(
                    R.string.settings_wifi_quality,
                    settings.streamingQuality(false),
                    online && !pending
                ) {
                    updateQuality("wifiQuality", it)
                }
                AudioQualitySetting(
                    R.string.settings_mobile_quality,
                    settings.streamingQuality(true),
                    online && !pending
                ) {
                    updateQuality("mobileQuality", it)
                }
                AudioQualitySetting(
                    R.string.settings_download_quality,
                    settings.downloadQuality,
                    online && !pending,
                    R.string.settings_download_quality_help
                ) {
                    updateQuality("downloadQuality", it)
                }
                HorizontalDivider(Modifier.padding(vertical = 9.dp), color = DividerTone)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(stringResource(R.string.crossfade), Modifier.weight(1f))
                    Switch(checked = settings.crossfade, enabled = online && !pending, onCheckedChange = { checked ->
                        pending = true
                        room.action {
                            try {
                                room.graph.changeSetting("crossfade", JsonPrimitive(checked))
                            } finally {
                                pending = false
                            }
                        }
                    })
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(scrobble, style = MaterialTheme.typography.titleMedium)
                        Text(
                            stringResource(R.string.settings_scrobble_help),
                            color = MutedTone,
                            style = MaterialTheme.typography.bodySmall
                        )
                    }
                    Switch(
                        checked = settings.scrobble,
                        enabled = online && !pending,
                        modifier = Modifier.semantics { contentDescription = scrobble },
                        onCheckedChange = { checked ->
                            pending = true
                            room.action {
                                try {
                                    room.graph.changeSetting("scrobble", JsonPrimitive(checked))
                                } finally {
                                    pending = false
                                }
                            }
                        }
                    )
                }
            }
            EqualizerControls()
            SectionLabel(stringResource(R.string.settings_account))
            Column(Modifier.padding(horizontal = 13.dp)) {
                ActionLine(stringResource(R.string.downloads), Icons.Default.Download) {
                    room.nav.navigate("downloads")
                }
                ActionLine(stringResource(R.string.listening_history), Icons.Default.History) {
                    room.nav.navigate("history")
                }
                ActionLine(stringResource(R.string.listening_stats), Icons.Default.BarChart) {
                    room.nav.navigate("stats")
                }
                if (room.account.user.role ==
                    "admin"
                ) {
                    ActionLine(stringResource(R.string.manage_users), Icons.Default.Security) {
                        room.nav.navigate("users")
                    }
                }
            }
            SectionLabel(stringResource(R.string.settings_devices))
            sessions.Show { all ->
                Column(Modifier.padding(horizontal = 16.dp)) {
                    all.forEach { device ->
                        Row(
                            Modifier.fillMaxWidth().padding(vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(Icons.Default.Devices, null, tint = MutedTone)
                            Column(Modifier.weight(1f).padding(horizontal = 10.dp)) {
                                Text(
                                    device.device +
                                        if (device.current) {
                                            " · " + stringResource(
                                                R.string.settings_device_here
                                            )
                                        } else {
                                            ""
                                        },
                                    style = MaterialTheme.typography.titleSmall
                                )
                                Text(
                                    stringResource(R.string.settings_device_last_seen, timestamp(device.lastSeen)),
                                    color = MutedTone,
                                    style = MaterialTheme.typography.bodySmall
                                )
                            }
                            if (!device.current) {
                                TextButton(onClick = {
                                    target = device
                                }) { Text(stringResource(R.string.settings_revoke)) }
                            }
                        }
                        HorizontalDivider(color = DividerTone)
                    }
                }
            }
            Column(Modifier.padding(13.dp)) {
                ActionLine(stringResource(R.string.sign_out), Icons.AutoMirrored.Filled.Logout) {
                    signedOut =
                        true
                }
            }
        }
    }
    if (signedOut) {
        AlertDialog(
            onDismissRequest = { signedOut = false },
            title = { Text(stringResource(R.string.sign_out_title)) },
            text = { Text(stringResource(R.string.sign_out_warning)) },
            dismissButton = { TextButton(onClick = { signedOut = false }) { Text(stringResource(R.string.cancel)) } },
            confirmButton = {
                TextButton(onClick = {
                    signedOut = false
                    room.action { room.graph.signOut() }
                }) { Text(stringResource(R.string.sign_out)) }
            }
        )
    }
    target?.let { device ->
        AlertDialog(
            onDismissRequest = { target = null },
            title = { Text(stringResource(R.string.settings_revoke_title)) },
            text = { Text(stringResource(R.string.settings_revoke_help, device.device)) },
            dismissButton = { TextButton(onClick = { target = null }) { Text(stringResource(R.string.cancel)) } },
            confirmButton = {
                TextButton(onClick = {
                    room.action {
                        room.graph.api.revoke(device.id)
                        target = null
                        sessions.reload()
                    }
                }) { Text(stringResource(R.string.settings_revoke_confirm)) }
            }
        )
    }
}

@Composable
fun UsersScreen() {
    val room = LocalRoom.current
    if (room.account.user.role != "admin") {
        NoticeBlock(stringResource(R.string.settings_admin_required))
        return
    }
    val users = resource("users", room.graph.api::users)
    var add by remember { mutableStateOf(false) }
    var username by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    var createAccount by remember { mutableStateOf(false) }
    var role by remember { mutableStateOf("listener") }
    var change by remember { mutableStateOf("") }
    var adding by remember { mutableStateOf(false) }
    Column {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 17.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(stringResource(R.string.manage_users), Modifier.weight(1f), color = MutedTone)
            Button(onClick = { add = true }) {
                Icon(Icons.Default.PersonAdd, null)
                Text(stringResource(R.string.settings_add_user), Modifier.padding(start = 6.dp))
            }
        }
        users.Show { entries ->
            LazyColumn(contentPadding = PaddingValues(horizontal = 15.dp, vertical = 6.dp)) {
                items(entries, key = { it.name }) { user ->
                    Row(
                        Modifier.fillMaxWidth().padding(vertical = 9.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(Modifier.weight(1f)) {
                            Text(user.name, style = MaterialTheme.typography.titleMedium)
                            Text(
                                if (user.enabled) {
                                    stringResource(
                                        R.string.settings_active
                                    )
                                } else {
                                    stringResource(R.string.settings_disabled)
                                },
                                color = MutedTone
                            )
                        }
                        Column {
                            TextButton(onClick = { change = user.name }) {
                                Text(
                                    if (user.role ==
                                        "admin"
                                    ) {
                                        stringResource(R.string.settings_admin)
                                    } else {
                                        stringResource(R.string.settings_listener)
                                    }
                                )
                            }
                            DropdownMenu(expanded = change == user.name, onDismissRequest = { change = "" }) {
                                for (next in listOf("listener", "admin")) {
                                    DropdownMenuItem(text = {
                                        Text(
                                            if (next ==
                                                "admin"
                                            ) {
                                                stringResource(R.string.settings_admin)
                                            } else {
                                                stringResource(R.string.settings_listener)
                                            }
                                        )
                                    }, onClick = {
                                        change = ""
                                        room.action {
                                            room.graph.api.updateUser(user.name, "role", JsonPrimitive(next))
                                            users.reload()
                                            if (room.account.user.name == user.name) room.graph.refreshIdentity()
                                        }
                                    })
                                }
                            }
                        }
                        val accessLabel = stringResource(R.string.settings_user_access, user.name)
                        Switch(
                            checked = user.enabled,
                            modifier = Modifier.semantics {
                                contentDescription = accessLabel
                            },
                            onCheckedChange = { enabled ->
                                room.action {
                                    room.graph.api.updateUser(user.name, "enabled", JsonPrimitive(enabled))
                                    users.reload()
                                    if (room.account.user.name == user.name) room.graph.refreshIdentity()
                                }
                            }
                        )
                    }
                    HorizontalDivider(color = DividerTone)
                }
            }
        }
    }
    if (add) {
        AlertDialog(
            onDismissRequest = {
                if (!adding) {
                    add = false
                    password = ""
                }
            },
            title = { Text(stringResource(R.string.settings_add_user)) },
            text = {
                Column {
                    OutlinedTextField(username, {
                        username = it.take(64)
                    }, label = { Text(stringResource(R.string.username)) }, singleLine = true)
                    OutlinedTextField(
                        password,
                        { password = it.take(1024) },
                        label = { Text(stringResource(R.string.password)) },
                        visualTransformation = PasswordVisualTransformation(),
                        singleLine = true
                    )
                    FilterChip(
                        selected = createAccount,
                        onClick = { createAccount = !createAccount },
                        label = { Text(stringResource(R.string.create_music_account)) }
                    )
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilterChip(selected = role == "listener", onClick = {
                            role = "listener"
                        }, label = { Text(stringResource(R.string.settings_listener)) })
                        FilterChip(selected = role == "admin", onClick = { role = "admin" }, label = {
                            Text(stringResource(R.string.settings_admin))
                        })
                    }
                }
            },
            dismissButton = {
                TextButton(enabled = !adding, onClick = {
                    add = false
                    password = ""
                }) { Text(stringResource(R.string.cancel)) }
            },
            confirmButton = {
                TextButton(
                    enabled = username.isNotBlank() &&
                        password.isNotBlank() &&
                        !adding &&
                        (!createAccount || password.length >= 12),
                    onClick = {
                        adding = true
                        room.action {
                            try {
                                room.graph.api.addUser(username.trim(), role, password, createAccount)
                                users.reload()
                                username = ""
                                password = ""
                                createAccount = false
                                role = "listener"
                                add = false
                            } finally {
                                adding = false
                            }
                        }
                    }
                ) { Text(stringResource(R.string.settings_grant_access)) }
            }
        )
    }
}

@OptIn(UnstableApi::class)
@Composable
fun HistoryScreen() {
    val room = LocalRoom.current
    val (state, more) = paginated("history", room.graph.api::history)
    state.initial.Show {
        if (state.items.isEmpty()) {
            NoticeBlock(
                stringResource(R.string.nothing_played),
                stringResource(R.string.history_empty_help),
                Icons.Default.History
            )
        } else {
            LazyColumn(contentPadding = PaddingValues(bottom = 16.dp)) {
                itemsIndexed(state.items) { index, event ->
                    Text(
                        timestamp(event.playedAt),
                        Modifier.padding(start = 17.dp, top = 9.dp),
                        color = MutedTone,
                        style = MaterialTheme.typography.labelSmall
                    )
                    TrackRow(event.track, {
                        room.graph.playback.play(room.controller, state.items.map { it.track }, index)
                    })
                }
                item { MoreButton(state, more) }
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
fun StatsScreen() {
    val room = LocalRoom.current
    val locale = LocalConfiguration.current.locales[0]
    val number = remember(locale) { NumberFormat.getIntegerInstance(locale) }
    var index by rememberSaveable { mutableIntStateOf(1) }
    val periods = listOf(7, 30, 90)
    val days = periods[index]
    val data = resource(days) { room.graph.api.stats(days) }
    Column {
        Tabs(periods.map { pluralStringResource(R.plurals.stats_days, it, it) }, index) { index = it }
        data.Show { stats ->
            LazyColumn(contentPadding = PaddingValues(bottom = 18.dp)) {
                item {
                    Row(Modifier.fillMaxWidth().padding(15.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        StatTile(
                            formatTime(stats.listenedMs),
                            stringResource(R.string.stats_listened),
                            Modifier.weight(1f)
                        )
                        StatTile(number.format(stats.plays), stringResource(R.string.stats_plays), Modifier.weight(1f))
                        StatTile(
                            number.format(stats.trackCount),
                            stringResource(R.string.stats_tracks),
                            Modifier.weight(1f)
                        )
                    }
                }
                item {
                    Text(
                        stringResource(
                            R.string.audio_traffic,
                            Formatter.formatShortFileSize(room.graph.context, stats.audioBytes)
                        ),
                        Modifier.padding(horizontal = 17.dp, vertical = 6.dp),
                        color = MutedTone
                    )
                }
                if (stats.plays ==
                    0
                ) {
                    item { NoticeBlock(stringResource(R.string.stats_no_activity), icon = Icons.Default.BarChart) }
                } else {
                    item {
                        SectionLabel(stringResource(R.string.stats_daily_activity))
                        BarChart(stats.daily.map { it.plays })
                        Row(
                            Modifier.fillMaxWidth().padding(horizontal = 20.dp),
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                statsDate(stats.daily.first().date),
                                color = MutedTone,
                                style = MaterialTheme.typography.labelSmall
                            )
                            Text(
                                stringResource(R.string.stats_today_utc),
                                color = MutedTone,
                                style = MaterialTheme.typography.labelSmall
                            )
                        }
                    }
                    item { SectionLabel(stringResource(R.string.stats_top_tracks)) }
                    itemsIndexed(stats.topTracks) { i, entry ->
                        Text(
                            pluralStringResource(R.plurals.play_count, entry.plays, entry.plays),
                            Modifier.padding(start = 17.dp, top = 7.dp),
                            color = MutedTone,
                            style = MaterialTheme.typography.labelSmall
                        )
                        TrackRow(entry.track, {
                            room.graph.playback.play(room.controller, stats.topTracks.map { it.track }, i)
                        })
                    }
                    item { SectionLabel(stringResource(R.string.stats_top_artists)) }
                    items(stats.topArtists) { artist ->
                        val open = if (artist.id.isBlank()) {
                            Modifier
                        } else {
                            Modifier.clickable {
                                room.nav.navigate("artist/${android.net.Uri.encode(artist.id)}")
                            }
                        }
                        Row(Modifier.fillMaxWidth().then(open).padding(horizontal = 17.dp, vertical = 11.dp)) {
                            Text(
                                artist.name.ifBlank { stringResource(R.string.unknown_artist) },
                                Modifier.weight(1f),
                                style = MaterialTheme.typography.titleMedium
                            )
                            Text(
                                pluralStringResource(R.plurals.play_count, artist.plays, artist.plays),
                                color = MutedTone
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun StatTile(value: String, caption: String, modifier: Modifier) {
    Column(modifier.clip(RoundedCornerShape(10.dp)).background(PanelTone).padding(10.dp)) {
        Text(value, color = AccentTone, style = MaterialTheme.typography.titleLarge, maxLines = 1)
        Text(caption, color = MutedTone, style = MaterialTheme.typography.labelMedium)
    }
}

@Composable
private fun BarChart(plays: List<Int>) {
    val peak = (plays.maxOrNull() ?: 0).coerceAtLeast(1)
    val description = stringResource(R.string.stats_chart_description, plays.joinToString())
    Canvas(
        Modifier.fillMaxWidth().height(110.dp).padding(horizontal = 17.dp, vertical = 6.dp)
            .semantics { contentDescription = description }
    ) {
        val width = size.width / plays.size.coerceAtLeast(1)
        plays.forEachIndexed { index, count ->
            val height = (count / peak.toFloat() * size.height).coerceAtLeast(2.dp.toPx())
            drawRoundRect(
                if (count > 0) AccentTone else DividerTone,
                Offset(index * width, size.height - height),
                Size((width - 3.dp.toPx()).coerceAtLeast(1.dp.toPx()), height),
                CornerRadius(3.dp.toPx())
            )
        }
    }
}

@Composable
private fun timestamp(ms: Long): String = DateTimeFormatter.ofLocalizedDateTime(FormatStyle.MEDIUM, FormatStyle.SHORT)
    .withLocale(LocalConfiguration.current.locales[0]).withZone(ZoneId.systemDefault()).format(Instant.ofEpochMilli(ms))

@Composable
private fun statsDate(date: String): String {
    val locale = LocalConfiguration.current.locales[0]
    return runCatching {
        DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(locale).format(LocalDate.parse(date))
    }.getOrDefault(date)
}
