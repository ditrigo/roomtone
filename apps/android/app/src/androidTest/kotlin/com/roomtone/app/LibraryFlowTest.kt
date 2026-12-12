package com.roomtone.app

import android.Manifest
import android.app.Notification
import android.app.NotificationManager
import androidx.annotation.OptIn
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.offline.Download
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.rule.GrantPermissionRule
import androidx.test.uiautomator.UiDevice
import com.roomtone.app.data.AudioQuality
import com.roomtone.app.data.Listen
import com.roomtone.app.data.ListenEvent
import com.roomtone.app.data.ListenOutbox
import com.roomtone.app.data.PendingListen
import com.roomtone.app.data.Track
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@OptIn(UnstableApi::class)
@RunWith(AndroidJUnit4::class)
class LibraryFlowTest {
    @get:Rule
    val notifications: GrantPermissionRule = GrantPermissionRule.grant(Manifest.permission.POST_NOTIFICATIONS)

    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun downloadsStreamOfflineAndBackgroundMediaControlsWork() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val args = InstrumentationRegistry.getArguments()
        val url = args.getString("roomtoneUrl")
        assumeTrue("Supply roomtoneUrl to run against the Compose fixture", !url.isNullOrBlank())
        val context = instrumentation.targetContext
        val graph = compose.activity.roomtone
        val device = UiDevice.getInstance(instrumentation)

        runBlocking(Dispatchers.Main) { graph.signOut() }
        loginThroughForm(
            requireNotNull(url),
            "roomtone-admin",
            args.getString("roomtonePassword") ?: "Roomtone-e2e-28!"
        )
        awaitText("Listen now")
        val saved = runBlocking { graph.api.playback() }
        if (saved.tracks.isNotEmpty()) {
            compose.waitUntil(15_000) { graph.playback.view.value.track?.id == saved.tracks[saved.index].id }
        }
        compose.onNode(hasText("Search", substring = false) and hasClickAction()).performClick()
        fill("Search your library", "Night Platform")
        awaitDescription("More actions for Night Platform")
        compose.onNodeWithContentDescription("More actions for Night Platform").performClick()
        compose.onNodeWithText("View album", substring = false).performClick()
        awaitText("Save album to device")
        val previousQuality = runBlocking { graph.api.settings().downloadQuality }
        try {
            runBlocking(Dispatchers.Main) { graph.changeSetting("downloadQuality", JsonPrimitive("economy")) }
            compose.onNodeWithText("Save album to device", substring = false).performClick()
            compose.onNode(hasText("Library", substring = false) and hasClickAction()).performClick()
            compose.onNodeWithText("Downloads", substring = false).performClick()
            awaitText("2 saved tracks")
            awaitText("2 of 2 tracks saved")
            val savedAudio = graph.offline.tracks.value.filter { it.status == Download.STATE_COMPLETED }
            assertEquals(listOf(AudioQuality.ECONOMY, AudioQuality.ECONOMY), savedAudio.map { it.quality })
        } finally {
            runBlocking(Dispatchers.Main) {
                graph.changeSetting("downloadQuality", JsonPrimitive(previousQuality.value))
            }
        }

        val started = System.currentTimeMillis()
        try {
            device.executeShellCommand("cmd connectivity airplane-mode enable")
            device.executeShellCommand("svc wifi disable")
            device.executeShellCommand("svc data disable")
            compose.waitUntil(15_000) { !graph.connectivity.online.value }
            awaitText("Offline · saved music is available")
            compose.onNodeWithText("Play all").performClick()
            compose.waitUntil(15_000) {
                val playback = graph.playback.view.value
                playback.playing && playback.track?.title == "Night Platform" && playback.queue.positionMs > 1_000
            }

            device.pressHome()
            device.sleep()
            val before = graph.playback.view.value.queue.positionMs
            eventually("background audio") { graph.playback.view.value.queue.positionMs > before + 1000 }
            val manager = context.getSystemService(NotificationManager::class.java)
            eventually("media notification") {
                manager.activeNotifications.any {
                    it.notification.extras.getCharSequence(Notification.EXTRA_TITLE)?.toString() ==
                        "Night Platform"
                }
            }
            eventually("offline listening event threshold") { graph.playback.view.value.queue.positionMs > 13_000 }
            device.executeShellCommand("cmd media_session dispatch pause")
            eventually("system pause") { !graph.playback.view.value.playing }
            check(graph.playback.view.value.queue.positionMs < graph.playback.view.value.durationMs - 1_000)
            assertNotNull(graph.playback.view.value.track)

            device.wakeUp()
            device.executeShellCommand("wm dismiss-keyguard")
            val component = "${context.packageName}/${MainActivity::class.java.name}"
            device.executeShellCommand("am start -W -f 0x30000000 -n $component")
            awaitDescription("Play")
            compose.activityRule.scenario.recreate()
            awaitDescription("Play")
            compose.onAllNodesWithText("Night Platform", substring = false)[0].assertIsDisplayed()
        } finally {
            device.wakeUp()
            device.executeShellCommand("cmd connectivity airplane-mode disable")
            device.executeShellCommand("svc wifi enable")
            device.executeShellCommand("svc data enable")
        }
        eventually("network recovery") { graph.connectivity.online.value }
        eventually("synced position") {
            runCatching {
                runBlocking {
                    val cloud = graph.api.playback()
                    cloud.tracks.getOrNull(cloud.index)?.title == "Night Platform" && cloud.positionMs > 1_000L
                }
            }.getOrDefault(false)
        }
        eventually("synced offline history") {
            runCatching {
                runBlocking {
                    graph.api.history(0).items.any { it.track.title == "Night Platform" && it.playedAt >= started }
                }
            }.getOrDefault(false)
        }
        assertEquals("Night Platform", graph.playback.view.value.track?.title)
        val savedTrack = requireNotNull(graph.playback.view.value.track)
        verifySharedPlaylist(graph, savedTrack)
        verifyAccountIsolationAndReplay(graph, device, url, savedTrack)
    }

    private fun verifySharedPlaylist(graph: RoomtoneGraph, shared: Track) {
        val account = requireNotNull(graph.vault.account.value)
        val extra = runBlocking { graph.api.search("Open Water", 0).tracks.first { it.title == "Open Water" } }
        val playlistName = "Offline fixture ${UUID.randomUUID().toString().take(6)}"
        val playlist = runBlocking {
            graph.api.createPlaylist(playlistName).also {
                graph.api.appendToPlaylist(it.id, listOf(shared.id, shared.id, extra.id))
            }
        }
        try {
            returnToLibrary()
            awaitText("Playlists")
            compose.onNodeWithText("Playlists", substring = false).performClick()
            compose.onNode(hasScrollAction()).performScrollToNode(hasText(playlistName, substring = false))
            compose.onNodeWithText(playlistName, substring = false).performClick()
            awaitText("Save playlist to device")
            compose.onNodeWithText("Save playlist to device", substring = false).performClick()
            awaitText("2 of 2 tracks saved")
            eventually("playlist-only track downloaded") { graph.offline.isSaved(account, extra) }
            assertEquals(1, graph.offline.tracks.value.count { it.scope == account.scope && it.track.id == shared.id })

            compose.runOnIdle { graph.offline.remove(account, extra) }
            eventually("playlist partial removal") {
                graph.offline.tracks.value.none { it.scope == account.scope && it.track.id == extra.id }
            }
            awaitText("1 of 2 tracks saved")
            compose.onNodeWithText("Save the remaining tracks", substring = false).performClick()
            awaitText("2 of 2 tracks saved")
            compose.onNodeWithText("Remove from device", substring = false).performClick()
            eventually("playlist-only track removed, album retained") {
                graph.offline.tracks.value.count {
                    it.scope == account.scope && it.status == Download.STATE_COMPLETED
                } ==
                    2 &&
                    graph.offline.isSaved(account, shared) &&
                    !graph.offline.isSaved(account, extra)
            }
        } finally {
            runBlocking { graph.api.deletePlaylist(playlist.id) }
        }
    }

    private fun returnToLibrary() {
        val back = compose.onAllNodesWithContentDescription("Back", substring = false)
        if (back.fetchSemanticsNodes().isNotEmpty()) back[0].performClick()
        if (compose.onAllNodesWithText("Playlists", substring = false).fetchSemanticsNodes().isEmpty()) {
            compose.onNode(hasText("Library", substring = false) and hasClickAction()).performClick()
        }
    }

    private fun verifyAccountIsolationAndReplay(graph: RoomtoneGraph, device: UiDevice, url: String, track: Track) {
        val original = requireNotNull(graph.vault.account.value)
        val listener = "android-listen-${UUID.randomUUID().toString().take(10)}"
        val password = "Roomtone-${UUID.randomUUID()}!"
        runBlocking { graph.api.addUser(listener, "listener", password, createAccount = true) }
        // Keep the first account's cache to exercise the boundary between two accounts.
        compose.runOnIdle { graph.vault.clear(original.token) }
        loginThroughForm(url, listener, password)
        awaitText("Listen now")
        val account = requireNotNull(graph.vault.account.value)
        compose.onNode(hasText("Library", substring = false) and hasClickAction()).performClick()
        compose.onNodeWithText("Downloads", substring = false).performClick()
        awaitText("No music saved on this device")
        assertTrue(graph.offline.isSaved(original, track))
        assertTrue(!graph.offline.isSaved(account, track))
        runBlocking { graph.changeSetting("scrobble", JsonPrimitive(false)) }

        val events = List(133) {
            PendingListen(UUID.randomUUID().toString(), ListenEvent(track.id, 13_500, System.currentTimeMillis() - it))
        }
        ListenOutbox(graph.context).use { outbox ->
            try {
                device.executeShellCommand("cmd connectivity airplane-mode enable")
                device.executeShellCommand("svc wifi disable")
                device.executeShellCommand("svc data disable")
                eventually("offline outbox fixture") { !graph.connectivity.online.value }
                outbox.rememberAll(account.scope, events)
                assertEquals(133, outbox.pending(account.scope).size)
            } finally {
                device.executeShellCommand("cmd connectivity airplane-mode disable")
                device.executeShellCommand("svc wifi enable")
                device.executeShellCommand("svc data enable")
            }
            eventually("all 133 events acknowledged by server") { outbox.pending(account.scope).isEmpty() }
            val expected = events.map(PendingListen::id).toSet()
            assertHistory(graph, expected)
            outbox.remember(account.scope, events.first())
            eventually("server replay acknowledged") { outbox.pending(account.scope).isEmpty() }
            assertHistory(graph, expected)
        }
    }

    private fun assertHistory(graph: RoomtoneGraph, expected: Set<String>) {
        val history = runBlocking {
            val records = mutableListOf<Listen>()
            do {
                val page = graph.api.history(records.size)
                records.addAll(page.items)
            } while (page.hasMore)
            records
        }
        assertEquals(expected.size, history.size)
        assertEquals(expected, history.map(Listen::playId).toSet())
        assertEquals(setOf(13_500L), history.map(Listen::listenedMs).toSet())
    }

    private fun loginThroughForm(url: String, user: String, password: String) {
        compose.onNodeWithTag("server-address").performTextReplacement(url)
        compose.onNodeWithTag("check-connection").performScrollTo().performClick()
        awaitText("Connected to Roomtone")
        compose.onNodeWithTag("username").performScrollTo().performTextReplacement(user)
        compose.onNodeWithTag("password").performScrollTo().performTextReplacement(password)
        compose.onNodeWithTag("sign-in").performScrollTo().performClick()
    }

    private fun fill(label: String, value: String) {
        compose.onNodeWithText(label, substring = false).performTextInput(value)
    }

    private fun awaitText(text: String) {
        compose.waitUntil(15_000) {
            compose.onAllNodesWithText(text, substring = false).fetchSemanticsNodes().isNotEmpty()
        }
    }

    private fun awaitDescription(text: String) {
        compose.waitUntil(15_000) {
            compose.onAllNodesWithContentDescription(text, substring = false).fetchSemanticsNodes().isNotEmpty()
        }
    }

    private fun eventually(step: String, condition: () -> Boolean) {
        val until = System.nanoTime() + 15_000_000_000L
        while (System.nanoTime() < until) {
            if (condition()) return
            Thread.sleep(150)
        }
        check(condition()) { "Timed out waiting for $step." }
    }
}
