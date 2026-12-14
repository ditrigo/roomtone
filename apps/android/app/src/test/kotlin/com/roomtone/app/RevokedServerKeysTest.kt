package com.roomtone.app

import com.roomtone.app.data.checkRevokedServerKeys
import java.security.KeyFactory
import java.security.KeyPairGenerator
import java.security.spec.X509EncodedKeySpec
import java.util.Base64
import javax.net.ssl.SSLPeerUnverifiedException
import org.junit.Assert.assertThrows
import org.junit.Test

class RevokedServerKeysTest {
    @Test
    fun rejectsRevokedIntermediateKey() {
        // SubjectPublicKeyInfo of the publicly listed EM OV TLS CA - G3C certificate.
        val encoded = Base64.getDecoder().decode(
            "MHYwEAYHKoZIzj0CAQYFK4EEACIDYgAEE4JRzVKskpjByKrZdzId65fnCb0LTKCsp" +
                "V3IrVHc/J0ViaFZfjpRIOHv1jHGPhg1ysrimGmmLhYx6KKBgatWYW3EXZGKvAnzqw5jz3kqpNztc4e+N7ulaVSfHAKycO1n"
        )
        val revokedKey = KeyFactory.getInstance("EC").generatePublic(X509EncodedKeySpec(encoded))
        assertThrows(SSLPeerUnverifiedException::class.java) {
            checkRevokedServerKeys(listOf(makeKey(), revokedKey))
        }
    }

    @Test
    fun acceptsOrdinaryServerKeys() {
        checkRevokedServerKeys(listOf(makeKey()))
    }

    private fun makeKey() = KeyPairGenerator.getInstance("EC").apply { initialize(256) }.generateKeyPair().public
}
