package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"roomtone/internal/model"
)

type MusicImport struct {
	model.ImportResult
	TargetAlbum string
	Path        string
	IndexSince  time.Time
	Published   bool
}

const importFields = "id, file_name, path, created_at, index_since, published, track_id, error_code"

func readImport(row interface{ Scan(...any) error }) (MusicImport, error) {
	var item MusicImport
	var created, started int64
	err := row.Scan(&item.ID, &item.FileName, &item.Path, &created, &started,
		&item.Published, &item.TrackID, &item.ErrorCode)
	item.CreatedAt = time.UnixMilli(created).UTC()
	item.IndexSince = time.UnixMilli(started).UTC()
	item.Status = "indexing"
	switch {
	case item.TrackID != "":
		item.Status = "ready"
	case item.ErrorCode != "":
		item.Status = "index_error"
	}
	return item, err
}

func (s *Store) MusicImport(ctx context.Context, id string) (MusicImport, error) {
	return readImport(s.db.QueryRowContext(ctx, "SELECT "+importFields+" FROM music_imports WHERE id=?", id))
}

func (s *Store) imports(ctx context.Context, where string, args ...any) ([]MusicImport, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+importFields+" FROM music_imports WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]MusicImport, 0)
	for rows.Next() {
		item, err := readImport(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) RecentImports(ctx context.Context, offset, limit int) (model.Page[model.ImportResult], error) {
	items, err := s.imports(ctx, "published=1 ORDER BY created_at DESC, id LIMIT ? OFFSET ?", limit+1, offset)
	page := model.Page[model.ImportResult]{Items: make([]model.ImportResult, 0, len(items)), HasMore: len(items) > limit}
	for _, item := range items[:min(len(items), limit)] {
		page.Items = append(page.Items, item.ImportResult)
	}
	return page, err
}

func (s *Store) UnpublishedImports(ctx context.Context) ([]MusicImport, error) {
	return s.imports(ctx, "published=0")
}

type ImportBacklog struct {
	Count    int   `json:"count"`
	OldestAt int64 `json:"oldestAt,omitempty"`
}

func (s *Store) ImportBacklog(ctx context.Context) (ImportBacklog, error) {
	var result ImportBacklog
	err := s.db.QueryRowContext(ctx, `SELECT count(*),coalesce(min(index_since),0) FROM music_imports
		WHERE published=1 AND track_id='' AND error_code=''`).Scan(&result.Count, &result.OldestAt)
	return result, err
}

func (s *Store) PendingImports(ctx context.Context) ([]MusicImport, error) {
	return s.imports(ctx, "published=1 AND track_id='' AND error_code='' ORDER BY index_since LIMIT 100")
}

func (s *Store) StageImport(ctx context.Context, item MusicImport) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO music_imports (id, file_name, path, created_at, index_since,target_album)
		VALUES (?, ?, ?, ?, ?,nullif(?,''))`, item.ID, item.FileName, item.Path, item.CreatedAt.UnixMilli(), item.IndexSince.UnixMilli(), item.TargetAlbum)
	return err
}

func (s *Store) PublishImport(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE music_imports SET published=1, index_since=?, track_id='', error_code='' WHERE id=?", time.Now().UnixMilli(), id)
	return err
}

func (s *Store) ForgetUnpublishedImport(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM music_imports WHERE id=? AND published=0", id)
	return err
}

func (s *Store) MarkImport(ctx context.Context, id, trackID, errorCode string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var target sql.NullString
		err := tx.QueryRowContext(ctx, `UPDATE music_imports SET track_id=?, error_code=?
            WHERE id=? AND published=1 AND track_id='' RETURNING target_album`, trackID, errorCode, id).Scan(&target)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if trackID != "" {
			if _, err := tx.ExecContext(ctx, "DELETE FROM deleted_tracks WHERE id=?", trackID); err != nil {
				return err
			}
			if target.Valid {
				return assignTrack(ctx, tx, trackID, target.String)
			}
		}
		return nil
	})
}

func (s *Store) RetryImport(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE music_imports SET error_code='', index_since=?
		WHERE id=? AND published=1 AND track_id='' AND error_code<>''`, time.Now().UnixMilli(), id)
	return err
}

// ImportAdmins uses existing active sessions and their current roles. It never
// extends a session or stores credentials independently of an active session.
func (s *Store) ImportAdmins(ctx context.Context) ([]Identity, error) {
	return s.CatalogSessions(ctx, true)
}

func (s *Store) CatalogSessions(ctx context.Context, adminsOnly bool) ([]Identity, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, hash, secret FROM (
		SELECT u.name, u.role, s.hash, s.secret, s.created_at,
			row_number() OVER (PARTITION BY u.name ORDER BY s.created_at DESC) AS priority
		FROM sessions s JOIN users u ON u.name=s.username
		WHERE (?=0 OR u.role='admin') AND u.enabled=1 AND s.expires_at>?
	) WHERE priority=1 ORDER BY (role='admin') DESC, created_at DESC`, adminsOnly, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var admins []Identity
	for rows.Next() {
		var login Identity
		var hash, secret []byte
		if err := rows.Scan(&login.User.Name, &hash, &secret); err != nil {
			return nil, err
		}
		password, err := s.box.Open(nil, nil, secret, hash)
		if err != nil {
			return nil, fmt.Errorf("open music import session: %w", err)
		}
		login.Password = string(password)
		admins = append(admins, login)
	}
	return admins, rows.Err()
}

func (s *Store) ManagedLibraryID(ctx context.Context) (int, error) {
	var id int
	err := s.db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE name='managed_library_id'").Scan(&id)
	return id, err
}

func (s *Store) SaveManagedLibraryID(ctx context.Context, id int) error {
	_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO metadata(name,value) VALUES ('managed_library_id', ?)", id)
	return err
}
