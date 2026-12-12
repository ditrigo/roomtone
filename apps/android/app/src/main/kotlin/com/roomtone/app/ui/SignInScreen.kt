package com.roomtone.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.roomtone.app.R
import com.roomtone.app.RoomtoneGraph
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch

@Composable
fun SignInScreen(graph: RoomtoneGraph) {
    val hint by graph.signInHint.collectAsStateWithLifecycle()
    var address by rememberSaveable(hint?.origin) { mutableStateOf(hint?.origin.orEmpty()) }
    var user by rememberSaveable(hint?.username) { mutableStateOf(hint?.username.orEmpty()) }
    var password by remember { mutableStateOf("") }
    var error by remember { mutableStateOf<String?>(null) }
    var pending by remember { mutableStateOf(false) }
    var checking by remember { mutableStateOf(false) }
    var verified by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val available = !pending && !checking
    val canSubmit = available && listOf(address, user, password).all(String::isNotBlank)

    fun changeAddress(value: String) {
        address = value
        error = null
        verified = false
    }

    fun checkConnection() {
        checking = true
        verified = false
        error = null
        scope.launch {
            try {
                graph.checkConnection(address)
                verified = true
            } catch (failure: java.io.IOException) {
                error = localizedFailure(context, failure)
            } finally {
                checking = false
            }
        }
    }

    @Suppress("TooGenericExceptionCaught") // This boundary also handles Android Keystore failures.
    fun signIn() {
        if (!canSubmit) return
        pending = true
        error = null
        scope.launch {
            try {
                if (!verified) graph.checkConnection(address)
                graph.signIn(address, user, password)
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (failure: Exception) {
                error = localizedFailure(context, failure)
            } finally {
                pending = false
            }
        }
    }

    Box(
        Modifier.fillMaxSize()
            .background(Brush.linearGradient(listOf(Color(0xFF432C39), CanvasTone, CanvasTone)))
            .safeDrawingPadding().imePadding().verticalScroll(rememberScrollState()).padding(26.dp),
        contentAlignment = Alignment.Center
    ) {
        Column(Modifier.widthIn(max = 440.dp), verticalArrangement = Arrangement.spacedBy(15.dp)) {
            Brand()
            Text(
                stringResource(R.string.sign_in),
                Modifier.padding(top = 14.dp),
                style = MaterialTheme.typography.displayMedium
            )
            val hintText = hint?.reason?.let(::failureString) ?: R.string.sign_in_description
            Text(stringResource(hintText), color = MutedTone)
            AddressField(graph, address, available, checking, verified, ::changeAddress, ::checkConnection) {
                error = it
            }
            OutlinedTextField(
                value = user,
                onValueChange = { user = it.take(64) },
                label = { Text(stringResource(R.string.username)) },
                modifier = Modifier.fillMaxWidth().testTag("username"),
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
                singleLine = true,
                enabled = available
            )
            PasswordField(password, available, { password = it.take(1024) }, ::signIn)
            error?.let {
                Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium)
            }
            Button(
                onClick = ::signIn,
                enabled = canSubmit,
                modifier = Modifier.fillMaxWidth().padding(top = 4.dp).testTag("sign-in")
            ) {
                Text(stringResource(if (pending) R.string.signing_in else R.string.sign_in))
            }
        }
    }
}

@Composable
private fun PasswordField(
    password: String,
    available: Boolean,
    onPasswordChanged: (String) -> Unit,
    submit: () -> Unit
) {
    OutlinedTextField(
        value = password,
        onValueChange = onPasswordChanged,
        label = { Text(stringResource(R.string.password)) },
        modifier = Modifier.fillMaxWidth().testTag("password"),
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
        keyboardActions = KeyboardActions(onDone = { submit() }),
        visualTransformation = PasswordVisualTransformation(),
        singleLine = true,
        enabled = available
    )
}

@Composable
private fun AddressField(
    graph: RoomtoneGraph,
    address: String,
    available: Boolean,
    checking: Boolean,
    verified: Boolean,
    onAddress: (String) -> Unit,
    checkConnection: () -> Unit,
    onError: (String) -> Unit
) {
    OutlinedTextField(
        value = address,
        onValueChange = onAddress,
        label = { Text(stringResource(R.string.server_address)) },
        placeholder = { Text("https://music.example.org") },
        modifier = Modifier.fillMaxWidth().testTag("server-address"),
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next),
        singleLine = true,
        enabled = available
    )
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        ServerQrButton(available, onAddress, onError, graph)
        TextButton(
            onClick = checkConnection,
            enabled = available && address.isNotBlank(),
            modifier = Modifier.testTag("check-connection")
        ) {
            Text(stringResource(if (checking) R.string.server_checking else R.string.server_check))
        }
    }
    if (verified) {
        Text(
            stringResource(R.string.server_connected),
            modifier = Modifier.testTag("connection-ready"),
            color = AccentTone
        )
    }
}
