package com.roomtone.app.data

import android.content.ContentValues
import android.content.Context
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteOpenHelper

/** Listening events remain on disk until the server acknowledges the same or a newer sample. */
internal class ListenOutbox(context: Context) : SQLiteOpenHelper(context, "roomtone_outbox.db", null, 1) {
    override fun onCreate(db: SQLiteDatabase) {
        db.execSQL(
            """CREATE TABLE pending_listens (
                   scope TEXT NOT NULL, id TEXT NOT NULL, track TEXT NOT NULL,
                   listened INTEGER NOT NULL, played INTEGER NOT NULL,
                   PRIMARY KEY(scope, id)
               )"""
        )
        db.execSQL("CREATE INDEX pending_timeline ON pending_listens(scope, played, id)")
    }

    override fun onUpgrade(db: SQLiteDatabase, oldVersion: Int, newVersion: Int) = Unit

    fun remember(scope: String, listen: PendingListen) = rememberAll(scope, listOf(listen))

    fun rememberAll(scope: String, listens: List<PendingListen>) {
        if (listens.isEmpty()) return
        val db = writableDatabase
        db.beginTransaction()
        try {
            for ((id, event) in listens) {
                val values = ContentValues().apply {
                    put("scope", scope)
                    put("id", id)
                    put("track", event.trackId)
                    put("listened", event.listenedMs)
                    put("played", event.playedAt)
                }
                db.delete(
                    "pending_listens",
                    "scope=? AND id=? AND listened<?",
                    arrayOf(scope, id, "${event.listenedMs}")
                )
                db.insertWithOnConflict("pending_listens", null, values, SQLiteDatabase.CONFLICT_IGNORE)
            }
            db.setTransactionSuccessful()
        } finally {
            db.endTransaction()
        }
    }

    fun pending(scope: String): List<PendingListen> = readableDatabase.rawQuery(
        "SELECT id, track, listened, played FROM pending_listens WHERE scope=? ORDER BY played, id",
        arrayOf(scope)
    ).use { rows ->
        buildList {
            while (rows.moveToNext()) {
                add(PendingListen(rows.getString(0), ListenEvent(rows.getString(1), rows.getLong(2), rows.getLong(3))))
            }
        }
    }

    fun acknowledge(scope: String, listen: PendingListen) {
        writableDatabase.delete(
            "pending_listens",
            "scope=? AND id=? AND listened<=?",
            arrayOf(scope, listen.id, "${listen.event.listenedMs}")
        )
    }

    fun remove(scope: String) {
        writableDatabase.delete("pending_listens", "scope=?", arrayOf(scope))
    }
}
