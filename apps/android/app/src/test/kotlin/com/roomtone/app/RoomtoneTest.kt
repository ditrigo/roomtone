package com.roomtone.app

import com.roomtone.app.data.PlaybackState
import com.roomtone.app.data.normalizedOrigin
import com.roomtone.app.data.roomtoneJson
import com.roomtone.app.data.scopeOf
import com.roomtone.app.playback.listeningThreshold
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Test

class RoomtoneTest {
    @Test
    fun productionOriginsRequireTlsAndDisallowCredentialsOrPaths() {
        assertEquals("https://music.example.org:8443", normalizedOrigin(" https://music.example.org:8443/ ", false))
        assertEquals("http://127.0.0.1:18082", normalizedOrigin("http://127.0.0.1:18082", true))
        listOf(
            "http://localhost",
            "http://192.168.1.2",
            "https://alice:secret@music.example.org",
            "https://music.example.org/music",
            "https://music.example.org/?x=1"
        ).forEach { input -> assertFalse(input, runCatching { normalizedOrigin(input, false) }.isSuccess) }
        assertFalse(runCatching { normalizedOrigin("http://music.example.org", true) }.isSuccess)
    }

    @Test
    fun userAndServerDetermineWhichOfflineFilesAreAvailable() {
        assertEquals(32, scopeOf("https://music.test", "alice").length)
        assertNotEquals(scopeOf("https://music.test", "alice"), scopeOf("https://music.test", "bob"))
        assertNotEquals(scopeOf("https://music.test", "alice"), scopeOf("https://other.test", "alice"))
    }

    @Test
    fun cloudRequestUsesTheWritableFieldsAndListenThresholdMatchesContract() {
        val text = roomtoneJson.encodeToString(PlaybackState(device = "Web browser", updatedAt = 41).write())
        assertFalse(text.contains("device"))
        assertFalse(text.contains("updatedAt"))
        assertEquals(12_000, listeningThreshold(24_000))
        assertEquals(30_000, listeningThreshold(120_000))
        assertEquals(30_000, listeningThreshold(0))
    }
}
