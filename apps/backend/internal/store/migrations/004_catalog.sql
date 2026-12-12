CREATE TABLE track_overrides (
    track_id TEXT PRIMARY KEY,
    metadata TEXT CHECK (metadata IS NULL OR json_valid(metadata)),
    artwork_id TEXT UNIQUE,
    artwork_type TEXT,
    artwork BLOB,
    CHECK ((artwork_id IS NULL AND artwork_type IS NULL AND artwork IS NULL)
        OR (artwork_id IS NOT NULL AND artwork_type IS NOT NULL AND artwork IS NOT NULL))
) STRICT;
