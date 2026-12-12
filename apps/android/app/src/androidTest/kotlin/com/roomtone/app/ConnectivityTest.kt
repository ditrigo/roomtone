package com.roomtone.app

import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.uiautomator.UiDevice
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class ConnectivityTest {
    @Test
    fun meteredWifiUsesMobileProfile() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val network = InstrumentationRegistry.getArguments().getString("roomtoneWifiNetwork").orEmpty()
        assumeTrue("Supply the fixture Wi-Fi network ID", network.matches(Regex("[A-Za-z0-9_.-]+")))
        val context = instrumentation.targetContext
        val manager = context.getSystemService(ConnectivityManager::class.java)
        val capabilities = manager.getNetworkCapabilities(manager.activeNetwork)
        assumeTrue(capabilities?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true)

        val device = UiDevice.getInstance(instrumentation)
        val previous = device.executeShellCommand("cmd netpolicy list wifi-networks").lineSequence()
            .firstOrNull { it.substringBefore(';') == network }
            ?.substringAfter(';')
        assumeTrue(previous in setOf("true", "false", "none"))
        val profiles = (context.applicationContext as RoomtoneApplication).graph.connectivity.useMobileProfile
        try {
            runBlocking {
                for (metered in listOf(false, true, false)) {
                    device.executeShellCommand("cmd netpolicy set metered-network $network $metered")
                    withTimeout(10_000) { profiles.first { it == metered } }
                }
            }
        } finally {
            val restore = if (previous == "none") "undefined" else previous
            device.executeShellCommand("cmd netpolicy set metered-network $network $restore")
        }
    }
}
