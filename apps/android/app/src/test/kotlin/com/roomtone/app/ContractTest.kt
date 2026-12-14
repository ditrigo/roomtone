package com.roomtone.app

import com.roomtone.app.data.Identity
import com.roomtone.app.data.ImportResult
import com.roomtone.app.data.PlaybackState
import com.roomtone.app.data.roomtoneJson
import org.junit.Assert.assertEquals
import org.junit.Test

class ContractTest {
    private inline fun <reified T> example(name: String): T {
        val text = requireNotNull(javaClass.getResource("/$name.json")).readText()
        return roomtoneJson.decodeFromString<T>(text)
    }

    @Test
    fun sharedServerResponses() {
        val identity = example<Identity>("native-session")
        assertEquals("listener", identity.user.name)
        assertEquals("synthetic-test-value", identity.token)
        val queue = example<PlaybackState>("playback")
        assertEquals(7500L, queue.positionMs)
        assertEquals(7L, queue.revision)
        val imported = example<ImportResult>("import")
        assertEquals("ready", imported.status)
        assertEquals(queue.tracks[queue.index].id, imported.trackId)
    }
}
