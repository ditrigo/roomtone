package com.roomtone.app.data

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.security.KeyStore
import java.security.MessageDigest
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.Serializable

@Serializable
data class Account(val origin: String, val user: User, val session: Session, val token: String) {
    @kotlinx.serialization.Transient
    val scope: String = scopeOf(origin, user.name)
}

fun scopeOf(origin: String, username: String): String =
    MessageDigest.getInstance("SHA-256").digest("$origin\u0000$username".toByteArray())
        .take(16).joinToString("") { "%02x".format(it) }

class SessionVault(context: Context) {
    private val preferences = context.getSharedPreferences("roomtone_credentials", Context.MODE_PRIVATE)
    private val keyAlias = "roomtone-session-v1"
    private val current = MutableStateFlow(restore())

    val account = current.asStateFlow()

    @Synchronized
    fun save(account: Account) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, key())
        val encrypted = cipher.doFinal(roomtoneJson.encodeToString(account).toByteArray())
        val payload = cipher.iv + encrypted
        check(preferences.edit().putString("account", Base64.getEncoder().encodeToString(payload)).commit()) {
            "Could not store the Roomtone session."
        }
        current.value = account
    }

    @Synchronized
    fun updateUser(token: String, user: User) {
        val account = current.value?.takeIf { it.token == token } ?: return
        if (account.user != user) save(account.copy(user = user))
    }

    @Synchronized
    fun clear(token: String) {
        if (current.value?.token != token) return
        check(preferences.edit().remove("account").commit()) { "Could not clear the Roomtone session." }
        current.value = null
    }

    private fun restore(): Account? {
        val stored = preferences.getString("account", null) ?: return null
        return runCatching {
            val payload = Base64.getDecoder().decode(stored)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, payload.copyOfRange(0, 12)))
            roomtoneJson.decodeFromString<Account>(
                cipher.doFinal(payload.copyOfRange(12, payload.size)).decodeToString()
            )
        }.getOrElse {
            preferences.edit().remove("account").apply()
            null
        }
    }

    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(keyAlias, null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(
                KeyGenParameterSpec.Builder(
                    keyAlias,
                    KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
                ).setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .setKeySize(256).build()
            )
            generateKey()
        }
    }
}
