package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"roomtone/internal/model"
)

func (s *Store) TrackOverrides(ctx context.Context) (map[string]model.TrackOverride, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT track_id, coalesce(metadata,'{}'), coalesce(artwork_id,'')
		FROM track_overrides WHERE metadata IS NOT NULL OR artwork_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]model.TrackOverride)
	for rows.Next() {
		var id, metadata string
		var item model.TrackOverride
		if err := rows.Scan(&id, &metadata, &item.ArtworkID); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(metadata), &item.Metadata); err != nil {
			return nil, err
		}
		result[id] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	memberships, err := s.db.QueryContext(ctx, `SELECT t.track_id,a.id,a.title FROM album_assignments t JOIN roomtone_albums a ON a.id=t.album_id`)
	if err != nil {
		return nil, err
	}
	defer memberships.Close()
	for memberships.Next() {
		var track, id, title string
		if err := memberships.Scan(&track, &id, &title); err != nil {
			return nil, err
		}
		override := result[track]
		override.AlbumID, override.AlbumTitle = id, title
		result[track] = override
	}
	if err := memberships.Err(); err != nil {
		return nil, err
	}
	memberships.Close()
	gains, err := s.db.QueryContext(ctx, "SELECT track_id,gain_db FROM track_analysis")
	if err != nil {
		return nil, err
	}
	defer gains.Close()
	for gains.Next() {
		var track string
		var gain float64
		if err := gains.Scan(&track, &gain); err != nil {
			return nil, err
		}
		override := result[track]
		override.GainDB = &gain
		result[track] = override
	}
	if err := gains.Err(); err != nil {
		return nil, err
	}
	gains.Close()
	values, err := s.CatalogMetadata(ctx, "track")
	if err != nil {
		return nil, err
	}
	var artistIDs map[string]map[string]string
	for _, value := range values {
		if len(value.Contributors) != 0 {
			artistIDs, err = s.providerArtistIDs(ctx)
			if err != nil {
				return nil, err
			}
			break
		}
	}
	for id, value := range values {
		override := result[id]
		override.Source = &value
		override.ExternalArtists = artistIDs[value.Provider]
		result[id] = override
	}
	return result, nil
}

func (s *Store) SaveTrackMetadata(ctx context.Context, id string, value model.TrackMetadata) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO track_overrides(track_id,metadata) VALUES (?,?)
		ON CONFLICT(track_id) DO UPDATE SET metadata=excluded.metadata`, id, string(encoded))
	return err
}

func (s *Store) SaveTrackArtwork(ctx context.Context, id, artworkID, mime string, image []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO track_overrides(track_id,artwork_id,artwork_type,artwork) VALUES (?,?,?,?)
		ON CONFLICT(track_id) DO UPDATE SET artwork_id=excluded.artwork_id, artwork_type=excluded.artwork_type,
		artwork=excluded.artwork`, id, artworkID, mime, image)
	return err
}

func (s *Store) RemoveTrackOverride(ctx context.Context, id string, artwork bool) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		statement := "UPDATE track_overrides SET metadata=NULL WHERE track_id=?"
		if artwork {
			statement = "UPDATE track_overrides SET artwork_id=NULL, artwork_type=NULL, artwork=NULL WHERE track_id=?"
		}
		if _, err := tx.ExecContext(ctx, statement, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM track_overrides WHERE track_id=? AND metadata IS NULL AND artwork_id IS NULL", id)
		return err
	})
}

func (s *Store) TrackArtwork(ctx context.Context, artworkID string) (id, mime string, image []byte, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT track_id,artwork_type,artwork FROM track_overrides WHERE artwork_id=?", artworkID).
		Scan(&id, &mime, &image)
	return id, mime, image, err
}

func (s *Store) ImportedTrackIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT track_id FROM music_imports
		WHERE published=1 AND track_id<>'' GROUP BY track_id ORDER BY max(created_at) DESC, track_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}
