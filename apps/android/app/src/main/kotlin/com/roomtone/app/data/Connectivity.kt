package com.roomtone.app.data

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

class Connectivity(context: Context) {
    private val manager = context.getSystemService(ConnectivityManager::class.java)
    private var current: Network? = manager.activeNetwork
    private val state = MutableStateFlow(current != null)
    val online = state.asStateFlow()
    private val mobile = MutableStateFlow(manager.getNetworkCapabilities(current)?.usesMobileProfile() == true)
    val useMobileProfile = mobile.asStateFlow()

    init {
        manager.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                current = network
                state.value = true
            }

            override fun onCapabilitiesChanged(network: Network, capabilities: NetworkCapabilities) {
                if (current == network) {
                    mobile.value = capabilities.usesMobileProfile()
                }
            }

            override fun onLost(network: Network) {
                if (current == network) {
                    current = null
                    state.value = false
                }
            }
        })
    }

    private fun NetworkCapabilities.usesMobileProfile(): Boolean {
        val cellular = hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) &&
            !hasTransport(NetworkCapabilities.TRANSPORT_WIFI) &&
            !hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
        return cellular || !hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
    }
}
