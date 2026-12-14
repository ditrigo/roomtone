package com.roomtone.app.ui

import android.content.ActivityNotFoundException
import android.content.ContentResolver
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.google.zxing.BinaryBitmap
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeReader
import com.roomtone.app.R
import com.roomtone.app.RoomtoneGraph
import com.roomtone.app.data.ConnectionFailure
import com.roomtone.app.data.PairInvite
import com.roomtone.app.data.normalizedOrigin
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

@Composable
internal fun ServerQrButton(
    enabled: Boolean,
    onAddress: (String) -> Unit,
    onError: (String) -> Unit,
    graph: RoomtoneGraph
) {
    var invitation by remember { mutableStateOf<PairInvite?>(null) }
    invitation?.let { PairDialog(it, graph) { invitation = null } }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val unreadable = stringResource(R.string.server_qr_unreadable)
    val noCamera = stringResource(R.string.server_qr_no_camera)
    var choosing by remember { mutableStateOf(false) }

    fun read(load: () -> Bitmap?) {
        scope.launch {
            val address = withContext(Dispatchers.IO) {
                try {
                    load()?.let { bitmap ->
                        try {
                            readServerQr(bitmap)
                        } finally {
                            bitmap.recycle()
                        }
                    }
                } catch (_: IOException) {
                    null
                } catch (_: SecurityException) {
                    null
                }
            }
            if (address == null) {
                onError(unreadable)
            } else {
                val invite = address.invitation
                if (invite == null) onAddress(address.origin) else invitation = invite
            }
        }
    }

    val camera = rememberLauncherForActivityResult(ActivityResultContracts.TakePicturePreview()) { photo ->
        if (photo != null) read { photo }
    }
    val image = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) read { loadQrImage(context.contentResolver, uri) }
    }
    TextButton(onClick = { choosing = true }, enabled = enabled) { Text(stringResource(R.string.server_qr)) }
    if (choosing) {
        AlertDialog(
            onDismissRequest = { choosing = false },
            title = { Text(stringResource(R.string.server_qr)) },
            text = { Text(stringResource(R.string.server_qr_help)) },
            confirmButton = {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    TextButton(onClick = {
                        choosing = false
                        try {
                            camera.launch(null)
                        } catch (_: ActivityNotFoundException) {
                            onError(noCamera)
                        }
                    }) { Text(stringResource(R.string.server_qr_camera)) }
                    TextButton(onClick = {
                        choosing = false
                        image.launch("image/*")
                    }) { Text(stringResource(R.string.server_qr_image)) }
                }
            }
        )
    }
}

private fun loadQrImage(resolver: ContentResolver, uri: Uri): Bitmap? {
    val options = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    resolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, options) }
    options.inSampleSize = 1
    while (maxOf(options.outWidth, options.outHeight) / options.inSampleSize > 2048) options.inSampleSize *= 2
    options.inJustDecodeBounds = false
    return resolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, options) }
}

internal class ScannedServer(val origin: String, val invitation: PairInvite? = null)

internal fun readServerQr(bitmap: Bitmap): ScannedServer? {
    val width = bitmap.width
    val height = bitmap.height
    val pixels = IntArray(width * height)
    bitmap.getPixels(pixels, 0, width, 0, 0, width, height)
    val luminance = RGBLuminanceSource(width, height, pixels)
    return try {
        val text = QRCodeReader().decode(BinaryBitmap(HybridBinarizer(luminance))).text
        PairInvite.parse(text)?.let { ScannedServer(it.origin, it) } ?: ScannedServer(normalizedOrigin(text))
    } catch (_: com.google.zxing.ReaderException) {
        null
    } catch (_: ConnectionFailure) {
        null
    }
}
