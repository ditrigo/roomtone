package com.roomtone.app.ui

import android.os.Build
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.roomtone.app.R
import com.roomtone.app.RoomtoneGraph
import com.roomtone.app.data.PairChallenge
import com.roomtone.app.data.PairInvite
import com.roomtone.app.data.newDeviceProof
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

@Composable
internal fun PairDialog(invite: PairInvite, graph: RoomtoneGraph, onClose: () -> Unit) {
    val proof = remember(invite) { newDeviceProof() }
    var challenge by remember(invite) { mutableStateOf<PairChallenge?>(null) }
    var failure by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    LaunchedEffect(invite) {
        try {
            challenge = graph.api.claimPair(invite, proof, "Android · ${Build.MODEL}".take(64))
        } catch (e: IOException) {
            failure = localizedFailure(context, e)
        }
    }
    @Suppress("TooGenericExceptionCaught") // Saving the session can also fail in Android Keystore.
    fun finish(claim: PairChallenge) {
        busy = true
        failure = null
        scope.launch {
            try {
                graph.saveSession(graph.api.redeemPair(invite, proof, claim.username))
                onClose()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                failure = localizedFailure(context, e)
            } finally {
                busy = false
            }
        }
    }
    AlertDialog(
        onDismissRequest = { if (!busy) onClose() },
        title = { Text(stringResource(R.string.pair_title)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(invite.origin)
                challenge?.let {
                    Text(it.username, style = MaterialTheme.typography.titleMedium)
                    Text(it.code, style = MaterialTheme.typography.headlineLarge)
                    Text(stringResource(R.string.pair_instructions))
                }
                if (failure == null && challenge == null) Text(stringResource(R.string.pair_loading))
                failure?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = {
            challenge?.let {
                TextButton(onClick = { finish(it) }, enabled = !busy) { Text(stringResource(R.string.pair_finish)) }
            }
        },
        dismissButton = { TextButton(onClick = onClose, enabled = !busy) { Text(stringResource(R.string.cancel)) } }
    )
}
