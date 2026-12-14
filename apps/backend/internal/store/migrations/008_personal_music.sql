CREATE TABLE import_playlists (
    import_id TEXT NOT NULL REFERENCES music_imports(id) ON DELETE CASCADE,
    username TEXT NOT NULL REFERENCES users(name) ON DELETE CASCADE,
    playlist_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','added','failed')),
    PRIMARY KEY (import_id, username, playlist_id)
);
CREATE INDEX pending_playlist_imports ON import_playlists(status) WHERE status='pending';
CREATE TABLE daily_mixes (
    username TEXT PRIMARY KEY REFERENCES users(name) ON DELETE CASCADE,
    day TEXT NOT NULL,
    tracks TEXT NOT NULL
);
ALTER TABLE settings ADD COLUMN crossfade INTEGER NOT NULL DEFAULT 0 CHECK(crossfade IN (0,1));
