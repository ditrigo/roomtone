package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"roomtone/internal/model"
)

var ErrQueuePosition = errors.New("position is outside the queue")

const playbackQuery = `SELECT p.state, coalesce(q.tracks, '[]') FROM playback p
	LEFT JOIN playback_queues q USING (username) WHERE p.username=?`

func readPlayback(row *sql.Row) (model.Playback, error) {
	var progressJSON, tracksJSON string
	if err := row.Scan(&progressJSON, &tracksJSON); err != nil {
		return model.EmptyPlayback(), err
	}
	var state model.Playback
	if err := json.Unmarshal([]byte(progressJSON), &state); err != nil {
		return state, err
	}
	err := json.Unmarshal([]byte(tracksJSON), &state.Tracks)
	return state, err
}

func (s *Store) Playback(ctx context.Context, username string) (model.Playback, error) {
	state, err := readPlayback(s.db.QueryRowContext(ctx, playbackQuery, username))
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	return state, err
}

func (s *Store) PlaybackIfChanged(ctx context.Context, username string, known int64) (model.Playback, bool, error) {
	var revision int64
	if err := s.db.QueryRowContext(ctx, playbackRevisionQuery, username).Scan(&revision); err != nil || revision == known {
		return model.Playback{}, false, err
	}
	state, err := s.Playback(ctx, username)
	return state, true, err
}

const playbackRevisionQuery = "SELECT coalesce((SELECT revision FROM playback WHERE username=?), 0)"

func playbackRevision(ctx context.Context, tx *sql.Tx, username string) (int64, error) {
	var revision int64
	err := tx.QueryRowContext(ctx, playbackRevisionQuery, username).Scan(&revision)
	return revision, err
}

func playbackConflict(ctx context.Context, tx *sql.Tx, username string) (model.Playback, error) {
	state, err := readPlayback(tx.QueryRowContext(ctx, playbackQuery, username))
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	return state, err
}

func saveProgress(ctx context.Context, tx *sql.Tx, username, device string, cursor model.PlaybackCursor) (model.PlaybackProgress, error) {
	cursor.Revision++
	progress := model.PlaybackProgress{PlaybackCursor: cursor, Device: device, UpdatedAt: time.Now().UnixMilli()}
	encoded, err := json.Marshal(progress)
	if err != nil {
		return progress, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO playback VALUES (?, ?, ?)
		ON CONFLICT(username) DO UPDATE SET revision=excluded.revision, state=excluded.state`,
		username, cursor.Revision, string(encoded))
	return progress, err
}

func (s *Store) SavePlayback(ctx context.Context, username, device string, state model.Playback) (model.Playback, error) {
	var current model.Playback
	var conflict bool
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		revision, err := playbackRevision(ctx, tx, username)
		if err != nil {
			return err
		}
		if revision != state.Revision {
			conflict = true
			current, err = playbackConflict(ctx, tx, username)
			return err
		}
		deleted, err := readDeletedTracks(ctx, tx)
		if err != nil {
			return err
		}
		state.RemoveTracks(deleted)
		progress, err := saveProgress(ctx, tx, username, device, state.Cursor())
		if err != nil {
			return err
		}
		err = writeQueue(ctx, tx, username, state.Tracks)
		state.SetProgress(progress)
		return err
	})
	if err != nil {
		return model.Playback{}, err
	}
	if conflict {
		return current, ErrConflict
	}
	return state, nil
}

func (s *Store) SavePlaybackProgress(ctx context.Context, username, device string, cursor model.PlaybackCursor) (model.PlaybackProgress, model.Playback, error) {
	var progress model.PlaybackProgress
	var current model.Playback
	var conflict bool
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		revision, err := playbackRevision(ctx, tx, username)
		if err != nil {
			return err
		}
		if revision != cursor.Revision {
			conflict = true
			current, err = playbackConflict(ctx, tx, username)
			return err
		}
		var size int
		var duration int64
		err = tx.QueryRowContext(ctx, `SELECT size,
			CASE WHEN ? >= 0 THEN coalesce(json_extract(durations, '$[' || ? || ']'), 0) ELSE 0 END
			FROM playback_queues WHERE username=?`, cursor.Index, cursor.Index, username).Scan(&size, &duration)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if (size == 0 && (cursor.Index != -1 || cursor.PositionMs != 0)) ||
			(size > 0 && (cursor.Index < 0 || cursor.Index >= size)) {
			return ErrQueuePosition
		}
		if duration > 0 {
			cursor.PositionMs = min(duration, cursor.PositionMs)
		}
		progress, err = saveProgress(ctx, tx, username, device, cursor)
		return err
	})
	if err == nil && conflict {
		err = ErrConflict
	}
	return progress, current, err
}

func scanListen(row interface{ Scan(...any) error }) (model.Listen, error) {
	var event model.Listen
	var track string
	if err := row.Scan(&event.PlayID, &track, &event.ListenedMs, &event.PlayedAt); err != nil {
		return event, err
	}
	err := json.Unmarshal([]byte(track), &event.Track)
	return event, err
}

func (s *Store) Listen(ctx context.Context, username, playID string) (model.Listen, error) {
	return scanListen(s.db.QueryRowContext(ctx, `SELECT play_id,track,listened_ms,played_at FROM listens
		WHERE username=? AND play_id=?`, username, playID))
}

func (s *Store) Record(ctx context.Context, username string, event model.Listen) (bool, error) {
	track, err := json.Marshal(event.Track)
	if err != nil {
		return false, err
	}
	inserted := false
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO listens VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			username, event.PlayID, event.Track.ID, event.Track.ArtistID, event.Track.Artist,
			string(track), event.ListenedMs, event.PlayedAt)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		inserted = count == 1
		if inserted {
			return nil
		}
		result, err = tx.ExecContext(ctx, `UPDATE listens SET listened_ms=max(listened_ms, ?)
			WHERE username=? AND play_id=? AND track_id=?`, event.ListenedMs, username, event.PlayID, event.Track.ID)
		if err != nil {
			return err
		}
		count, err = result.RowsAffected()
		if err == nil && count == 0 {
			return ErrConflict
		}
		return err
	})
	return inserted, err
}

func (s *Store) History(ctx context.Context, username string, offset, limit int) (model.Page[model.Listen], error) {
	page := model.Page[model.Listen]{Items: []model.Listen{}}
	rows, err := s.db.QueryContext(ctx, `SELECT play_id, track, listened_ms, played_at FROM listens
		WHERE username=? ORDER BY played_at DESC, play_id DESC LIMIT ? OFFSET ?`, username, limit+1, offset)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(page.Items) == limit {
			page.HasMore = true
			break
		}
		event, err := scanListen(rows)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, event)
	}
	return page, rows.Err()
}

func (s *Store) Recent(ctx context.Context, username string, limit int) ([]model.Track, error) {
	rows, err := s.db.QueryContext(ctx, `WITH latest AS (
		SELECT track, played_at, play_id, row_number() OVER (PARTITION BY track_id ORDER BY played_at DESC, play_id DESC) AS n
		FROM listens WHERE username=?
	) SELECT track FROM latest WHERE n=1 ORDER BY played_at DESC, play_id DESC LIMIT ?`, username, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tracks := []model.Track{}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		var track model.Track
		if err := json.Unmarshal([]byte(text), &track); err != nil {
			return nil, err
		}
		tracks = append(tracks, track)
	}
	return tracks, rows.Err()
}

func writeQueue(ctx context.Context, tx *sql.Tx, username string, tracks []model.Track) error {
	encoded, err := json.Marshal(tracks)
	if err != nil {
		return err
	}
	durations := make([]int64, len(tracks))
	for i, track := range tracks {
		durations[i] = track.DurationMs
	}
	lengths, err := json.Marshal(durations)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO playback_queues VALUES (?, ?, ?, ?)
		ON CONFLICT(username) DO UPDATE SET tracks=excluded.tracks, durations=excluded.durations, size=excluded.size`,
		username, string(encoded), string(lengths), len(tracks))
	return err
}

func prunePlayback(ctx context.Context, tx *sql.Tx, id string) error {
	rows, err := tx.QueryContext(ctx, `SELECT username FROM playback_queues
		WHERE EXISTS(SELECT 1 FROM json_each(tracks) WHERE value ->> 'id'=?)`, id)
	if err != nil {
		return err
	}
	var users []string
	for rows.Next() {
		var username string
		if err := rows.Scan(&username); err != nil {
			rows.Close()
			return err
		}
		users = append(users, username)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	deleted := map[string]bool{id: true}
	for _, username := range users {
		state, err := readPlayback(tx.QueryRowContext(ctx, playbackQuery, username))
		if err != nil {
			return err
		}
		if !state.RemoveTracks(deleted) {
			continue
		}
		if _, err := saveProgress(ctx, tx, username, "Roomtone", state.Cursor()); err != nil {
			return err
		}
		if err := writeQueue(ctx, tx, username, state.Tracks); err != nil {
			return err
		}
	}
	return nil
}
