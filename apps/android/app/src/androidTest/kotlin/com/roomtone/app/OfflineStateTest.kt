package com.roomtone.app

import android.graphics.Bitmap
import android.graphics.Color
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter
import com.roomtone.app.data.ListenEvent
import com.roomtone.app.data.ListenOutbox
import com.roomtone.app.data.PendingListen
import com.roomtone.app.ui.readServerQr
import java.util.UUID
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class OfflineStateTest {
    @Test
    fun moreThanOneHundredUnacknowledgedListensSurviveReopening() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val owner = UUID.randomUUID().toString()
        val other = UUID.randomUUID().toString()
        val events = List(133) { i -> PendingListen("play-$i", ListenEvent("track", 15_000, 1_000L + i)) }
        val original = events.first()
        val longer = original.copy(event = original.event.copy(listenedMs = 20_000))
        ListenOutbox(context).use { it.rememberAll(owner, events) }
        ListenOutbox(context).use {
            try {
                assertEquals(events, it.pending(owner))
                assertEquals(emptyList<PendingListen>(), it.pending(other))
                it.remember(owner, longer)
                it.acknowledge(owner, original)
                assertEquals(longer, it.pending(owner).first())
                it.acknowledge(owner, longer)
                assertEquals(events.drop(1), it.pending(owner))
            } finally {
                it.remove(owner)
            }
        }
    }

    @Test
    fun readsRoomtoneOriginFromImageAndRejectsCredentialBearingUrl() {
        assertEquals("https://library.example.test:8443", qr("https://library.example.test:8443/"))
        assertNull(qr("https://listener:password@library.example.test"))
    }

    private fun qr(text: String): String? {
        val size = 240
        val matrix = QRCodeWriter().encode(text, BarcodeFormat.QR_CODE, size, size)
        val pixels = IntArray(size * size) { n -> if (matrix[n % size, n / size]) Color.BLACK else Color.WHITE }
        val bitmap = Bitmap.createBitmap(pixels, size, size, Bitmap.Config.ARGB_8888)
        return try {
            readServerQr(bitmap)?.origin
        } finally {
            bitmap.recycle()
        }
    }
}
