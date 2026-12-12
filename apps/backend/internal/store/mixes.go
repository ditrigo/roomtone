package store

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Keep the first published mix for the day even if tastes change on another device.
func (s *Store) DailyMix(ctx context.Context, user, day string, candidates []string) ([]string, error) {
	var ids []string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		body, err := json.Marshal(candidates)
		if err != nil {
			return err
		}
		if len(candidates) > 0 {
			_, err = tx.ExecContext(ctx, `INSERT INTO daily_mixes(username,day,tracks) VALUES(?,?,?)
    ON CONFLICT(username) DO UPDATE SET day=excluded.day,tracks=excluded.tracks WHERE daily_mixes.day<excluded.day`, user, day, string(body))
			if err != nil {
				return err
			}
		}
		var saved string
		err = tx.QueryRowContext(ctx, "SELECT tracks FROM daily_mixes WHERE username=? AND day=?", user, day).Scan(&saved)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal([]byte(saved), &ids)
	})
	return ids, err
}
