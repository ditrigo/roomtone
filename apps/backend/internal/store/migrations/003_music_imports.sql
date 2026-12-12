CREATE TABLE music_imports (
    id TEXT PRIMARY KEY,
    file_name TEXT NOT NULL,
    path TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    index_since INTEGER NOT NULL,
    published INTEGER NOT NULL DEFAULT 0 CHECK (published IN (0, 1)),
    track_id TEXT NOT NULL DEFAULT '',
    error_code TEXT NOT NULL DEFAULT ''
);

CREATE INDEX music_imports_recent ON music_imports (published, created_at DESC, id);
CREATE INDEX music_imports_pending ON music_imports (index_since)
    WHERE published = 1 AND track_id = '' AND error_code = '';
