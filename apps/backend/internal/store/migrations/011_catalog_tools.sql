CREATE TABLE catalog_metadata (
    kind TEXT NOT NULL CHECK (kind IN ('track','album','artist')),
    id TEXT NOT NULL,
    payload TEXT NOT NULL CHECK (json_valid(payload)),
    PRIMARY KEY (kind,id)
) STRICT;

CREATE TABLE deleted_tracks (id TEXT PRIMARY KEY) STRICT;

CREATE TABLE audio_traffic (
    username TEXT NOT NULL REFERENCES users(name) ON DELETE CASCADE,
    day TEXT NOT NULL,
    bytes INTEGER NOT NULL CHECK (bytes > 0),
    PRIMARY KEY (username,day)
) STRICT;
