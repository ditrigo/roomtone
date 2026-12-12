package com.roomtone.app.data

import java.security.SecureRandom
import java.util.Base64
import kotlinx.serialization.Serializable

internal class PairInvite private constructor(val origin: String, val id: String) {
    companion object {
        private val link = Regex("""(https://[^/?#@\s\\]+)/android#pair=([A-Za-z0-9_-]{43})""")

        fun parse(text: String): PairInvite? {
            val match = link.matchEntire(text) ?: return null
            val origin = normalizedOrigin(match.groupValues[1], allowDebug = false)
            return PairInvite(origin, match.groupValues[2])
        }
    }
}

internal fun newDeviceProof(): String {
    val bytes = ByteArray(32).also(SecureRandom()::nextBytes)
    return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)
}

@Serializable
internal data class PairChallenge(val code: String, val username: String, val expiresAt: Long)
