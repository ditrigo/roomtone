CREATE TABLE roomtone_albums (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    created_here INTEGER NOT NULL CHECK (created_here IN (0,1))
) STRICT;
CREATE TABLE album_assignments (
    track_id TEXT PRIMARY KEY,
    album_id TEXT NOT NULL REFERENCES roomtone_albums(id)
) STRICT;
ALTER TABLE music_imports ADD COLUMN target_album TEXT REFERENCES roomtone_albums(id);
CREATE TABLE album_favorites (
    username TEXT NOT NULL REFERENCES users(name),
    album_id TEXT NOT NULL REFERENCES roomtone_albums(id),
    PRIMARY KEY (username,album_id)
) STRICT;
