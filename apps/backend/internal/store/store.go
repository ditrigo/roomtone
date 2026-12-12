package store

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	ErrConflict  = errors.New("state changed")
	ErrLastAdmin = errors.New("last active admin")
	ErrDisabled  = errors.New("account unavailable")
)

func IsStorageFull(err error) bool {
	var dbErr *sqlite.Error
	return errors.As(err, &dbErr) && dbErr.Code()&0xff == sqlite3.SQLITE_FULL
}

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db  *sql.DB
	box cipher.AEAD
}

func Open(ctx context.Context, path string, key []byte, admin string) (*Store, error) {
	box, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(box)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, box: aead}
	if err := s.initialize(ctx, key, admin); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) initialize(ctx context.Context, key []byte, admin string) error {
	if _, err := s.db.ExecContext(ctx, `PRAGMA busy_timeout=5000;
		PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;`); err != nil {
		return err
	}

	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(entries) {
		return errors.New("database schema is newer than this server")
	}
	for i, entry := range entries {
		if i < version {
			continue
		}
		script, err := migrations.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return err
		}
		err = s.inTx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(script)); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", i+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("apply %s: %w", entry.Name(), err)
		}
	}

	return s.inTx(ctx, func(tx *sql.Tx) error {
		fingerprint := sha256.Sum256(key)
		expected := hex.EncodeToString(fingerprint[:])
		if _, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO metadata VALUES ('key_fingerprint', ?)", expected); err != nil {
			return err
		}
		var actual string
		if err := tx.QueryRowContext(ctx, "SELECT value FROM metadata WHERE name='key_fingerprint'").Scan(&actual); err != nil {
			return err
		}
		if actual != expected {
			return errors.New("the session encryption key does not match this database")
		}
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		if admin == "" {
			return errors.New("set ROOMTONE_ADMIN when initializing a new database")
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO users VALUES (?, 'admin', 1)", admin)
		return err
	})
}

func (s *Store) inTx(ctx context.Context, operation func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := operation(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}
