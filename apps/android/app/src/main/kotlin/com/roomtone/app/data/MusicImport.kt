package com.roomtone.app.data

import android.content.ContentResolver
import android.net.Uri
import android.provider.OpenableColumns
import java.io.FileNotFoundException
import kotlinx.serialization.Serializable
import okhttp3.MediaType
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody
import okio.BufferedSink
import okio.source

@Serializable
data class ImportResult(
    val id: String,
    val fileName: String,
    val status: String,
    val createdAt: String,
    val trackId: String? = null,
    val duplicate: Boolean = false,
    val playlistStatus: String? = null
)

internal data class ImportDocument(val uri: Uri, val name: String, val size: Long) {
    companion object {
        fun read(resolver: ContentResolver, uri: Uri): ImportDocument {
            val columns = arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE)
            return resolver.query(uri, columns, null, null, null)?.use { cursor ->
                if (!cursor.moveToFirst()) return@use null
                val name = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                val size = cursor.getColumnIndex(OpenableColumns.SIZE)
                ImportDocument(
                    uri,
                    if (name >= 0) cursor.getString(name).orEmpty() else "",
                    if (size >= 0 && !cursor.isNull(size)) cursor.getLong(size) else -1
                )
            } ?: ImportDocument(uri, "", -1)
        }
    }

    fun requestBody(resolver: ContentResolver): RequestBody = object : RequestBody() {
        override fun contentType(): MediaType = "application/octet-stream".toMediaType()
        override fun contentLength(): Long = size
        override fun isOneShot(): Boolean = true
        override fun writeTo(sink: BufferedSink) {
            val input = try {
                resolver.openInputStream(uri)
            } catch (error: SecurityException) {
                throw FileNotFoundException("The selected document is unavailable.").apply { initCause(error) }
            } ?: throw FileNotFoundException("The selected document is unavailable.")
            input.source().use { sink.writeAll(it) }
        }
    }
}
