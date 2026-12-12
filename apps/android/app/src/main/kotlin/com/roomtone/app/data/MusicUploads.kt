package com.roomtone.app.data

import android.content.ContentResolver
import android.net.Uri
import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

internal data class UploadRow(
    val uri: Uri,
    val file: ImportDocument? = null,
    val playlistId: String? = null,
    val result: ImportResult? = null,
    val working: Boolean = false,
    val uploadError: Exception? = null,
    val statusError: Exception? = null
)

internal class MusicUploads(
    private val coroutineScope: CoroutineScope,
    private val vault: SessionVault,
    private val resolver: ContentResolver,
    private val api: RoomtoneApi
) {
    private val state = MutableStateFlow<List<UploadRow>>(emptyList())
    val rows = state.asStateFlow()
    private var batch: Job? = null
    private var status: Job? = null
    private var owner: String? = null

    init {
        coroutineScope.launch {
            vault.account.collect { account ->
                if (owner != account?.token) {
                    owner = account?.token
                    batch?.cancel()
                    status?.cancel()
                    state.value = emptyList()
                }
            }
        }
    }

    fun add(account: Account, documents: List<Uri>, playlistId: String? = null) {
        if (owner != account.token || batch?.isActive == true || documents.isEmpty()) return
        val selected = documents.distinct()
        state.update { rows ->
            rows.filterNot { it.uri in selected } + selected.map { UploadRow(it, playlistId = playlistId) }
        }
        upload(account, selected)
    }

    fun retryFailed(account: Account) {
        if (owner != account.token || batch?.isActive == true) return
        val retry = state.value.filter { it.uploadError != null && it.result == null }.map { it.uri }
        state.update { rows -> rows.map { if (it.uri in retry) it.copy(uploadError = null) else it } }
        upload(account, retry)
    }

    private fun upload(account: Account, selected: List<Uri>) {
        batch = coroutineScope.launch {
            for (uri in selected) {
                val row = state.value.firstOrNull { it.uri == uri } ?: continue
                edit(uri) { it.copy(working = true) }
                try {
                    val document = withContext(Dispatchers.IO) { ImportDocument.read(resolver, uri) }
                    edit(uri) { it.copy(file = document) }
                    val result = api.importFile(account, resolver, document, row.playlistId)
                    edit(uri) { it.copy(result = result) }
                } catch (error: IOException) {
                    edit(uri) { it.copy(uploadError = error) }
                } catch (error: SecurityException) {
                    edit(uri) { it.copy(uploadError = error) }
                } finally {
                    if (owner == account.token) edit(uri) { it.copy(working = false) }
                }
                poll(account)
            }
        }
    }

    fun refresh(account: Account, uri: Uri, retry: Boolean) {
        if (owner != account.token) return
        if (retry) {
            coroutineScope.launch {
                val item = state.value.find { it.uri == uri } ?: return@launch
                val id = item.result?.id ?: return@launch
                edit(uri) { it.copy(statusError = null) }
                try {
                    val result = api.requestImportScan(id)
                    if (owner == account.token) edit(uri) { it.copy(result = result) }
                } catch (error: IOException) {
                    if (owner == account.token) edit(uri) { it.copy(statusError = error) }
                }
                poll(account)
            }
        } else {
            edit(uri) { it.copy(statusError = null) }
            poll(account)
        }
    }

    private fun poll(account: Account) {
        if (status?.isActive == true || owner != account.token) return
        status = coroutineScope.launch {
            while (owner == account.token) {
                val items = state.value.filter {
                    (
                        it.result?.status == "indexing" ||
                            it.result?.playlistStatus == "pending" &&
                            it.result.status == "ready"
                        ) &&
                        it.statusError == null
                }
                if (items.isEmpty()) break
                delay(1800)
                for (item in items) {
                    val result = requireNotNull(item.result)
                    try {
                        val current = api.importStatus(result.id, item.playlistId)
                        if (owner == account.token) {
                            edit(item.uri) {
                                it.copy(
                                    result = current.copy(
                                        duplicate =
                                        result.duplicate || current.duplicate
                                    )
                                )
                            }
                        }
                    } catch (error: IOException) {
                        if (owner == account.token) edit(item.uri) { it.copy(statusError = error) }
                    }
                }
            }
        }
    }

    private fun edit(uri: Uri, change: (UploadRow) -> UploadRow) {
        state.update { rows -> rows.map { if (it.uri == uri) change(it) else it } }
    }
}
