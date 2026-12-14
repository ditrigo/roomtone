package com.roomtone.app

import androidx.annotation.OptIn
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.performScrollToNode
import androidx.media3.common.util.UnstableApi
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.uiautomator.UiDevice
import com.roomtone.app.data.ApiFailure
import java.util.UUID
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@OptIn(UnstableApi::class)
@RunWith(AndroidJUnit4::class)
class PlaybackQueueFlowTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun playsPastOldQueueBoundaryAndClearsLastPlaylistTrack() {
        val args = InstrumentationRegistry.getArguments()
        val address = args.getString("roomtoneUrl")
        assumeTrue("Supply roomtoneUrl to run against the Compose fixture", !address.isNullOrBlank())
        val password = args.getString("roomtonePassword") ?: "Roomtone-e2e-28!"
        val graph = compose.activity.roomtone
        val device = UiDevice.getInstance(InstrumentationRegistry.getInstrumentation())
        provision(requireNotNull(address), password)
        compose.waitUntil(20_000) { graph.connectivity.online.value }
        val current = graph.vault.account.value
        if (current?.user?.name != USERNAME || current.origin != address) {
            runBlocking(Dispatchers.Main) {
                graph.signOut()
                graph.signIn(address, USERNAME, password)
            }
        }
        awaitText("Listen now", timeoutMillis = 30_000)
        val api = graph.api
        val album = runBlocking { api.album(api.search("Glass Transit", 0).albums.first().id) }
        val first = album.tracks[0]
        val second = album.tracks[1]
        val ids = List(10_000) { index -> if (index == 1199 || index == 1201) second.id else first.id }
        val longPlaylist = runBlocking { api.createPlaylist("Queue test ${UUID.randomUUID().toString().take(6)}") }
        val oneTrack = runBlocking { api.createPlaylist("Clear test ${UUID.randomUUID().toString().take(6)}") }
        try {
            runBlocking {
                api.appendToPlaylist(longPlaylist.id, ids)
                api.appendToPlaylist(oneTrack.id, listOf(first.id))
            }
            val previousRevision = runBlocking { api.playlist(oneTrack.id).revision }
            openPlaylist(longPlaylist.name)
            compose.onNode(hasScrollToIndexAction()).performScrollToIndex(1202)
            compose.onAllNodes(
                hasText(second.title, substring = false) and hasAnyAncestor(hasScrollToIndexAction()) and
                    hasClickAction()
            )[0].performClick()
            compose.waitUntil(20_000) {
                val state = graph.playback.view.value
                state.queue.index == 1199 &&
                    state.queue.tracks.size == ids.size &&
                    state.playing &&
                    state.queue.positionMs > 300
            }
            device.executeShellCommand("cmd media_session dispatch next")
            compose.waitUntil(20_000) {
                val state = graph.playback.view.value
                state.queue.index == 1200 && state.track?.id == first.id && state.queue.positionMs > 500
            }
            device.executeShellCommand("cmd media_session dispatch pause")
            awaitSavedProgress(graph, ids)

            device.pressBack()
            selectPlaylist(oneTrack.name)
            val menu = "More actions for ${first.title}"
            compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasContentDescription(menu))
            compose.onNodeWithContentDescription(menu).performClick()
            compose.onNodeWithText("Remove from playlist").performClick()
            awaitText("This playlist is empty")
            assertEquals(emptyList<String>(), runBlocking { api.playlist(oneTrack.id).tracks.map { it.id } })
            assertEquals(
                409,
                runBlocking {
                    try {
                        api.orderPlaylist(oneTrack.id, listOf(first.id), previousRevision)
                        200
                    } catch (error: ApiFailure) {
                        error.status
                    }
                }
            )
        } finally {
            runBlocking {
                api.deletePlaylist(longPlaylist.id)
                api.deletePlaylist(oneTrack.id)
            }
        }
    }

    private fun openPlaylist(name: String) {
        compose.onNode(hasText("Library", substring = false) and hasClickAction()).performClick()
        compose.onNodeWithText("Playlists", substring = false).performClick()
        selectPlaylist(name)
    }

    private fun selectPlaylist(name: String) {
        compose.waitUntil(15_000) {
            compose.onAllNodes(hasTestTag("playlists-grid")).fetchSemanticsNodes().isNotEmpty()
        }
        compose.onNodeWithTag("playlists-grid").performScrollToNode(hasText(name, substring = false))
        compose.onNodeWithText(name, substring = false).performClick()
        awaitText("Play playlist")
    }

    private fun awaitText(text: String, timeoutMillis: Long = 15_000) {
        compose.waitUntil(timeoutMillis) {
            compose.onAllNodesWithText(text, substring = false).fetchSemanticsNodes().isNotEmpty()
        }
    }

    private fun awaitSavedProgress(graph: RoomtoneGraph, ids: List<String>) {
        val deadline = System.nanoTime() + 15_000_000_000L
        while (System.nanoTime() < deadline) {
            val remote = runBlocking { graph.api.playback() }
            if (remote.index == 1200 && remote.positionMs > 500) {
                assertEquals(ids, remote.tracks.map { it.id })
                return
            }
            Thread.sleep(150)
        }
        error("The queue and play position did not reach the server")
    }

    private fun provision(address: String, password: String) {
        val client = OkHttpClient()
        val mediaType = "application/json".toMediaType()
        val adminLogin = JSONObject()
            .put("username", "roomtone-admin").put("password", password).put("device", "Android regression fixture")
        val login = Request.Builder().url("$address/api/v1/session/native").header("X-Roomtone-Client", "android")
            .post(adminLogin.toString().toRequestBody(mediaType)).build()
        val token = client.newCall(login).execute().use {
            assertEquals(201, it.code)
            JSONObject(it.body.string()).getString("token")
        }
        val account = JSONObject()
            .put("name", USERNAME).put("password", password).put("role", "listener").put("createAccount", true)
        val setup = Request.Builder().url("$address/api/v1/admin/users").header("X-Roomtone-Client", "android")
            .header("Authorization", "Bearer $token").post(account.toString().toRequestBody(mediaType)).build()
        try {
            client.newCall(setup).execute().use {
                check(it.code == 201 || it.code == 409) { "Could not provision fixture account: ${it.code}" }
            }
        } finally {
            val logout = setup.newBuilder().url("$address/api/v1/session").delete().build()
            client.newCall(logout).execute().close()
        }
    }

    companion object {
        private const val USERNAME = "roomtone-android-playback"
    }
}
