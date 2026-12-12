package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"roomtone/internal/model"
)

func (s *Store) SaveCatalogMetadata(ctx context.Context, kind, id string, value model.SourceMetadata) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO catalog_metadata(kind,id,payload) VALUES(?,?,?)
		ON CONFLICT(kind,id) DO UPDATE SET payload=excluded.payload`, kind, id, string(payload))
	return err
}

// A background match preserves earlier selections, including a manual edit made while the job runs.
func fillCatalogMetadata(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, kind, id string, value model.SourceMetadata) (bool, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	result, err := db.ExecContext(ctx, `INSERT INTO catalog_metadata(kind,id,payload) SELECT ?,?,?
		WHERE (? != 'track' OR NOT EXISTS (SELECT 1 FROM deleted_tracks WHERE id=?))
		ON CONFLICT(kind,id) DO NOTHING`, kind, id, string(payload), kind, id)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func (s *Store) CatalogMetadata(ctx context.Context, kind string) (map[string]model.SourceMetadata, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,payload FROM catalog_metadata WHERE kind=?", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]model.SourceMetadata{}
	for rows.Next() {
		var id, payload string
		var metadata model.SourceMetadata
		if err := rows.Scan(&id, &payload); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(payload), &metadata); err != nil {
			return nil, err
		}
		values[id] = metadata
	}
	return values, rows.Err()
}

func (s *Store) RemoveCatalogMetadata(ctx context.Context, kind, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM catalog_metadata WHERE kind=? AND id=?", kind, id)
	return err
}

func (s *Store) providerArtistIDs(ctx context.Context) (map[string]map[string]string, error) {
	artists, err := s.CatalogMetadata(ctx, "artist")
	if err != nil {
		return nil, err
	}
	providers := make(map[string]map[string]string)
	for id, value := range artists {
		if value.Provider == "" {
			continue
		}
		ids := providers[value.Provider]
		if ids == nil {
			ids = make(map[string]string)
			providers[value.Provider] = ids
		}
		if _, ambiguous := ids[value.ID]; ambiguous {
			// A contributor can only be linked to a single local artist.
			id = ""
		}
		ids[value.ID] = id
	}
	return providers, nil
}

func (s *Store) DeleteTrack(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO deleted_tracks(id) VALUES(?)", id); err != nil {
			return err
		}
		return prunePlayback(ctx, tx, id)
	})
}

func (s *Store) IsTrackDeleted(ctx context.Context, id string) (bool, error) {
	var deleted bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM deleted_tracks WHERE id=?)", id).Scan(&deleted)
	return deleted, err
}

func (s *Store) DeletedTracks(ctx context.Context) (map[string]bool, error) {
	return readDeletedTracks(ctx, s.db)
}

func readDeletedTracks(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT id FROM deleted_tracks")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		results[id] = true
	}
	return results, rows.Err()
}

func (s *Store) DeletedImports(ctx context.Context) ([]MusicImport, error) {
	return s.imports(ctx, "track_id IN (SELECT id FROM deleted_tracks)")
}

func (s *Store) ForgetDeletedImport(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM music_imports WHERE id=? AND track_id IN (SELECT id FROM deleted_tracks)", id)
	return err
}
