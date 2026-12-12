package com.roomtone.app

import android.Manifest
import androidx.annotation.OptIn
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.media3.common.util.UnstableApi
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.rule.GrantPermissionRule
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/** Run the two halves in separate processes across an actual APK replacement. */
@OptIn(UnstableApi::class)
@RunWith(AndroidJUnit4::class)
class UpgradeFlowTest {
    @get:Rule
    val notifications: GrantPermissionRule = GrantPermissionRule.grant(Manifest.permission.POST_NOTIFICATIONS)

    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun savedAudioSurvivesUpgrade() {
        val args = InstrumentationRegistry.getArguments()
        val phase = args.getString("roomtoneUpgrade")
        assumeTrue(phase == "seed" || phase == "verify")
        val graph = compose.activity.roomtone
        val title = "Night Platform"
        if (phase == "seed") {
            compose.waitUntil(20_000) { graph.connectivity.online.value }
            runBlocking(Dispatchers.Main) {
                graph.signIn(
                    requireNotNull(args.getString("roomtoneUrl")),
                    "roomtone-admin",
                    args.getString("roomtonePassword") ?: "Roomtone-e2e-28!"
                )
            }
            val track = runBlocking { graph.api.search(title, 0).tracks.first { it.title == title } }
            val account = requireNotNull(graph.vault.account.value)
            compose.runOnIdle { graph.offline.save(account, track) }
            compose.waitUntil(45_000) { graph.offline.isSaved(account, track) }
            return
        }

        compose.waitUntil(20_000) {
            !graph.connectivity.online.value &&
                graph.vault.account.value != null &&
                compose.onAllNodesWithText("Library", substring = false).fetchSemanticsNodes().isNotEmpty()
        }
        compose.onNode(hasText("Library", substring = false) and hasClickAction()).performClick()
        compose.onNodeWithText("Downloads", substring = false).performClick()
        compose.waitUntil(15_000) {
            compose.onAllNodesWithText("Play all").fetchSemanticsNodes().isNotEmpty()
        }
        compose.onNodeWithText("Play all").performClick()
        compose.waitUntil(20_000) {
            val playback = graph.playback.view.value
            !graph.connectivity.online.value &&
                playback.playing &&
                playback.track?.title == title &&
                playback.queue.positionMs > 1_000
        }
    }
}
