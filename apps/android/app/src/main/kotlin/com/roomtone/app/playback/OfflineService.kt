package com.roomtone.app.playback

import android.app.Notification
import androidx.annotation.OptIn
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.offline.Download
import androidx.media3.exoplayer.offline.DownloadNotificationHelper
import androidx.media3.exoplayer.offline.DownloadService
import androidx.media3.exoplayer.scheduler.Scheduler
import com.roomtone.app.R
import com.roomtone.app.roomtone

@OptIn(UnstableApi::class)
class OfflineService :
    DownloadService(
        NOTIFICATION,
        DEFAULT_FOREGROUND_NOTIFICATION_UPDATE_INTERVAL,
        CHANNEL,
        R.string.channel_downloads,
        0
    ) {
    override fun getDownloadManager() = roomtone.offline.manager

    override fun getScheduler(): Scheduler? = null

    override fun getForegroundNotification(downloads: List<Download>, notMetRequirements: Int): Notification =
        DownloadNotificationHelper(this, CHANNEL).buildProgressNotification(
            this,
            R.drawable.ic_wave,
            null,
            getString(R.string.download_notification),
            downloads,
            notMetRequirements
        )

    companion object {
        const val CHANNEL = "roomtone_downloads"
        const val NOTIFICATION = 42
    }
}
