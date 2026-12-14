package store

import (
	"context"
	"database/sql"
)

type ImportPlaylist struct{ ImportID, Username, PlaylistID, TrackID string }

func (s *Store) QueueImportPlaylist(ctx context.Context, id, user, playlist string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO import_playlists(import_id,username,playlist_id) VALUES(?,?,?)
 ON CONFLICT(import_id,username,playlist_id) DO UPDATE SET status='pending'`, id, user, playlist)
	return err
}

func (s *Store) PendingPlaylistTracks(ctx context.Context) ([]ImportPlaylist, error) {
	var result []ImportPlaylist
	rows, err := s.db.QueryContext(ctx, `SELECT p.import_id,p.username,p.playlist_id,i.track_id FROM import_playlists p JOIN music_imports i ON i.id=p.import_id WHERE p.status='pending' AND i.track_id<>'' ORDER BY p.rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v ImportPlaylist
		if err := rows.Scan(&v.ImportID, &v.Username, &v.PlaylistID, &v.TrackID); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
func (s *Store) SetImportPlaylistStatus(ctx context.Context, v ImportPlaylist, status string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE import_playlists SET status=? WHERE import_id=? AND username=? AND playlist_id=?", status, v.ImportID, v.Username, v.PlaylistID)
	return err
}
func (s *Store) ImportPlaylistStatus(ctx context.Context, id, user, playlist string) (string, error) {
	var status string
	err := s.db.QueryRowContext(ctx, "SELECT status FROM import_playlists WHERE import_id=? AND username=? AND playlist_id=?", id, user, playlist).Scan(&status)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return status, err
}
