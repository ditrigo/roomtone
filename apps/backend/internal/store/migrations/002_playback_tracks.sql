CREATE TABLE playback_queues (
    username TEXT PRIMARY KEY REFERENCES playback(username) ON DELETE CASCADE,
    tracks TEXT NOT NULL,
    durations TEXT NOT NULL,
    size INTEGER NOT NULL
) STRICT;

INSERT INTO playback_queues
SELECT username, state -> 'tracks',
       (SELECT json_group_array(value ->> 'durationMs' ORDER BY CAST(key AS INTEGER))
        FROM json_each(playback.state, '$.tracks')),
       json_array_length(state, '$.tracks')
FROM playback;

UPDATE playback SET state = json_remove(state, '$.tracks');
