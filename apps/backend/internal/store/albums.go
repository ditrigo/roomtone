package store

import (
	"context"
	"database/sql"

	"roomtone/internal/model"
)

func (s *Store) HasAlbumChanges(ctx context.Context) (bool, error) {
	var active bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM album_assignments) OR EXISTS(SELECT 1 FROM roomtone_albums WHERE created_here=1)`).Scan(&active)
	return active, err
}

func (s *Store) RegisterAlbum(ctx context.Context, id, title string, created bool) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO roomtone_albums VALUES (?,?,?)
      ON CONFLICT(id) DO UPDATE SET title=excluded.title`, id, title, created)
	return err
}

func (s *Store) CreatedAlbums(ctx context.Context, user string) ([]model.Album, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id,a.title,EXISTS(SELECT 1 FROM album_favorites f WHERE f.username=? AND f.album_id=a.id)
        FROM roomtone_albums a WHERE a.created_here=1 ORDER BY a.rowid DESC`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var albums []model.Album
	for rows.Next() {
		var a model.Album
		if err := rows.Scan(&a.ID, &a.Title, &a.Favorite); err != nil {
			return nil, err
		}
		albums = append(albums, a)
	}
	return albums, rows.Err()
}

func (s *Store) SaveAlbumFavorite(ctx context.Context, user, id string, on bool) error {
	query := "DELETE FROM album_favorites WHERE username=? AND album_id=?"
	if on {
		query = "INSERT OR IGNORE INTO album_favorites VALUES (?,?)"
	}
	_, err := s.db.ExecContext(ctx, query, user, id)
	return err
}

func (s *Store) AssignTracks(ctx context.Context, albumID string, trackIDs []string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, id := range trackIDs {
			if err := assignTrack(ctx, tx, id, albumID); err != nil {
				return err
			}
		}
		return nil
	})
}

func assignTrack(ctx context.Context, tx *sql.Tx, trackID, albumID string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO album_assignments VALUES (?,?) ON CONFLICT(track_id) DO UPDATE SET album_id=excluded.album_id`, trackID, albumID)
	return err
}

// Remember the target even when a duplicate is still waiting for Navidrome's ID.
func (s *Store) TargetImport(ctx context.Context, id, albumID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var trackID string
		if err := tx.QueryRowContext(ctx, "UPDATE music_imports SET target_album=? WHERE id=? RETURNING track_id", albumID, id).Scan(&trackID); err != nil {
			return err
		}
		if trackID != "" {
			return assignTrack(ctx, tx, trackID, albumID)
		}
		return nil
	})
}
