package com.roomtone.app.playback

import com.roomtone.app.data.Account
import com.roomtone.app.data.ApiFailure
import com.roomtone.app.data.ListenOutbox
import com.roomtone.app.data.PlaybackState
import com.roomtone.app.data.RoomtoneApi
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

internal suspend fun RoomtoneApi.saveQueue(account: Account, queue: PlaybackState, full: Boolean) = if (full) {
    savePlayback(account, queue.write())
} else {
    try {
        savePlaybackProgress(account, queue.cursor())
    } catch (error: ApiFailure) {
        if (error.status != 405) throw error
        savePlayback(account, queue.write())
    }
}

internal suspend fun RoomtoneApi.sendListens(account: Account, listens: ListenOutbox, active: () -> Boolean) {
    val pending = withContext(Dispatchers.IO) { listens.pending(account.scope) }
    for (listen in pending) {
        if (!active()) return
        try {
            record(account, listen)
        } catch (error: ApiFailure) {
            if (error.status !in setOf(400, 404, 409)) throw error
            // A missing or rejected track must not stall later events or discard this one.
            continue
        }
        withContext(Dispatchers.IO) { listens.acknowledge(account.scope, listen) }
    }
}
