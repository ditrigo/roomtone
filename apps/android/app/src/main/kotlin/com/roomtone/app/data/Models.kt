package com.roomtone.app.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

val roomtoneJson = Json {
    ignoreUnknownKeys = true
    encodeDefaults = true
}

@Serializable
data class Track(
    val id: String,
    val title: String,
    val artist: String,
    val artistId: String,
    val album: String,
    val albumId: String,
    val artworkId: String,
    val durationMs: Long,
    val number: Int,
    val disc: Int,
    val format: String,
    val mime: String,
    val bitRate: Int,
    val favorite: Boolean,
    val genre: String = "",
    val year: Int = 0,
    val genres: List<String> = emptyList(),
    val gainDb: Double? = null,
    val albumGainDb: Double? = null,
    val artists: List<ArtistCredit> = emptyList()
)

@Serializable
data class ArtistCredit(val id: String, val name: String)

@Serializable
data class Album(
    val id: String,
    val title: String,
    val artist: String,
    val artistId: String,
    val artworkId: String,
    val year: Int,
    val trackCount: Int,
    val durationMs: Long,
    val genre: String,
    val favorite: Boolean,
    val tracks: List<Track> = emptyList(),
    val artists: List<ArtistCredit> = emptyList()
)

@Serializable
data class Artist(
    val id: String,
    val name: String,
    val artworkId: String,
    val albumCount: Int,
    val favorite: Boolean,
    val albums: List<Album> = emptyList(),
    val trackCount: Int = 0
)

@Serializable
data class Playlist(
    val id: String,
    val name: String,
    val owner: String,
    val artworkId: String,
    val trackCount: Int,
    val durationMs: Long,
    val editable: Boolean,
    val tracks: List<Track> = emptyList(),
    val revision: String = ""
)

@Serializable
data class Page<T>(val items: List<T>, val hasMore: Boolean)

@Serializable
data class Collection(
    val tracks: List<Track>,
    val albums: List<Album>,
    val artists: List<Artist>,
    val hasMore: Boolean = false
)

@Serializable
data class Home(val newAlbums: List<Album>, val recent: List<Track>)

@Serializable
data class User(val name: String, val role: String, val enabled: Boolean)

@Serializable
data class Session(
    val id: String,
    val device: String,
    val createdAt: Long,
    val lastSeen: Long,
    val expiresAt: Long,
    val current: Boolean
)

@Serializable
data class Identity(val user: User, val session: Session, val token: String? = null)

@Serializable
enum class AudioQuality(val value: String) {
    @SerialName("original")
    ORIGINAL("original"),

    @SerialName("compatible")
    COMPATIBLE("compatible"),

    @SerialName("economy")
    ECONOMY("economy")
}

@Serializable
data class Settings(
    val streamQuality: AudioQuality = AudioQuality.ORIGINAL,
    val scrobble: Boolean = true,
    val crossfade: Boolean = false,
    val wifiQuality: AudioQuality? = null,
    val mobileQuality: AudioQuality? = null,
    val downloadQuality: AudioQuality = AudioQuality.ORIGINAL
) {
    fun streamingQuality(cellular: Boolean): AudioQuality =
        (if (cellular) mobileQuality else wifiQuality) ?: streamQuality
}

@Serializable
data class PlaybackState(
    val revision: Long = 0,
    val tracks: List<Track> = emptyList(),
    val index: Int = -1,
    val positionMs: Long = 0,
    val repeat: String = "off",
    val shuffle: Boolean = false,
    val device: String = "",
    val updatedAt: Long = 0
) {
    fun write() = PlaybackWrite(revision, tracks, index, positionMs, repeat, shuffle)
    fun cursor() = PlaybackCursor(revision, index, positionMs, repeat, shuffle)
}

@Serializable
data class PlaybackWrite(
    val revision: Long,
    val tracks: List<Track>,
    val index: Int,
    val positionMs: Long,
    val repeat: String,
    val shuffle: Boolean,
    val orderedTrackIds: List<String>? = null
)

@Serializable
data class PlaybackCursor(
    val revision: Long,
    val index: Int,
    val positionMs: Long,
    val repeat: String,
    val shuffle: Boolean
)

@Serializable
data class PlaybackProgress(
    val revision: Long,
    val index: Int,
    val positionMs: Long,
    val repeat: String,
    val shuffle: Boolean,
    val device: String,
    val updatedAt: Long
)

@Serializable
data class ListenEvent(val trackId: String, val listenedMs: Long, val playedAt: Long)

@Serializable
data class PendingListen(val id: String, val event: ListenEvent)

@Serializable
data class Listen(val playId: String, val track: Track, val listenedMs: Long, val playedAt: Long)

@Serializable
data class DailyStats(val date: String, val plays: Int, val listenedMs: Long)

@Serializable
data class TrackStats(val track: Track, val plays: Int, val listenedMs: Long)

@Serializable
data class ArtistStats(val id: String, val name: String, val plays: Int, val listenedMs: Long)

@Serializable
data class Stats(
    val plays: Int,
    val listenedMs: Long,
    val trackCount: Int,
    val daily: List<DailyStats>,
    val topTracks: List<TrackStats>,
    val topArtists: List<ArtistStats>,
    val audioBytes: Long = 0
)

@Serializable
data class Problem(val code: String, val message: String, val playback: PlaybackState? = null)
