package com.roomtone.app.ui

import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.media3.session.MediaController
import androidx.navigation.NavHostController
import com.roomtone.app.RoomtoneGraph
import com.roomtone.app.data.Account
import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

class RoomUi(
    val graph: RoomtoneGraph,
    val account: Account,
    val nav: NavHostController,
    val controller: MediaController?,
    private val scope: CoroutineScope,
    private val notices: SnackbarHostState,
    val requestNotifications: () -> Unit
) {
    fun notify(message: String) {
        scope.launch { notices.showSnackbar(message) }
    }

    fun action(work: suspend () -> Unit) {
        scope.launch {
            try {
                work()
            } catch (error: IOException) {
                notices.showSnackbar(localizedFailure(graph.context, error))
            }
        }
    }
}

val LocalRoom = staticCompositionLocalOf<RoomUi> { error("Roomtone is not connected") }
