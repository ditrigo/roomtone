package store

import (
	"context"
	"database/sql"
	"errors"

	"roomtone/internal/model"
)

func (s *Store) MetadataJob(ctx context.Context) (report, targets []byte, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT report,targets FROM metadata_job WHERE singleton=1").Scan(&report, &targets)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}

func (s *Store) SaveMetadataPlan(ctx context.Context, report, targets []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO metadata_job VALUES (1,?,?)
		ON CONFLICT(singleton) DO UPDATE SET report=excluded.report,targets=excluded.targets`, report, targets)
	return err
}

func (s *Store) SaveMetadataReport(ctx context.Context, report []byte) error {
	_, err := s.db.ExecContext(ctx, "UPDATE metadata_job SET report=? WHERE singleton=1", report)
	return err
}

// A match and its progress become visible together, even across a restart.
func (s *Store) SaveMetadataMatch(ctx context.Context, kind, id string, value model.SourceMetadata, report func(bool) ([]byte, error)) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		saved := false
		if value.ID != "" {
			var err error
			saved, err = fillCatalogMetadata(ctx, tx, kind, id, value)
			if err != nil {
				return err
			}
		}
		data, err := report(saved)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE metadata_job SET report=? WHERE singleton=1", data)
		return err
	})
}
