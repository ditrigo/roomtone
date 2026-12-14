package com.roomtone.app.playback

import android.app.PendingIntent
import android.content.Intent
import androidx.annotation.OptIn
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DataSourceBitmapLoader
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.roomtone.app.MainActivity
import com.roomtone.app.roomtone

@OptIn(UnstableApi::class)
class PlaybackService : MediaSessionService() {
    private var mediaSession: MediaSession? = null

    override fun onCreate() {
        super.onCreate()
        val attributes = AudioAttributes.Builder().setUsage(
            C.USAGE_MEDIA
        ).setContentType(C.AUDIO_CONTENT_TYPE_MUSIC).build()
        val player = ExoPlayer.Builder(this, NormalizingRenderers(this, roomtone.equalizer::activeGains))
            .setMediaSourceFactory(DefaultMediaSourceFactory(roomtone.offline.dataSource))
            .setAudioAttributes(attributes, true)
            .setHandleAudioBecomingNoisy(true)
            .setWakeMode(C.WAKE_MODE_LOCAL)
            .build()
        val screen = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        mediaSession = MediaSession.Builder(this, player)
            .setSessionActivity(screen)
            .setBitmapLoader(
                DataSourceBitmapLoader.Builder(this)
                    .setDataSourceFactory(OkHttpDataSource.Factory(roomtone.api.mediaClient))
                    .setMaximumOutputDimension(640)
                    .build()
            )
            .setCallback(TransportOnly())
            .build()
        roomtone.playback.attach(player)
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaSession? = mediaSession

    override fun onDestroy() {
        roomtone.playback.detach()
        mediaSession?.let { session ->
            session.player.release()
            session.release()
        }
        mediaSession = null
        super.onDestroy()
    }

    private inner class TransportOnly : MediaSession.Callback {
        override fun onConnect(
            session: MediaSession,
            controller: MediaSession.ControllerInfo
        ): MediaSession.ConnectionResult {
            if (controller.uid == applicationInfo.uid) return super.onConnect(session, controller)
            if (!controller.isTrusted) return MediaSession.ConnectionResult.reject()
            val commands = MediaSession.ConnectionResult.DEFAULT_PLAYER_COMMANDS.buildUpon()
                .remove(Player.COMMAND_CHANGE_MEDIA_ITEMS)
                .remove(Player.COMMAND_SET_MEDIA_ITEM)
                .remove(Player.COMMAND_SET_SHUFFLE_MODE)
                .build()
            return MediaSession.ConnectionResult.AcceptedResultBuilder(
                session,
                controller
            ).setAvailablePlayerCommands(commands).build()
        }

        override fun onAddMediaItems(
            session: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: List<MediaItem>
        ): ListenableFuture<List<MediaItem>> {
            if (controller.uid != applicationInfo.uid || mediaItems.size > QUEUE_LIMIT) {
                return Futures.immediateFailedFuture(SecurityException("This controller cannot add media."))
            }
            val resolved = mediaItems.mapNotNull(roomtone.playback::resolveMedia)
            if (resolved.size != mediaItems.size) {
                return Futures.immediateFailedFuture(IllegalArgumentException("The media request is incomplete."))
            }
            return Futures.immediateFuture(resolved)
        }

        override fun onPlaybackResumption(
            session: MediaSession,
            controller: MediaSession.ControllerInfo,
            isForPlayback: Boolean
        ): ListenableFuture<MediaSession.MediaItemsWithStartPosition> {
            val player = session.player
            if (roomtone.vault.account.value == null || player.mediaItemCount == 0) {
                return Futures.immediateFailedFuture(IllegalStateException("There is no queue to resume."))
            }
            val items = List(player.mediaItemCount, player::getMediaItemAt)
            val result = MediaSession.MediaItemsWithStartPosition(
                items,
                player.currentMediaItemIndex,
                player.currentPosition
            )
            return Futures.immediateFuture(result)
        }
    }
}
