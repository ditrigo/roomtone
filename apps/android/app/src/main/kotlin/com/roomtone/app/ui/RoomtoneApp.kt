@file:OptIn(androidx.compose.material3.ExperimentalMaterial3Api::class)

package com.roomtone.app.ui

import android.Manifest
import android.content.ComponentName
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.LibraryMusic
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.WifiOff
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.media3.session.MediaController
import androidx.media3.session.SessionToken
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import com.roomtone.app.R
import com.roomtone.app.RoomtoneGraph
import com.roomtone.app.data.Account
import com.roomtone.app.playback.PlaybackService
import kotlinx.coroutines.launch

private data class Destination(val route: String, val title: Int, val icon: ImageVector)

private val destinations = listOf(
    Destination("home", R.string.home, Icons.Default.Home),
    Destination("search", R.string.search, Icons.Default.Search),
    Destination("library", R.string.library, Icons.Default.LibraryMusic),
    Destination("favorites", R.string.favorites, Icons.Default.FavoriteBorder),
    Destination("settings", R.string.settings, Icons.Default.Settings)
)

@Composable
fun RoomtoneApp(graph: RoomtoneGraph) {
    val account by graph.vault.account.collectAsStateWithLifecycle()
    Surface(modifier = Modifier.fillMaxSize(), color = CanvasTone) {
        val signedIn = account
        if (signedIn == null) {
            SignInScreen(graph)
        } else {
            key(signedIn.session.id) { ConnectedRoom(graph, signedIn) }
        }
    }
}

@androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
@Composable
private fun ConnectedRoom(graph: RoomtoneGraph, account: Account) {
    val context = LocalContext.current
    val playerStartFailed by rememberUpdatedState(stringResource(R.string.player_start_failed))
    val nav = rememberNavController()
    val entry by nav.currentBackStackEntryAsState()
    val route = entry?.destination?.route ?: "home"
    val scope = rememberCoroutineScope()
    val notices = remember { SnackbarHostState() }
    val online by graph.connectivity.online.collectAsStateWithLifecycle()
    var controller by remember { mutableStateOf<MediaController?>(null) }
    val notificationPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    val ui = RoomUi(graph, account, nav, controller, scope, notices) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) !=
            PackageManager.PERMISSION_GRANTED
        ) {
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    DisposableEffect(context) {
        val target = SessionToken(context, ComponentName(context, PlaybackService::class.java))
        val future = MediaController.Builder(context, target).buildAsync()
        var disposed = false
        future.addListener({
            if (!disposed) {
                runCatching { future.get() }.onSuccess { controller = it }
                    .onFailure { ui.notify(playerStartFailed) }
            }
        }, ContextCompat.getMainExecutor(context))
        onDispose {
            disposed = true
            MediaController.releaseFuture(future)
        }
    }
    LaunchedEffect(online) {
        if (online) {
            runCatching { graph.refreshIdentity() }
            graph.playback.updateCloud(pull = true)
        }
    }
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) {
        if (online) {
            graph.playback.updateCloud(pull = true)
            scope.launch { runCatching { graph.refreshSettings() } }
        }
    }

    CompositionLocalProvider(LocalRoom provides ui) {
        Scaffold(
            topBar = { RoomHeader(route, nav) },
            bottomBar = { RoomNavigation(route, nav) },
            snackbarHost = { SnackbarHost(notices) }
        ) { padding ->
            Column(Modifier.padding(padding).fillMaxSize()) {
                if (!online) OfflineBanner()
                NavHost(navController = nav, startDestination = "home", modifier = Modifier.weight(1f)) {
                    composable("home") { HomeScreen() }
                    composable("search") { SearchScreen() }
                    composable("library") { LibraryScreen() }
                    composable("tracks") { TrackCatalogScreen() }
                    composable("recently-uploaded") { TrackCatalogScreen(recent = true) }
                    composable("duplicates") { DuplicatesScreen() }
                    composable("favorites") { FavoritesScreen() }
                    composable("settings") { SettingsScreen() }
                    composable("downloads") { DownloadsScreen() }
                    composable("imports") { ImportScreen() }
                    composable("history") { HistoryScreen() }
                    composable("stats") { StatsScreen() }
                    composable("users") { UsersScreen() }
                    composable("now") { NowPlayingScreen() }
                    composable("queue") { QueueScreen() }
                    composable("album/{id}") { AlbumScreen(it.arguments?.getString("id").orEmpty()) }
                    composable("artist/{id}") { ArtistScreen(it.arguments?.getString("id").orEmpty()) }
                    composable("playlist/{id}") { PlaylistScreen(it.arguments?.getString("id").orEmpty()) }
                }
            }
        }
    }
}

private val routeTitles = mapOf(
    "now" to R.string.now_playing,
    "queue" to R.string.play_queue,
    "album/{id}" to R.string.album,
    "artist/{id}" to R.string.artist,
    "playlist/{id}" to R.string.playlist,
    "downloads" to R.string.downloads,
    "tracks" to R.string.catalog_all_tracks,
    "recently-uploaded" to R.string.catalog_recent_tracks,
    "duplicates" to R.string.catalog_duplicates,
    "imports" to R.string.import_title,
    "history" to R.string.history,
    "stats" to R.string.listening_stats,
    "users" to R.string.manage_users
)

@Composable
private fun RoomHeader(route: String, nav: NavHostController) {
    val title = routeTitles[route] ?: destinations.find { it.route == route }?.title
    val label = title?.let { stringResource(it) } ?: route.replaceFirstChar { it.uppercase() }
    TopAppBar(
        title = { if (route == "home") Brand() else Text(label) },
        navigationIcon = {
            if (destinations.none { it.route == route }) {
                IconButton(onClick = { nav.popBackStack() }) {
                    Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.nav_back))
                }
            }
        },
        colors = TopAppBarDefaults.topAppBarColors(containerColor = CanvasTone)
    )
}

@androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
@Composable
private fun RoomNavigation(route: String, nav: NavHostController) {
    if (route in listOf("now", "queue")) return
    Column {
        MiniPlayer()
        NavigationBar(containerColor = ColorNavigation) {
            destinations.forEach { destination ->
                val inLibrary =
                    route.substringBefore('/') in
                        listOf("album", "artist", "playlist", "tracks", "recently-uploaded", "duplicates")
                NavigationBarItem(
                    selected = destination.route == route || destination.route == "library" && inLibrary,
                    onClick = {
                        val returnToLibrary = destination.route == "library" && inLibrary
                        if (returnToLibrary && nav.popBackStack(destination.route, inclusive = false)) {
                            return@NavigationBarItem
                        }
                        nav.navigate(destination.route) {
                            popUpTo(nav.graph.findStartDestination().id) { saveState = true }
                            launchSingleTop = true
                            restoreState = !returnToLibrary
                        }
                    },
                    icon = { Icon(destination.icon, contentDescription = null) },
                    label = { Text(stringResource(destination.title), maxLines = 1) }
                )
            }
        }
    }
}

@Composable
private fun OfflineBanner() {
    Row(
        Modifier.fillMaxWidth().background(MaterialTheme.colorScheme.primaryContainer).padding(10.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically
    ) {
        Icon(Icons.Default.WifiOff, null, Modifier.size(17.dp))
        Text(
            stringResource(R.string.offline_banner),
            Modifier.padding(start = 7.dp),
            style = MaterialTheme.typography.labelLarge
        )
    }
}

private val ColorNavigation = androidx.compose.ui.graphics.Color(0xFF1B1720)

@Composable
fun Brand() {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Box(
            Modifier.size(35.dp).clip(RoundedCornerShape(11.dp)).background(AccentTone),
            contentAlignment = Alignment.Center
        ) {
            Icon(
                painterResource(R.drawable.ic_wave),
                contentDescription = null,
                Modifier.size(22.dp),
                tint = MaterialTheme.colorScheme.onPrimary
            )
        }
        Text(stringResource(R.string.app_name), style = MaterialTheme.typography.titleLarge)
    }
}
