CREATE TABLE metadata_job (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    report BLOB NOT NULL,
    targets BLOB
);

CREATE TABLE audio_analysis_tasks (
    track_id TEXT PRIMARY KEY,
    root TEXT NOT NULL,
    path TEXT NOT NULL,
    stamp TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'completed', 'failed')),
    error TEXT NOT NULL DEFAULT '',
    retry_at INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX audio_analysis_pending ON audio_analysis_tasks (retry_at, track_id)
    WHERE status <> 'completed';
