package com.roomtone.app

import android.app.Application
import android.content.Context
import android.os.Build
import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import coil3.ImageLoader
import coil3.PlatformContext
import coil3.SingletonImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import com.roomtone.app.data.Account
import com.roomtone.app.data.Connectivity
import com.roomtone.app.data.MusicUploads
import com.roomtone.app.data.RoomtoneApi
import com.roomtone.app.data.SessionVault
import com.roomtone.app.data.Settings
import com.roomtone.app.data.normalizedOrigin
import com.roomtone.app.playback.EqualizerSettings
import com.roomtone.app.playback.OfflineLibrary
import com.roomtone.app.playback.PlaybackCoordinator
import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonPrimitive

data class SignInHint(val origin: String, val username: String, val reason: String)

@OptIn(UnstableApi::class)
class RoomtoneApplication :
    Application(),
    SingletonImageLoader.Factory {
    val graph by lazy { RoomtoneGraph(this) }

    override fun newImageLoader(context: PlatformContext): ImageLoader = ImageLoader.Builder(context)
        .components { add(OkHttpNetworkFetcherFactory(callFactory = { graph.api.mediaClient })) }
        .diskCache(null)
        .build()
}

@OptIn(UnstableApi::class)
class RoomtoneGraph(val context: Context) {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    val vault = SessionVault(context)
    val connectivity = Connectivity(context)
    val api = RoomtoneApi(vault) { connectivity.online.value }
    internal val uploads by lazy { MusicUploads(scope, vault, context.contentResolver, api) }
    internal val equalizer = EqualizerSettings(context)
    val offline by lazy { OfflineLibrary(this) }
    val playback by lazy { PlaybackCoordinator(this) }
    private val playbackSettings = MutableStateFlow(Settings())
    val settings = playbackSettings.asStateFlow()
    private val recovery = MutableStateFlow<SignInHint?>(null)
    val signInHint = recovery.asStateFlow()

    init {
        scope.launch {
            api.invalidSessions.collect { invalid ->
                val account = vault.account.value?.takeIf { it.token == invalid.token } ?: return@collect
                val reason = if (invalid.reason == "unauthorized" &&
                    account.session.expiresAt <= System.currentTimeMillis()
                ) {
                    "session_expired"
                } else {
                    invalid.reason
                }
                recovery.value = SignInHint(account.origin, account.user.name, reason)
                clearSession(account, erase = reason !in setOf("session_expired", "engine_credentials"))
            }
        }
    }

    suspend fun signIn(address: String, user: String, password: String) {
        val origin = normalizedOrigin(address)
        val device = "Android · ${Build.MODEL}".take(64)
        saveSession(api.login(origin, user, password, device))
    }

    internal suspend fun saveSession(account: Account) {
        withContext(Dispatchers.IO) { vault.save(account) }
        recovery.value = null
    }

    suspend fun checkConnection(address: String) {
        api.checkConnection(normalizedOrigin(address))
    }

    suspend fun refreshIdentity() {
        val account = vault.account.value ?: return
        val current = api.current()
        if (current.user != account.user && vault.account.value?.token == account.token) {
            withContext(Dispatchers.IO) { vault.updateUser(account.token, current.user) }
        }
        refreshSettings()
    }

    suspend fun refreshSettings() {
        val account = vault.account.value ?: return
        val settings = api.settings()
        if (vault.account.value?.token == account.token) playbackSettings.value = settings
    }

    suspend fun changeSetting(name: String, value: JsonPrimitive) {
        val account = vault.account.value ?: return
        val settings = api.updateSettings(name, value)
        if (vault.account.value?.token == account.token) playbackSettings.value = settings
    }

    suspend fun signOut() {
        val account = vault.account.value ?: return
        try {
            if (connectivity.online.value) api.logout()
        } catch (_: IOException) {
            // The server might be unreachable when the owner signs out on this device.
        } finally {
            recovery.value = null
            clearSession(account, erase = true)
        }
    }

    private fun clearSession(account: Account, erase: Boolean) {
        if (vault.account.value?.token != account.token) return
        if (erase) {
            playback.removeLocal(account)
            offline.removeAccount(account)
        }
        playbackSettings.value = Settings()
        vault.clear(account.token)
    }
}

val Context.roomtone: RoomtoneGraph
    get() = (applicationContext as RoomtoneApplication).graph
