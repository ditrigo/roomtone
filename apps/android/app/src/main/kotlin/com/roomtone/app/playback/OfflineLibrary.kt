package com.roomtone.app.playback

import android.content.Context
import android.system.ErrnoException
import android.system.OsConstants
import androidx.core.net.toUri
import androidx.media3.common.util.UnstableApi
import androidx.media3.database.StandaloneDatabaseProvider
import androidx.media3.datasource.cache.CacheDataSource
import androidx.media3.datasource.cache.NoOpCacheEvictor
import androidx.media3.datasource.cache.SimpleCache
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.offline.Download
import androidx.media3.exoplayer.offline.DownloadManager
import androidx.media3.exoplayer.offline.DownloadRequest
import androidx.media3.exoplayer.offline.DownloadService
import com.roomtone.app.RoomtoneGraph
import com.roomtone.app.data.Account
import com.roomtone.app.data.AudioQuality
import com.roomtone.app.data.Track
import com.roomtone.app.data.roomtoneJson
import java.io.File
import java.util.concurrent.Executors
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable

data class OfflineTrack(
    val scope: String,
    val track: Track,
    val status: Int,
    val percent: Float,
    val bytes: Long,
    val storageFull: Boolean,
    val quality: AudioQuality
)

@Serializable
data class OfflineCollection(val key: String, val title: String, val tracks: List<Track>)

@UnstableApi
class OfflineLibrary(private val graph: RoomtoneGraph) {
    private val context: Context = graph.context
    private val database = StandaloneDatabaseProvider(context)
    private val directory = File(context.noBackupFilesDir, "audio")
    private val cache = SimpleCache(directory, NoOpCacheEvictor(), database)
    private val upstream = OkHttpDataSource.Factory(graph.api.mediaClient)
    private val state = MutableStateFlow<List<OfflineTrack>>(emptyList())
    val tracks = state.asStateFlow()
    private val savedCollections = MutableStateFlow<List<OfflineCollection>>(emptyList())
    val collections = savedCollections.asStateFlow()
    private val full = mutableSetOf<String>()
    private var refreshing = false
    private var refreshPending = false
    private val retired = linkedSetOf<String>()
    private val preferences = context.getSharedPreferences("roomtone_offline", Context.MODE_PRIVATE)
    private val available = MutableStateFlow(
        preferences.getStringSet("savedAudio", emptySet()).orEmpty().associate { saved ->
            saved.substringBeforeLast(':') to
                (AudioQuality.entries.find { it.value == saved.substringAfterLast(':') } ?: AudioQuality.ORIGINAL)
        }
    )
    internal val savedAudio = available.asStateFlow()

    val dataSource = CacheDataSource.Factory().setCache(cache).setUpstreamDataSourceFactory(upstream)
        .setCacheWriteDataSinkFactory(null).setFlags(CacheDataSource.FLAG_IGNORE_CACHE_ON_ERROR)

    val manager = DownloadManager(context, database, cache, upstream, Executors.newFixedThreadPool(2)).apply {
        maxParallelDownloads = 2
        addListener(object : DownloadManager.Listener {
            override fun onInitialized(downloadManager: DownloadManager) {
                refresh()
            }

            override fun onDownloadChanged(
                downloadManager: DownloadManager,
                download: Download,
                finalException: Exception?
            ) {
                if (finalException != null && isStorageError(finalException)) full.add(download.request.id)
                refresh()
            }

            override fun onDownloadRemoved(downloadManager: DownloadManager, download: Download) {
                refresh()
            }
        })
    }

    init {
        retired.addAll(preferences.getStringSet("retired", emptySet()).orEmpty())
        graph.scope.launch {
            graph.vault.account.collect { account ->
                manager.pauseDownloads()
                savedCollections.value = account?.let(::collectionsFor).orEmpty()
                refresh()
            }
        }
        graph.scope.launch {
            while (true) {
                delay(800)
                if (manager.currentDownloads.isNotEmpty()) refresh()
            }
        }
        refresh()
    }

    private fun downloadId(account: Account, track: Track) = "${account.scope}:${track.id}"

    fun cacheKey(account: Account, track: Track, quality: AudioQuality): String {
        val id = downloadId(account, track)
        return if (quality == AudioQuality.ORIGINAL) id else "$id:${quality.value}"
    }

    fun savedQuality(account: Account, track: Track): AudioQuality? = available.value[downloadId(account, track)]

    fun isSaved(account: Account, track: Track): Boolean = savedQuality(account, track) != null

    fun hasSpace(): Boolean = directory.takeIf(File::exists)?.usableSpace?.let { it > 16L * 1024 * 1024 } ?: true

    fun save(account: Account, track: Track) {
        if (graph.vault.account.value?.scope != account.scope || !hasSpace()) return
        storeManual(account, manual(account) + track.id)
        enqueue(account, listOf(track))
    }

    fun retry(account: Account, track: Track) {
        if (graph.vault.account.value?.scope != account.scope || !hasSpace()) return
        enqueue(account, listOf(track))
    }

    fun saveCollection(account: Account, collection: OfflineCollection) {
        if (graph.vault.account.value?.scope != account.scope || !hasSpace()) return
        val saved = collectionsFor(account)
        val known = saved.flatMapTo(mutableSetOf()) { item -> item.tracks.map(Track::id) }
        val existing = state.value.filter { it.scope == account.scope }.mapTo(mutableSetOf()) { it.track.id }
        storeManual(
            account,
            manual(account) + collection.tracks.map(Track::id).filter { it in existing && it !in known }
        )
        val next = saved.filter { it.key != collection.key } + collection
        storeCollections(account, next)
        saved.find { it.key == collection.key }?.let { removeExclusive(account, it, next) }
        enqueue(account, collection.tracks)
    }

    fun removeCollection(account: Account, collection: OfflineCollection) {
        val remaining = collectionsFor(account).filter { it.key != collection.key }
        storeCollections(account, remaining)
        removeExclusive(account, collection, remaining)
    }

    private fun removeExclusive(account: Account, collection: OfflineCollection, remaining: List<OfflineCollection>) {
        val kept = remaining.flatMapTo(manual(account).toMutableSet()) { item -> item.tracks.map(Track::id) }
        collection.tracks.distinctBy(Track::id).filter { it.id !in kept }.forEach {
            manager.removeDownload(downloadId(account, it))
        }
    }

    private fun enqueue(account: Account, tracks: List<Track>) {
        if (retired.remove(account.scope)) persistRetired()
        val existing = state.value.filter { it.scope == account.scope }.associateBy { it.track.id }
        val needsDownload = tracks.distinctBy(Track::id).filter {
            existing[it.id]?.status in setOf(null, Download.STATE_FAILED, Download.STATE_REMOVING)
        }
        val first = needsDownload.firstOrNull() ?: return
        val quality = graph.settings.value.downloadQuality
        DownloadService.sendAddDownload(
            context,
            OfflineService::class.java,
            request(account, first, existing[first.id]?.quality ?: quality),
            true
        )
        for (track in needsDownload.drop(1)) {
            manager.addDownload(request(account, track, existing[track.id]?.quality ?: quality))
        }
    }

    private fun request(account: Account, track: Track, quality: AudioQuality): DownloadRequest {
        val id = downloadId(account, track)
        full.remove(id)
        return DownloadRequest.Builder(id, graph.api.mediaUri(account, track.id, quality).toUri())
            .setCustomCacheKey(cacheKey(account, track, quality))
            .setData(roomtoneJson.encodeToString(track).encodeToByteArray())
            .build()
    }

    fun remove(account: Account, track: Track) {
        storeManual(account, manual(account) - track.id)
        manager.removeDownload(downloadId(account, track))
    }

    fun removeAccount(account: Account) {
        retired.add(account.scope)
        persistRetired()
        storeCollections(account, emptyList())
        storeManual(account, emptySet())
        updateAvailable(available.value.filterKeys { !it.startsWith("${account.scope}:") })
        manager.currentDownloads.filter { it.request.id.startsWith("${account.scope}:") }.forEach {
            manager.removeDownload(it.request.id)
        }
        refresh()
    }

    private fun persistRetired() {
        preferences.edit().putStringSet("retired", retired.toSet()).apply()
    }

    private fun manual(account: Account): Set<String> =
        preferences.getStringSet("${account.scope}:manual", emptySet()).orEmpty()

    private fun storeManual(account: Account, ids: Set<String>) {
        preferences.edit().putStringSet("${account.scope}:manual", ids).apply()
    }

    private fun collectionsFor(account: Account): List<OfflineCollection> = preferences
        .getString("${account.scope}:collections", null)?.let {
            runCatching { roomtoneJson.decodeFromString<List<OfflineCollection>>(it) }.getOrNull()
        }.orEmpty()

    private fun storeCollections(account: Account, collections: List<OfflineCollection>) {
        preferences.edit().putString("${account.scope}:collections", roomtoneJson.encodeToString(collections)).apply()
        if (graph.vault.account.value?.scope == account.scope) savedCollections.value = collections
    }

    suspend fun refreshMissingLevels(account: Account, missing: Set<String>) {
        if (missing.isEmpty() || graph.vault.account.value?.token != account.token) return
        val gains = graph.api.playSelection(null).filter {
            it.id in missing && it.gainDb != null
        }.associateBy(Track::id)
        if (graph.vault.account.value?.token != account.token || gains.isEmpty()) return
        val editor = preferences.edit()
        gains.forEach { (id, track) ->
            editor.putFloat("${account.scope}:gain:$id", requireNotNull(track.gainDb).toFloat())
        }
        editor.apply()
        for (collection in collectionsFor(account).filter { c -> c.tracks.any { it.id in gains } }) {
            val updates = if (collection.key.startsWith("album:")) {
                graph.api.album(collection.key.removePrefix("album:")).tracks.associateBy(Track::id)
            } else {
                gains
            }
            if (graph.vault.account.value?.token != account.token) return
            val current = collectionsFor(account)
            storeCollections(
                account,
                current.map { entry ->
                    if (entry.key ==
                        collection.key
                    ) {
                        entry.copy(tracks = entry.tracks.map { updates[it.id] ?: it })
                    } else {
                        entry
                    }
                }
            )
        }
        refresh()
    }

    fun refresh() {
        refreshPending = true
        if (refreshing) return
        refreshing = true
        graph.scope.launch {
            try {
                while (refreshPending) {
                    refreshPending = false
                    readDownloads()
                }
            } finally {
                refreshing = false
            }
        }
    }

    private suspend fun readDownloads() {
        val indexed = withContext(Dispatchers.IO) {
            buildList {
                manager.downloadIndex.getDownloads().use { cursor ->
                    while (cursor.moveToNext()) add(cursor.download)
                }
            }
        }
        val all = (
            indexed.associateBy {
                it.request.id
            } + manager.currentDownloads.associateBy { it.request.id }
            ).values
        val active = graph.vault.account.value?.scope
        reconcileDownloads(all, active)
        val visible = all.filter { it.request.id.substringBefore(':') !in retired }
        updateAvailable(
            visible.filter { it.state == Download.STATE_COMPLETED }.associate {
                it.request.id to
                    it.quality()
            }
        )
        state.value = visible.mapNotNull { download ->
            val scope = download.request.id.substringBefore(':')
            val track = runCatching { roomtoneJson.decodeFromString<Track>(download.request.data.decodeToString()) }
                .getOrNull() ?: return@mapNotNull null
            val gain = track.gainDb ?: preferences.getFloat("$scope:gain:${track.id}", Float.NaN)
                .takeIf { it.isFinite() }?.toDouble()
            OfflineTrack(
                scope,
                track.copy(gainDb = gain, albumGainDb = null),
                download.state,
                download.percentDownloaded,
                download.bytesDownloaded,
                download.request.id in full || (download.state == Download.STATE_FAILED && !hasSpace()),
                download.quality()
            )
        }.sortedBy { it.track.title.lowercase() }
    }

    private fun updateAvailable(next: Map<String, AudioQuality>) {
        if (next == available.value) return
        available.value = next
        preferences.edit().putStringSet(
            "savedAudio",
            next.mapTo(mutableSetOf()) { (id, quality) ->
                "$id:${quality.value}"
            }
        ).apply()
    }

    private fun Download.quality(): AudioQuality = when {
        request.uri.getQueryParameter("bitrate") == "96" -> AudioQuality.ECONOMY
        request.uri.getQueryParameter("format") == "mp3" -> AudioQuality.COMPATIBLE
        else -> AudioQuality.ORIGINAL
    }

    private fun reconcileDownloads(all: Collection<Download>, active: String?) {
        for (download in all) {
            val id = download.request.id
            val scope = id.substringBefore(':')
            when {
                scope in retired && download.state != Download.STATE_REMOVING -> manager.removeDownload(id)
                scope != active && !download.isTerminalState && download.stopReason == 0 ->
                    manager.setStopReason(id, WAIT_FOR_ACCOUNT)
                scope == active && download.stopReason == WAIT_FOR_ACCOUNT -> manager.setStopReason(id, 0)
            }
        }
        if (active != null && manager.downloadsPaused) manager.resumeDownloads()
    }

    private fun isStorageError(error: Throwable): Boolean = generateSequence(error) { it.cause }
        .any { it is ErrnoException && it.errno == OsConstants.ENOSPC }

    private companion object {
        const val WAIT_FOR_ACCOUNT = 1
    }
}
