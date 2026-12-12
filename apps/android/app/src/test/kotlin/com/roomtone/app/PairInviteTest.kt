package com.roomtone.app

import com.roomtone.app.data.PairInvite
import com.roomtone.app.data.newDeviceProof
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Test

class PairInviteTest {
    @Test
    fun acceptsOnlyHttpsInvitationFragments() {
        val id = newDeviceProof()
        val path = "/android#pair=$id"
        assertEquals(43, id.length)
        assertNotEquals(id, newDeviceProof())
        val invite = requireNotNull(PairInvite.parse("https://music.example:8443$path"))
        assertEquals(id, invite.id)
        assertEquals("https://music.example:8443", invite.origin)
        for (invalid in listOf(
            "http://localhost$path",
            "https://a@b$path",
            "https://a/other$path",
            "https://a/android?pair=$id",
            "https://a$path&token=x"
        )) {
            assertNull(PairInvite.parse(invalid))
        }
    }
}
