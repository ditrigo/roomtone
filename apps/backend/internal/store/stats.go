package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"roomtone/internal/model"
)

func (s *Store) Stats(ctx context.Context, username string, days int, now time.Time) (model.Stats, error) {
	start := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
	stats := model.Stats{Daily: make([]model.DailyStats, days), TopTracks: []model.TrackStats{}, TopArtists: []model.ArtistStats{}}
	for i := range stats.Daily {
		stats.Daily[i].Date = start.AddDate(0, 0, i).Format(time.DateOnly)
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		args := []any{username, start.UnixMilli(), now.UnixMilli()}
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(bytes),0) FROM audio_traffic
			WHERE username=? AND day BETWEEN ? AND ?`, username, start.Format(time.DateOnly), now.UTC().Format(time.DateOnly)).
			Scan(&stats.AudioBytes); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(listened_ms),0), count(DISTINCT track_id)
			FROM listens WHERE username=? AND played_at BETWEEN ? AND ?`, args...).
			Scan(&stats.Plays, &stats.ListenedMs, &stats.TrackCount); err != nil {
			return err
		}
		if err := queryEach(ctx, tx, `SELECT ((played_at - ?) / 86400000) AS day, count(*), sum(listened_ms)
			FROM listens WHERE username=? AND played_at BETWEEN ? AND ? GROUP BY day`,
			append([]any{start.UnixMilli()}, args...), func(r *sql.Rows) error {
				var i, plays int
				var ms int64
				if err := r.Scan(&i, &plays, &ms); err != nil {
					return err
				}
				stats.Daily[i].Plays, stats.Daily[i].ListenedMs = plays, ms
				return nil
			}); err != nil {
			return err
		}
		if err := queryEach(ctx, tx, `SELECT track, count(*) AS plays, sum(listened_ms) AS ms, max(played_at)
			FROM listens WHERE username=? AND played_at BETWEEN ? AND ? GROUP BY track_id
			ORDER BY plays DESC, ms DESC, track_id LIMIT 8`, args, func(r *sql.Rows) error {
			var text string
			var ignored int64
			var top model.TrackStats
			if err := r.Scan(&text, &top.Plays, &top.ListenedMs, &ignored); err != nil {
				return err
			}
			if err := json.Unmarshal([]byte(text), &top.Track); err != nil {
				return err
			}
			stats.TopTracks = append(stats.TopTracks, top)
			return nil
		}); err != nil {
			return err
		}
		return queryEach(ctx, tx, `WITH credits AS (
			SELECT coalesce(json_extract(credit.value,'$.id'),listen.artist_id) AS artist_id,
				coalesce(json_extract(credit.value,'$.name'),listen.artist) AS artist,
				listen.listened_ms, listen.played_at
			FROM listens AS listen LEFT JOIN json_each(listen.track,'$.artists') AS credit
			WHERE listen.username=? AND listen.played_at BETWEEN ? AND ?
		)
			SELECT artist_id, artist, count(*) AS plays, sum(listened_ms) AS ms, max(played_at) FROM credits
			GROUP BY artist_id, CASE WHEN artist_id='' THEN artist ELSE '' END
			ORDER BY plays DESC, ms DESC, artist LIMIT 8`, args, func(r *sql.Rows) error {
			var top model.ArtistStats
			var ignored int64
			if err := r.Scan(&top.ID, &top.Name, &top.Plays, &top.ListenedMs, &ignored); err != nil {
				return err
			}
			stats.TopArtists = append(stats.TopArtists, top)
			return nil
		})
	})
	return stats, err
}

func queryEach(ctx context.Context, tx *sql.Tx, query string, args []any, visit func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := visit(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Store) RecordAudioTraffic(ctx context.Context, username string, at time.Time, bytes int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audio_traffic(username,day,bytes) VALUES(?,?,?)
		ON CONFLICT(username,day) DO UPDATE SET bytes=audio_traffic.bytes+excluded.bytes`,
		username, at.UTC().Format(time.DateOnly), bytes)
	return err
}
