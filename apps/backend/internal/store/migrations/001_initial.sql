CREATE TABLE metadata (
    name TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

CREATE TABLE users (
    name TEXT PRIMARY KEY COLLATE NOCASE,
    role TEXT NOT NULL CHECK (role IN ('admin', 'listener')),
    enabled INTEGER NOT NULL CHECK (enabled IN (0, 1))
) STRICT;

CREATE TABLE sessions (
    hash BLOB PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    username TEXT NOT NULL REFERENCES users(name) ON DELETE CASCADE,
    secret BLOB NOT NULL,
    device TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    last_seen INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE INDEX sessions_user ON sessions(username, created_at DESC);
CREATE INDEX sessions_expiration ON sessions(expires_at);

CREATE TABLE settings (
    username TEXT PRIMARY KEY REFERENCES users(name) ON DELETE CASCADE,
    stream_quality TEXT NOT NULL CHECK (stream_quality IN ('original', 'compatible')),
    scrobble INTEGER NOT NULL CHECK (scrobble IN (0, 1))
) STRICT;

CREATE TABLE playback (
    username TEXT PRIMARY KEY REFERENCES users(name) ON DELETE CASCADE,
    revision INTEGER NOT NULL CHECK (revision > 0),
    state TEXT NOT NULL
) STRICT;

CREATE TABLE listens (
    username TEXT NOT NULL REFERENCES users(name) ON DELETE CASCADE,
    play_id TEXT NOT NULL,
    track_id TEXT NOT NULL,
    artist_id TEXT NOT NULL,
    artist TEXT NOT NULL,
    track TEXT NOT NULL,
    listened_ms INTEGER NOT NULL CHECK (listened_ms > 0),
    played_at INTEGER NOT NULL,
    PRIMARY KEY (username, play_id)
) STRICT;

CREATE INDEX listens_timeline ON listens(username, played_at DESC, play_id);
CREATE INDEX listens_track ON listens(username, track_id, played_at DESC);
