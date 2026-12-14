package com.roomtone.app.data

import android.content.ContentResolver
import android.net.Uri
import com.roomtone.app.BuildConfig
import com.roomtone.app.R
import java.io.FileNotFoundException
import java.io.IOException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLException
import javax.net.ssl.SSLPeerUnverifiedException
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okio.buffer
import okio.source

class ApiFailure(val status: Int, val problem: Problem) : IOException(problem.message)

enum class ConnectionIssue(val messageId: Int) {
    INVALID_ADDRESS(R.string.server_invalid_address),
    HTTPS_REQUIRED(R.string.server_https_required),
    ORIGIN_REQUIRED(R.string.server_origin_required),
    OFFLINE(R.string.network_offline),
    WRONG_SERVER(R.string.server_wrong),
    SETUP_REQUIRED(R.string.server_setup_required),
    CERTIFICATE(R.string.server_certificate),
    TLS(R.string.server_tls),
    DNS(R.string.server_dns),
    TIMEOUT(R.string.server_timeout),
    UNREACHABLE(R.string.server_unreachable)
}

class ConnectionFailure(val issue: ConnectionIssue, cause: Throwable? = null) : IOException(issue.name, cause)

data class InvalidSession(val token: String, val reason: String)

@Serializable
private data class ServerIdentity(val service: String, val setup: String)

fun normalizedOrigin(text: String, allowDebug: Boolean = BuildConfig.DEBUG): String {
    val parsed = text.trim().toHttpUrlOrNull() ?: throw ConnectionFailure(ConnectionIssue.INVALID_ADDRESS)
    val allowedHttp = allowDebug && parsed.host in setOf("10.0.2.2", "127.0.0.1", "localhost")
    if (!parsed.isHttps && !allowedHttp) throw ConnectionFailure(ConnectionIssue.HTTPS_REQUIRED)
    val hasCredentials = parsed.username.isNotEmpty() || parsed.password.isNotEmpty()
    val hasPath = parsed.encodedPath != "/" || parsed.query != null || parsed.fragment != null
    if (hasCredentials || hasPath) {
        throw ConnectionFailure(ConnectionIssue.ORIGIN_REQUIRED)
    }
    return parsed.toString().removeSuffix("/")
}

class RoomtoneApi(private val vault: SessionVault, private val connected: () -> Boolean) {
    private val jsonType = "application/json; charset=utf-8".toMediaType()
    private val playbackJson = Json(roomtoneJson) { encodeDefaults = false }
    private val invalidation = MutableSharedFlow<InvalidSession>(extraBufferCapacity = 8)
    val invalidSessions = invalidation.asSharedFlow()

    private val client = OkHttpClient.Builder()
        .followRedirects(false).followSslRedirects(false).connectTimeout(6, TimeUnit.SECONDS)
        .addNetworkInterceptor { chain ->
            val certificates = chain.connection()?.handshake()?.peerCertificates.orEmpty()
            checkRevokedServerKeys(certificates.map { it.publicKey })
            chain.proceed(chain.request())
        }
        .callTimeout(22, TimeUnit.SECONDS).build()
    private val uploadClient = client.newBuilder().callTimeout(0, TimeUnit.SECONDS)
        .writeTimeout(90, TimeUnit.SECONDS).readTimeout(90, TimeUnit.SECONDS)
        .retryOnConnectionFailure(false).build()

    val mediaClient: OkHttpClient = client.newBuilder()
        .callTimeout(0, TimeUnit.SECONDS)
        .readTimeout(40, TimeUnit.SECONDS)
        .addInterceptor { chain ->
            if (!connected()) throw IOException("You are offline.")
            val request = chain.request()
            val account = vault.account.value ?: throw IOException("Sign in to access your music.")
            val origin = account.origin.toHttpUrl()
            val url = request.url
            val sameOrigin = url.host == origin.host && url.port == origin.port && url.scheme == origin.scheme
            if (!sameOrigin || url.queryParameter("rtScope") != account.scope) {
                throw IOException("This media belongs to another Roomtone account.")
            }
            val clean = url.newBuilder().removeAllQueryParameters("rtScope").build()
            val response = chain.proceed(
                request.newBuilder().url(clean).header("Authorization", "Bearer ${account.token}").build()
            )
            if (response.code == 401) {
                val problem = decodeProblem(response.peekBody(8192).string())
                reportInvalidSession(account, problem)
            }
            response
        }.build()

    private fun url(origin: String, segments: List<String>, params: Map<String, String> = emptyMap()): HttpUrl =
        origin.toHttpUrl().newBuilder().addPathSegments("api/v1").apply {
            segments.forEach { addPathSegment(it) }
            params.forEach { (name, value) -> addQueryParameter(name, value) }
        }.build()

    fun mediaUri(account: Account, id: String, quality: AudioQuality): String {
        val params = buildMap {
            put("rtScope", account.scope)
            if (quality != AudioQuality.ORIGINAL) put("format", "mp3")
            if (quality == AudioQuality.ECONOMY) put("bitrate", "96")
        }
        return url(account.origin, listOf("media", id), params).toString()
    }

    fun artworkUri(account: Account?, id: String, size: Int): String? = account?.takeIf { id.isNotBlank() }?.let {
        url(it.origin, listOf("artwork", id), mapOf("size" to "$size", "rtScope" to it.scope)).toString()
    }

    suspend fun login(origin: String, username: String, password: String, device: String): Account {
        val body = buildJsonObject {
            put("username", username.trim())
            put("password", password)
            put("device", device)
        }
        val reply: Identity = call("POST", listOf("session", "native"), body = body, origin = origin)
        return Account(
            origin,
            reply.user,
            reply.session,
            reply.token ?: error("Roomtone did not return a device session.")
        )
    }

    internal suspend fun claimPair(invite: PairInvite, proof: String, device: String): PairChallenge = call(
        "POST",
        listOf("pairing", "claim"),
        origin = invite.origin,
        body = buildJsonObject {
            put("id", invite.id)
            put("proof", proof)
            put("device", device)
        }
    )

    internal suspend fun redeemPair(invite: PairInvite, proof: String, username: String): Account {
        val reply: Identity = call(
            "POST",
            listOf("pairing", "redeem"),
            origin = invite.origin,
            body = buildJsonObject {
                put("id", invite.id)
                put("proof", proof)
            }
        )
        if (reply.user.name != username || reply.token.isNullOrBlank()) throw IOException("Invalid device session.")
        return Account(invite.origin, reply.user, reply.session, reply.token)
    }

    suspend fun checkConnection(origin: String) {
        if (!connected()) throw ConnectionFailure(ConnectionIssue.OFFLINE)
        checkServerIdentity(origin)
        val readinessUrl = origin.toHttpUrl().newBuilder().addPathSegment("readyz").build()
        val readiness = response(Request.Builder().url(readinessUrl).build())
        if (readiness.first != 200) throw ApiFailure(readiness.first, decodeProblem(readiness.second))
    }

    private suspend fun checkServerIdentity(origin: String) {
        val result = response(Request.Builder().url(url(origin, listOf("server"))).build())
        if (result.first == 404) {
            val session = response(Request.Builder().url(url(origin, listOf("session"))).build())
            if (session.first == 401 && decodeProblem(session.second).code == "unauthorized") return
        } else if (result.first == 200) {
            val identity = runCatching { parse<ServerIdentity>(result.second) }.getOrNull()
            if (identity?.service == "roomtone") {
                if (identity.setup == "needs_owner") throw ConnectionFailure(ConnectionIssue.SETUP_REQUIRED)
                return
            }
        }
        throw ConnectionFailure(ConnectionIssue.WRONG_SERVER)
    }

    suspend fun current(): Identity = call("GET", listOf("session"))
    suspend fun logout() = noContent("DELETE", listOf("session"))
    suspend fun home(): Home = call("GET", listOf("home"))
    suspend fun albums(sort: String, offset: Int): Page<Album> =
        call("GET", listOf("albums"), paging(offset) + ("sort" to sort))
    suspend fun album(id: String): Album = call("GET", listOf("albums", id))
    suspend fun artists(offset: Int): Page<Artist> = call("GET", listOf("artists"), paging(offset))
    suspend fun artist(id: String): Artist = call("GET", listOf("artists", id))
    suspend fun mix(kind: String, excluded: List<String> = emptyList()): List<Track> = call(
        "GET",
        listOf("mixes", kind),
        if (excluded.isEmpty()) {
            emptyMap()
        } else {
            mapOf(
                "exclude" to excluded.joinToString(",")
            )
        }
    )
    suspend fun similar(id: String): List<Track> = call("GET", listOf("tracks", id, "similar"))
    suspend fun playSelection(artistId: String?): List<Track> = call(
        "GET",
        listOf("tracks", "selection"),
        artistId?.let { mapOf("artistId" to it) }.orEmpty()
    )

    suspend fun track(id: String): Track = call("GET", listOf("tracks", id))
    internal suspend fun trackCatalog(sort: String, genre: String, year: Int, offset: Int): CatalogPage = call(
        "GET",
        listOf("tracks"),
        buildMap {
            putAll(paging(offset))
            put("sort", sort)
            if (genre.isNotEmpty()) put("genre", genre)
            if (year > 0) put("year", year.toString())
        }
    )

    suspend fun recentTracks(offset: Int): Page<Track> = call("GET", listOf("tracks", "recent"), paging(offset))
    internal suspend fun duplicates(offset: Int): Page<DuplicateGroup> =
        call("GET", listOf("tracks", "duplicates"), paging(offset))

    internal suspend fun saveTrackMetadata(id: String, metadata: TrackMetadata) =
        noContent("PUT", listOf("tracks", id, "metadata"), metadata)

    internal suspend fun clearTrackMetadata(id: String) = noContent("DELETE", listOf("tracks", id, "metadata"))
    internal suspend fun clearTrackArtwork(id: String) = noContent("DELETE", listOf("tracks", id, "artwork"))

    internal suspend fun saveTrackArtwork(id: String, resolver: ContentResolver, uri: Uri) {
        val account = vault.account.value ?: throw IOException("Sign in to continue.")
        val payload = withContext(Dispatchers.IO) {
            val stream = resolver.openInputStream(uri) ?: throw IOException("Could not open this image.")
            stream.source().buffer().use {
                if (it.request(5L * 1024 * 1024 + 1)) {
                    throw ApiFailure(413, Problem("artwork_too_large", "Select an image up to 5 MB."))
                }
                it.readByteArray()
            }
        }
        send(
            "PUT",
            listOf("tracks", id, "artwork"),
            emptyMap(),
            null,
            null,
            account,
            rawPayload = payload.toRequestBody("application/octet-stream".toMediaType())
        )
    }

    suspend fun importStatus(id: String, playlistId: String? = null): ImportResult =
        call("GET", listOf("imports", id), playlistId?.let { mapOf("playlistId" to it) }.orEmpty())
    suspend fun requestImportScan(id: String): ImportResult =
        call("POST", listOf("imports", id, "retry"), body = buildJsonObject {})

    internal suspend fun importFile(
        account: Account,
        resolver: ContentResolver,
        file: ImportDocument,
        playlistId: String? = null
    ): ImportResult {
        if (!connected()) throw ConnectionFailure(ConnectionIssue.OFFLINE)
        if (vault.account.value?.token != account.token) throw IOException("The Roomtone session changed.")
        if (file.size > 1024L * 1024 * 1024) throw ApiFailure(413, Problem("body_too_large", "File too large."))
        val multipart = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("file", file.name.ifBlank { "audio" }, file.requestBody(resolver))
            .build()
        val request = Request.Builder().url(
            url(
                account.origin,
                listOf("imports"),
                playlistId?.let {
                    mapOf("playlistId" to it)
                }.orEmpty()
            )
        )
            .header("X-Roomtone-Client", "android")
            .header("Authorization", "Bearer ${account.token}")
            .post(multipart).build()
        return parse(checkedBody(response(request, uploadClient), account))
    }
    suspend fun search(text: String, offset: Int): Collection =
        call("GET", listOf("search"), paging(offset) + ("q" to text))
    suspend fun favorites(): Collection = call("GET", listOf("favorites"))
    suspend fun favorite(kind: String, id: String, on: Boolean) =
        noContent(if (on) "PUT" else "DELETE", listOf("favorites", kind, id))
    suspend fun playlists(): List<Playlist> = call("GET", listOf("playlists"))
    suspend fun playlist(id: String): Playlist = call("GET", listOf("playlists", id))
    suspend fun createPlaylist(name: String): Playlist =
        call("POST", listOf("playlists"), body = JsonObject(mapOf("name" to JsonPrimitive(name))))
    suspend fun renamePlaylist(id: String, name: String): Playlist =
        call("PATCH", listOf("playlists", id), body = JsonObject(mapOf("name" to JsonPrimitive(name))))
    suspend fun deletePlaylist(id: String) = noContent("DELETE", listOf("playlists", id))
    suspend fun appendToPlaylist(id: String, ids: List<String>) =
        noContent("POST", listOf("playlists", id, "tracks"), tracksBody(ids))
    suspend fun orderPlaylist(id: String, ids: List<String>, revision: String): Playlist =
        call("PUT", listOf("playlists", id, "tracks"), body = tracksBody(ids, revision))
    suspend fun history(offset: Int): Page<Listen> = call("GET", listOf("history"), paging(offset))
    suspend fun stats(days: Int): Stats = call("GET", listOf("stats"), mapOf("days" to "$days"))
    suspend fun playback(): PlaybackState = call("GET", listOf("playback"))

    suspend fun playback(account: Account, revision: Long): PlaybackState? {
        val text = send("GET", listOf("playback"), mapOf("revision" to "$revision"), null, null, account)
        return text.takeIf(String::isNotEmpty)?.let { parse(it) }
    }

    suspend fun savePlayback(account: Account, state: PlaybackWrite): PlaybackProgress = callPayload(
        "PUT",
        listOf("playback"),
        if (state.tracks.size > 10_000) {
            state.copy(tracks = emptyList(), orderedTrackIds = state.tracks.map(Track::id))
        } else {
            state
        },
        account
    )

    suspend fun savePlaybackProgress(account: Account, cursor: PlaybackCursor): PlaybackProgress =
        callPayload("PATCH", listOf("playback"), cursor, account)
    suspend fun record(account: Account, listen: PendingListen) {
        send(
            "PUT",
            listOf("history", listen.id),
            emptyMap(),
            roomtoneJson.encodeToString(listen.event),
            null,
            account
        )
    }
    suspend fun settings(): Settings = call("GET", listOf("settings"))
    suspend fun updateSettings(name: String, value: JsonPrimitive): Settings =
        call("PATCH", listOf("settings"), body = JsonObject(mapOf(name to value)))
    suspend fun sessions(): List<Session> = call("GET", listOf("sessions"))
    suspend fun revoke(id: String) = noContent("DELETE", listOf("sessions", id))
    suspend fun users(): List<User> = call("GET", listOf("admin", "users"))
    suspend fun addUser(username: String, role: String, password: String, createAccount: Boolean): User = call(
        "POST",
        listOf("admin", "users"),
        body = buildJsonObject {
            put("name", username)
            put("role", role)
            put("password", password)
            put("createAccount", createAccount)
        }
    )
    suspend fun updateUser(name: String, key: String, value: JsonPrimitive): User =
        call("PATCH", listOf("admin", "users", name), body = JsonObject(mapOf(key to value)))

    private fun paging(offset: Int) = mapOf("offset" to "$offset", "limit" to PAGE_SIZE.toString())

    private fun tracksBody(ids: List<String>, revision: String? = null) = buildJsonObject {
        put("ids", kotlinx.serialization.json.JsonArray(ids.map(::JsonPrimitive)))
        if (revision != null) put("revision", revision)
    }

    private suspend inline fun <reified T> call(
        method: String,
        path: List<String>,
        params: Map<String, String> = emptyMap(),
        body: JsonObject? = null,
        origin: String? = null
    ): T = parse(send(method, path, params, body?.toString(), origin))

    private suspend inline fun <reified T, reified B> callPayload(
        method: String,
        path: List<String>,
        body: B,
        account: Account
    ): T = parse(send(method, path, emptyMap(), playbackJson.encodeToString(body), null, account))

    private inline fun <reified T> parse(text: String): T = try {
        roomtoneJson.decodeFromString(text)
    } catch (_: SerializationException) {
        throw IOException("Roomtone returned an unreadable response.")
    }

    private suspend inline fun <reified T> noContent(method: String, path: List<String>, body: T) {
        send(method, path, emptyMap(), roomtoneJson.encodeToString(body), null)
    }

    private suspend fun noContent(method: String, path: List<String>) {
        send(method, path, emptyMap(), null, null)
    }

    private suspend fun send(
        method: String,
        path: List<String>,
        params: Map<String, String>,
        body: String?,
        loginOrigin: String?,
        expected: Account? = null,
        rawPayload: RequestBody? = null
    ): String {
        if (!connected()) throw ConnectionFailure(ConnectionIssue.OFFLINE)
        val account = if (loginOrigin == null) expected ?: vault.account.value else null
        if (expected != null && vault.account.value?.token != expected.token) {
            throw IOException("The Roomtone session changed.")
        }
        val origin = loginOrigin ?: account?.origin ?: throw IOException("Sign in to continue.")
        val request = Request.Builder().url(url(origin, path, params)).apply {
            if (method != "GET") header("X-Roomtone-Client", "android")
            if (account != null) header("Authorization", "Bearer ${account.token}")
            val payload =
                rawPayload ?: body?.toRequestBody(jsonType)
                    ?: if (method == "PUT") byteArrayOf().toRequestBody() else null
            method(method, payload)
        }.build()
        return checkedBody(response(request), account)
    }

    private fun checkedBody(result: Pair<Int, String>, account: Account?): String {
        if (result.first !in 200..299) {
            val problem = decodeProblem(result.second)
            if (result.first == 401 && account != null) {
                reportInvalidSession(account, problem)
            }
            throw ApiFailure(result.first, problem)
        }
        return result.second
    }

    private fun decodeProblem(text: String): Problem = runCatching {
        roomtoneJson.decodeFromString<Problem>(text)
    }.getOrElse {
        Problem("unavailable", "Roomtone could not complete the request.")
    }

    private fun reportInvalidSession(account: Account, problem: Problem) {
        if (problem.code in SESSION_ENDINGS) invalidation.tryEmit(InvalidSession(account.token, problem.code))
    }

    private suspend fun response(request: Request, transport: OkHttpClient = client): Pair<Int, String> =
        suspendCancellableCoroutine { continuation ->
            val call = transport.newCall(request)
            continuation.invokeOnCancellation { call.cancel() }
            call.enqueue(object : Callback {
                override fun onFailure(call: Call, e: IOException) {
                    if (continuation.isActive) {
                        continuation.resumeWithException(
                            if (e is FileNotFoundException) e else ConnectionFailure(connectionIssue(e), e)
                        )
                    }
                }

                override fun onResponse(call: Call, response: Response) {
                    response.use {
                        try {
                            val source = response.body.source()
                            if (source.request(16L * 1024 * 1024 + 1)) throw IOException("Response too large.")
                            continuation.resume(response.code to source.readUtf8())
                        } catch (error: IOException) {
                            if (continuation.isActive) continuation.resumeWithException(error)
                        }
                    }
                }
            })
        }

    private fun connectionIssue(error: IOException): ConnectionIssue = when (error) {
        is SSLPeerUnverifiedException -> ConnectionIssue.CERTIFICATE
        is SSLException -> if (generateSequence<Throwable>(error) { it.cause }
                .any { it is java.security.cert.CertificateException }
        ) {
            ConnectionIssue.CERTIFICATE
        } else {
            ConnectionIssue.TLS
        }
        is UnknownHostException -> ConnectionIssue.DNS
        is SocketTimeoutException -> ConnectionIssue.TIMEOUT
        else -> ConnectionIssue.UNREACHABLE
    }

    companion object {
        const val PAGE_SIZE = 36
        private val SESSION_ENDINGS =
            setOf(
                "unauthorized",
                "session_expired",
                "session_revoked",
                "account_disabled",
                "signed_out",
                "engine_credentials"
            )
    }
}
