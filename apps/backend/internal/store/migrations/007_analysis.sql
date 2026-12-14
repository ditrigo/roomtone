CREATE TABLE track_analysis (
    track_id TEXT PRIMARY KEY,
    source_stamp TEXT NOT NULL,
    measurement TEXT NOT NULL CHECK(json_valid(measurement)),
    gain_db REAL NOT NULL
) STRICT;
