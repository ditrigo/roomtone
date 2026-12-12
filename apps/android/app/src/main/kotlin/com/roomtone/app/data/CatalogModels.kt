package com.roomtone.app.data

import kotlinx.serialization.Serializable

@Serializable
internal data class CatalogFilters(val genres: List<String>, val years: List<Int>)

@Serializable
internal data class CatalogPage(val items: List<Track>, val hasMore: Boolean, val filters: CatalogFilters)

@Serializable
internal data class DuplicateGroup(val tracks: List<Track>)

@Serializable
internal data class TrackMetadata(
    val title: String,
    val artist: String,
    val album: String,
    val genre: String,
    val year: Int
)
