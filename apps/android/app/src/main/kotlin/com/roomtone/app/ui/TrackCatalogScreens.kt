package com.roomtone.app.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.annotation.OptIn
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.media3.common.util.UnstableApi
import com.roomtone.app.R
import com.roomtone.app.data.CatalogFilters
import com.roomtone.app.data.Page
import com.roomtone.app.data.Track
import com.roomtone.app.data.TrackMetadata
import java.io.IOException

@OptIn(UnstableApi::class)
@Composable
internal fun TrackCatalogScreen(recent: Boolean = false) {
    val room = LocalRoom.current
    var sort by rememberSaveable { mutableStateOf("title") }
    var genre by rememberSaveable { mutableStateOf("") }
    var year by rememberSaveable { mutableIntStateOf(0) }
    var reload by remember { mutableIntStateOf(0) }
    var filters by remember { mutableStateOf<CatalogFilters?>(null) }
    var editing by remember { mutableStateOf<Track?>(null) }
    val (catalog, next) = paginated(listOf(recent, sort, genre, year, reload)) { offset ->
        if (recent) {
            room.graph.api.recentTracks(offset)
        } else {
            val page = room.graph.api.trackCatalog(sort, genre, year, offset)
            filters = page.filters
            Page(page.items, page.hasMore)
        }
    }
    val editLabel = stringResource(R.string.catalog_edit_track)
    Column {
        if (!recent) {
            CatalogPickerRow(sort, genre, year, filters, { sort = it }, { genre = it }, { year = it })
            TextButton(onClick = { room.nav.navigate("duplicates") }, modifier = Modifier.padding(horizontal = 12.dp)) {
                Text(stringResource(R.string.catalog_find_duplicates))
            }
        }
        catalog.initial.Show {
            if (catalog.items.isEmpty()) {
                NoticeBlock(stringResource(if (recent) R.string.catalog_no_imports else R.string.catalog_no_matches))
            } else {
                LazyColumn(
                    modifier = Modifier.testTag("track-catalog-list"),
                    contentPadding = PaddingValues(bottom = 16.dp)
                ) {
                    itemsIndexed(catalog.items, key = { _, track -> track.id }) { index, track ->
                        TrackRow(
                            track,
                            { room.graph.playback.play(room.controller, catalog.items, index) },
                            if (room.account.user.role == "admin") {
                                listOf(TrackAction(editLabel) { editing = track })
                            } else {
                                emptyList()
                            }
                        )
                    }
                    item { CatalogLoadMore(catalog.hasMore, catalog.loading, catalog.failure, next) }
                }
            }
        }
    }
    editing?.let { track ->
        TrackMetadataDialog(track, { editing = null }, {
            editing = null
            reload++
        })
    }
}

@Composable
private fun CatalogPickerRow(
    sort: String,
    genre: String,
    year: Int,
    filters: CatalogFilters?,
    setSort: (String) -> Unit,
    setGenre: (String) -> Unit,
    setYear: (Int) -> Unit
) {
    val sorting = listOf(
        "title" to stringResource(R.string.catalog_title),
        "artist" to stringResource(R.string.artist),
        "album" to stringResource(R.string.album),
        "year" to stringResource(R.string.catalog_year)
    )
    val allGenres = stringResource(R.string.catalog_all_genres)
    val allYears = stringResource(R.string.catalog_all_years)
    LazyRow(contentPadding = PaddingValues(horizontal = 12.dp)) {
        item { CatalogDropDown(sorting, sort, setSort) }
        item { CatalogDropDown(listOf("" to allGenres) + filters?.genres.orEmpty().map { it to it }, genre, setGenre) }
        item {
            CatalogDropDown(listOf(0 to allYears) + filters?.years.orEmpty().map { it to it.toString() }, year, setYear)
        }
    }
}

@Composable
private fun <T> CatalogDropDown(items: List<Pair<T, String>>, selected: T, onSelect: (T) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        TextButton(onClick = { open = true }) { Text(items.firstOrNull { it.first == selected }?.second.orEmpty()) }
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            items.forEach { (value, label) ->
                DropdownMenuItem(text = { Text(label) }, onClick = {
                    onSelect(value)
                    open = false
                })
            }
        }
    }
}

@Composable
private fun CatalogLoadMore(hasMore: Boolean, loading: Boolean, failure: String?, next: () -> Unit) {
    if (failure != null) {
        Text(failure, Modifier.padding(horizontal = 16.dp))
    }
    if (hasMore) {
        TextButton(onClick = next, enabled = !loading, modifier = Modifier.fillMaxWidth()) {
            Text(stringResource(if (loading) R.string.catalog_loading else R.string.catalog_load_more))
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
internal fun DuplicatesScreen() {
    val room = LocalRoom.current
    val (groups, next) = paginated("duplicates", room.graph.api::duplicates)
    groups.initial.Show {
        if (groups.items.isEmpty()) {
            NoticeBlock(stringResource(R.string.catalog_no_duplicates))
        } else {
            LazyColumn(contentPadding = PaddingValues(bottom = 16.dp)) {
                groups.items.forEach { group ->
                    item { SectionLabel(group.tracks.firstOrNull()?.title.orEmpty()) }
                    itemsIndexed(group.tracks, key = { _, track -> track.id }) { index, track ->
                        TrackRow(track, { room.graph.playback.play(room.controller, group.tracks, index) })
                    }
                }
                item { CatalogLoadMore(groups.hasMore, groups.loading, groups.failure, next) }
            }
        }
    }
}

@Composable
private fun TrackMetadataDialog(track: Track, close: () -> Unit, saved: () -> Unit) {
    val room = LocalRoom.current
    val context = LocalContext.current
    val resolver = context.contentResolver
    var fields by remember(track.id) {
        mutableStateOf(TrackMetadata(track.title, track.artist, track.album, track.genre, track.year))
    }
    var yearText by remember(track.id) { mutableStateOf(track.year.takeIf { it > 0 }?.toString().orEmpty()) }
    var pending by remember { mutableStateOf(false) }
    var failure by remember { mutableStateOf<String?>(null) }
    fun submit(work: suspend () -> Unit) {
        pending = true
        failure = null
        room.action {
            try {
                work()
                saved()
            } catch (error: IOException) {
                failure = localizedFailure(context, error)
            } finally {
                pending = false
            }
        }
    }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) submit { room.graph.api.saveTrackArtwork(track.id, resolver, uri) }
    }
    AlertDialog(
        onDismissRequest = close,
        title = { Text(stringResource(R.string.catalog_edit_track)) },
        text = {
            Column(
                Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Text(stringResource(R.string.catalog_override_note))
                failure?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                CatalogField(fields.title, R.string.catalog_title) { fields = fields.copy(title = it) }
                CatalogField(fields.artist, R.string.artist) { fields = fields.copy(artist = it) }
                CatalogField(fields.album, R.string.album) { fields = fields.copy(album = it) }
                CatalogField(fields.genre, R.string.catalog_genre) { fields = fields.copy(genre = it) }
                CatalogField(yearText, R.string.catalog_year) { yearText = it.filter(Char::isDigit).take(4) }
                TextButton(enabled = !pending, onClick = { submit { room.graph.api.clearTrackMetadata(track.id) } }) {
                    Text(stringResource(R.string.catalog_original_tags))
                }
                TextButton(enabled = !pending, onClick = { pick.launch("image/*") }) {
                    Text(stringResource(R.string.catalog_replace_cover))
                }
                if (track.artworkId.startsWith("rtcover-")) {
                    TextButton(enabled = !pending, onClick = {
                        submit { room.graph.api.clearTrackArtwork(track.id) }
                    }) {
                        Text(stringResource(R.string.catalog_original_cover))
                    }
                }
            }
        },
        confirmButton = {
            Button(
                enabled =
                !pending && fields.title.isNotBlank() && fields.artist.isNotBlank() && fields.album.isNotBlank(),
                onClick = {
                    submit {
                        room.graph.api.saveTrackMetadata(track.id, fields.copy(year = yearText.toIntOrNull() ?: 0))
                    }
                }
            ) { Text(stringResource(R.string.catalog_save_tags)) }
        },
        dismissButton = { TextButton(onClick = close) { Text(stringResource(R.string.catalog_cancel)) } }
    )
}

@Composable
private fun CatalogField(value: String, label: Int, update: (String) -> Unit) {
    OutlinedTextField(
        value = value,
        onValueChange = { update(it.take(240)) },
        label = { Text(stringResource(label)) },
        singleLine = true,
        modifier = Modifier.fillMaxWidth()
    )
}
