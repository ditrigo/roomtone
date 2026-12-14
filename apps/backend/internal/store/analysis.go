package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"roomtone/internal/audio"
	"roomtone/internal/model"
)

func (s *Store) SaveAnalysis(ctx context.Context, id, stamp string, a audio.Analysis) error {
	return saveAnalysis(ctx, s.db, id, stamp, a)
}

func saveAnalysis(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, id, stamp string, a audio.Analysis) error {
	encoded, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO track_analysis VALUES (?,?,?,?) ON CONFLICT(track_id) DO UPDATE SET
        source_stamp=excluded.source_stamp,measurement=excluded.measurement,gain_db=excluded.gain_db`, id, stamp, string(encoded), a.Gain())
	return err
}

func (s *Store) Measurements(ctx context.Context, tracks []model.Track) (map[string]audio.Analysis, error) {
	result := make(map[string]audio.Analysis, len(tracks))
	// Chunk the query to stay inside the SQLite bind variable limit.
	for len(tracks) > 0 {
		n := min(300, len(tracks))
		args := make([]any, n)
		for i, t := range tracks[:n] {
			args[i] = t.ID
		}
		rows, err := s.db.QueryContext(ctx, "SELECT track_id,measurement FROM track_analysis WHERE track_id IN ("+strings.TrimSuffix(strings.Repeat("?,", n), ",")+")", args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var raw []byte
			var a audio.Analysis
			if err := rows.Scan(&id, &raw); err != nil {
				rows.Close()
				return nil, err
			}
			if err := json.Unmarshal(raw, &a); err != nil {
				rows.Close()
				return nil, err
			}
			result[id] = a
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		tracks = tracks[n:]
	}
	return result, nil
}
