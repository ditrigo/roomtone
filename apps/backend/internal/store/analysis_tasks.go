package store

import (
	"context"
	"database/sql"
	"time"

	"roomtone/internal/audio"
)

type AnalysisTask struct {
	ID, Root, Path, Stamp, Error string
}

type AnalysisFailure struct {
	TrackID string `json:"trackId"`
	File    string `json:"file"`
	Code    string `json:"code"`
}

type AnalysisStatus struct {
	Pending        int               `json:"pending"`
	Completed      int               `json:"completed"`
	Failed         int               `json:"failed"`
	RecentFailures []AnalysisFailure `json:"recentFailures,omitempty"`
}

func (s *Store) QueueAnalysis(ctx context.Context, tasks []AnalysisTask) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, task := range tasks {
			if _, err := tx.ExecContext(ctx, `INSERT INTO audio_analysis_tasks(track_id,root,path,stamp,status,error,retry_at)
				VALUES(?,?,?,?, CASE WHEN ?!='' THEN 'failed' WHEN EXISTS
				(SELECT 1 FROM track_analysis WHERE track_id=? AND source_stamp=?) THEN 'completed' ELSE 'pending' END, ?, 0)
				ON CONFLICT(track_id) DO UPDATE SET root=excluded.root,path=excluded.path,
				status=excluded.status,error=excluded.error,retry_at=0,stamp=excluded.stamp
				WHERE stamp<>excluded.stamp OR root<>excluded.root OR path<>excluded.path`,
				task.ID, task.Root, task.Path, task.Stamp, task.Error, task.ID, task.Stamp, task.Error); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) PruneAnalysis(ctx context.Context, root string, seen map[string]bool) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT track_id FROM audio_analysis_tasks WHERE root=?", root)
		if err != nil {
			return err
		}
		var removed []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			if !seen[id] {
				removed = append(removed, id)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range removed {
			if _, err := tx.ExecContext(ctx, "DELETE FROM audio_analysis_tasks WHERE track_id=?", id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DueAnalysis(ctx context.Context, root string, now time.Time) ([]AnalysisTask, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT track_id,root,path,stamp FROM audio_analysis_tasks
		WHERE root=? AND status <> 'completed' AND stamp <> '' AND retry_at<=? ORDER BY retry_at,track_id LIMIT 20`, root, now.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []AnalysisTask
	for rows.Next() {
		var task AnalysisTask
		if err := rows.Scan(&task.ID, &task.Root, &task.Path, &task.Stamp); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (s *Store) FailAnalysis(ctx context.Context, task AnalysisTask, code string, retry time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE audio_analysis_tasks SET status='failed',error=?,retry_at=?
		WHERE track_id=? AND stamp=?`, code, retry.UnixMilli(), task.ID, task.Stamp)
	return err
}

func (s *Store) CompleteAnalysis(ctx context.Context, task AnalysisTask, measurement audio.Analysis) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := saveAnalysis(ctx, tx, task.ID, task.Stamp, measurement); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE audio_analysis_tasks SET status='completed',error='',retry_at=0
			WHERE track_id=? AND stamp=?`, task.ID, task.Stamp)
		return err
	})
}

func (s *Store) AnalysisStatus(ctx context.Context) (AnalysisStatus, error) {
	var result AnalysisStatus
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE status='pending'),
		count(*) FILTER (WHERE status='completed'),count(*) FILTER (WHERE status='failed') FROM audio_analysis_tasks`).
		Scan(&result.Pending, &result.Completed, &result.Failed); err != nil {
		return result, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT track_id,path,error FROM audio_analysis_tasks
		WHERE status='failed' ORDER BY retry_at DESC, track_id LIMIT 20`)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var failure AnalysisFailure
		if err := rows.Scan(&failure.TrackID, &failure.File, &failure.Code); err != nil {
			return result, err
		}
		result.RecentFailures = append(result.RecentFailures, failure)
	}
	return result, rows.Err()
}
