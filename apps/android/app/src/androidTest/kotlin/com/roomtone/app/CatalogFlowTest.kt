package com.roomtone.app

import androidx.annotation.OptIn
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import androidx.media3.common.util.UnstableApi
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@OptIn(UnstableApi::class)
@RunWith(AndroidJUnit4::class)
class CatalogFlowTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun replacingTheSessionForTheSameAccountOpensHome() {
        val args = InstrumentationRegistry.getArguments()
        val url = args.getString("roomtoneUrl")
        assumeTrue("Supply roomtoneUrl to run against the Compose fixture", !url.isNullOrBlank())
        val address = requireNotNull(url)
        val password = args.getString("roomtonePassword") ?: "Roomtone-e2e-28!"
        signIn(address, "roomtone-admin", password)
        val graph = compose.activity.roomtone
        val previousSession = requireNotNull(graph.vault.account.value).session.id
        openLibrary()
        runBlocking(Dispatchers.Main) { graph.signIn(address, "roomtone-admin", password) }
        try {
            awaitText("Listen now", timeoutMillis = 30_000)
        } finally {
            runBlocking { graph.api.revoke(previousSession) }
        }
    }

    @Test
    fun personalMixesStartFromHomeAndPlaylistPickerAddsMultipleTracks() {
        val args = InstrumentationRegistry.getArguments()
        val url = args.getString("roomtoneUrl")
        assumeTrue("Supply roomtoneUrl to run against the Compose fixture", !url.isNullOrBlank())
        signIn(requireNotNull(url), "roomtone-admin", args.getString("roomtonePassword") ?: "Roomtone-e2e-28!")
        val graph = compose.activity.roomtone
        val expected = runBlocking { graph.api.mix("daily") }.map { it.id }
        compose.onNodeWithText("Daily mix").performClick()
        compose.waitUntil(15000) {
            graph.playback.view.value.playing &&
                graph.playback.view.value.queue.tracks.map { it.id } == expected
        }
        compose.onNodeWithText("My radio").performClick()
        compose.waitUntil(15000) {
            graph.playback.view.value.playing &&
                graph.playback.view.value.queue.tracks.map { it.id } != expected
        }
        val list = runBlocking { graph.api.createPlaylist("Selection " + System.currentTimeMillis()) }
        try {
            openLibrary()
            compose.onNodeWithText("Playlists", substring = false).performClick()
            val playlist = hasText(list.name) and hasClickAction()
            val playlists = hasTestTag("playlists-grid")
            awaitNode(playlists)
            compose.onNode(playlists).performScrollToNode(playlist)
            compose.onNode(playlist).performClick()
            val tracks = hasTestTag("playlist-tracks-list")
            val addTracks = hasText("Add tracks") and hasClickAction()
            awaitNode(tracks)
            compose.onNode(tracks).performScrollToNode(addTracks)
            compose.onNode(addTracks).performClick()
            awaitText("Title, artist or album")
            compose.onNodeWithText("Title, artist or album").performTextReplacement("Mara Vale")
            val selectAll = hasText("Select all matches", substring = true) and isEnabled()
            awaitNode(selectAll)
            compose.onNode(selectAll).performClick()
            val addSelection = hasText("Add selected", substring = true) and isEnabled()
            awaitNode(addSelection)
            compose.onNode(addSelection).performClick()
            compose.waitUntil(15000) { runBlocking { graph.api.playlist(list.id).trackCount } > 1 }
        } finally {
            runBlocking { graph.api.deletePlaylist(list.id) }
        }
    }

    @Test
    fun playLibraryLeavesNavigationAccessibleAndArtistStartsOwnQueue() {
        val args = InstrumentationRegistry.getArguments()
        val url = args.getString("roomtoneUrl")
        assumeTrue("Supply roomtoneUrl to run against the Compose fixture", !url.isNullOrBlank())
        signIn(requireNotNull(url), "roomtone-admin", args.getString("roomtonePassword") ?: "Roomtone-e2e-28!")
        val graph = compose.activity.roomtone
        val expected = runBlocking { graph.api.playSelection(null) }
        compose.onNodeWithText("Play all", substring = false).performClick()
        compose.waitUntil(20_000) {
            graph.playback.view.value.playing &&
                graph.playback.view.value.queue.tracks.size == expected.size
        }
        val mini = compose.onNodeWithContentDescription("Open queue").fetchSemanticsNode().boundsInRoot
        val library = compose.onNode(hasText("Library", substring = false) and hasClickAction())
        val nav = library.fetchSemanticsNode().boundsInRoot
        org.junit.Assert.assertTrue("Mini-player should sit above the navigation row", mini.bottom <= nav.top)
        library.performClick()
        compose.onNodeWithText("Artists", substring = false).performClick()
        awaitText("Mara Vale")
        compose.onNodeWithText("Mara Vale", substring = false).performClick()
        val artistTracks = runBlocking { graph.api.playSelection(expected.first { it.artist == "Mara Vale" }.artistId) }
        val song = artistTracks.last()
        awaitText("Albums")
        compose.onNodeWithText("Albums", substring = false).performScrollTo().performClick()
        compose.onNodeWithText("All tracks", substring = false).performClick()
        compose.onNodeWithText("Play all", substring = false).performClick()
        compose.waitUntil(20_000) {
            graph.playback.view.value.queue.tracks.map { it.id } == artistTracks.map { it.id }
        }
        compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText(song.title))
        compose.onNode(hasText(song.title) and hasClickAction()).performClick()
        compose.waitUntil(10_000) {
            graph.playback.view.value.track?.id == song.id &&
                graph.playback.view.value.queue.tracks.map { it.id } == artistTracks.map { it.id }
        }
    }

    @Test
    fun librarySearchFacetsAndMetadataEditorOpenAsOwner() {
        val args = InstrumentationRegistry.getArguments()
        val url = args.getString("roomtoneUrl")
        assumeTrue("Supply roomtoneUrl to run against the Compose fixture", !url.isNullOrBlank())

        signIn(requireNotNull(url), "roomtone-admin", args.getString("roomtonePassword") ?: "Roomtone-e2e-28!")
        openLibrary()
        compose.onNodeWithText("All tracks", substring = false).performClick()
        awaitText("All genres")
        compose.onNodeWithText("All genres", substring = false).performClick()
        awaitText("Ambient")
        compose.onNodeWithText("Ambient", substring = false).performClick()
        compose.waitUntil(15_000) {
            compose.onAllNodesWithContentDescription(
                "More actions for Night Platform"
            ).fetchSemanticsNodes().isNotEmpty()
        }
        compose.onNodeWithContentDescription("More actions for Night Platform").performClick()
        compose.onNodeWithText("Edit metadata and cover", substring = false).performClick()
        compose.onNodeWithText("Save tags", substring = false).assertIsDisplayed()
        compose.onNodeWithText("Cancel", substring = false).performClick()

        compose.onNodeWithText("Find duplicates", substring = false).performClick()
        awaitText("Possible duplicates")
        openLibrary()
        compose.onNodeWithText("Recently uploaded", substring = false).performClick()
        awaitText("Recently uploaded")
    }

    @Test
    fun largeLibraryCanBrowseArtistsAndTracksAndFindSavedTrack() {
        val args = InstrumentationRegistry.getArguments()
        val url = args.getString("roomtoneScaleUrl")
        assumeTrue("Supply roomtoneScaleUrl for the 2,600-track catalog fixture", !url.isNullOrBlank())
        val username = args.getString("roomtoneScaleUsername") ?: "roomtone-admin"
        val password = args.getString("roomtoneScalePassword") ?: "Roomtone-e2e-28!"
        signIn(requireNotNull(url), username, password)

        openLibrary()
        compose.onNodeWithText("Artists", substring = false).performClick()
        awaitText("Performer 0000")
        repeat(5) { page ->
            compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("Load more", substring = false))
            compose.onNodeWithText("Load more", substring = false).performClick()
            awaitText("Performer ${((page + 1) * 36).toString().padStart(4, '0')}")
        }
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(180)
        awaitText("Performer 0180")

        compose.onNodeWithText("All tracks", substring = false).performClick()
        awaitText("All genres")
        compose.onNodeWithText("All genres", substring = false).performClick()
        awaitText("Jazz")
        compose.onNodeWithText("Jazz", substring = false).performClick()
        compose.onNodeWithText("All years", substring = false).performClick()
        awaitText("2020")
        compose.onNodeWithText("2020", substring = false).performClick()
        awaitText("Scale track 0025")
        val trackList = compose.onNodeWithTag("track-catalog-list")
        repeat(2) { page ->
            trackList.performScrollToNode(hasText("Load more", substring = false))
            compose.onNodeWithText("Load more", substring = false).performClick()
            awaitText("Scale track ${((page + 1) * 36 * 30 + 25).toString().padStart(4, '0')}")
        }
        trackList.performScrollToIndex(85)
        awaitText("Scale track 2575")

        compose.onNode(hasText("Search", substring = false) and hasClickAction()).performClick()
        compose.onNodeWithText("Search your library", substring = false).performTextInput("Scale track 2599")
        // The text field already contains the title before the debounced results arrive.
        val addFavorite = "Add Scale track 2599 to favorites"
        val removeFavorite = "Remove Scale track 2599 from favorites"
        awaitNode(hasContentDescription(addFavorite) or hasContentDescription(removeFavorite))
        if (compose.onAllNodesWithContentDescription(addFavorite).fetchSemanticsNodes().isNotEmpty()) {
            compose.onNodeWithContentDescription(addFavorite).performClick()
        }
        awaitNode(hasContentDescription(removeFavorite))
        compose.onNode(hasText("Favorites", substring = false) and hasClickAction()).performClick()
        awaitText("Scale track 2599")
    }

    private fun signIn(url: String, username: String, password: String) {
        val graph = compose.activity.roomtone
        compose.waitUntil(20_000) { graph.connectivity.online.value }
        runBlocking(Dispatchers.Main) {
            graph.signOut()
            graph.signIn(url, username, password)
        }
        awaitText("Listen now", timeoutMillis = 30_000)
    }

    private fun openLibrary() {
        compose.onNode(hasText("Library", substring = false) and hasClickAction()).performClick()
        awaitText("All tracks")
    }

    private fun awaitText(text: String, timeoutMillis: Long = 15_000) {
        compose.waitUntil(timeoutMillis) {
            compose.onAllNodesWithText(text, substring = false).fetchSemanticsNodes().isNotEmpty()
        }
    }

    private fun awaitNode(matcher: SemanticsMatcher) {
        compose.waitUntil(20_000) { compose.onAllNodes(matcher).fetchSemanticsNodes().size == 1 }
    }
}
