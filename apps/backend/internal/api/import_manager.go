package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"roomtone/internal/model"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

type importManager struct {
	playlists *sync.Mutex
	analyze   chan<- struct{}
	dir       string
	db        *store.Store
	engine    *navidrome.Client
	log       *slog.Logger
	slots     chan struct{}
	wake      chan struct{}
	setupMu   sync.Mutex
	publishMu sync.Mutex
	lastScan  time.Time
}

func newImportManager(ctx context.Context, dir string, db *store.Store, engine *navidrome.Client, log *slog.Logger, analyze chan<- struct{}, playlists *sync.Mutex) *importManager {
	m := &importManager{playlists: playlists, analyze: analyze, dir: dir, db: db, engine: engine, log: log, slots: make(chan struct{}, 3), wake: make(chan struct{}, 1)}
	if _, err := m.removeDeleted(ctx); err != nil {
		log.Warn("track deletion recovery failed", "error", err)
	}
	if err := m.recover(ctx); err != nil {
		log.Warn("upload storage recovery failed", "error", err)
	}
	go m.run(ctx)
	return m
}

// Staging files have no extension and only the final hard link is visible to
// the scanner. The database intent is durable before the file is published.
func (m *importManager) recover(ctx context.Context) error {
	items, err := m.db.UnpublishedImports(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		if _, err := os.Stat(filepath.Join(m.dir, item.Path)); err == nil {
			if err := m.db.PublishImport(ctx, item.ID); err != nil {
				return err
			}
		} else if errors.Is(err, os.ErrNotExist) {
			if err := m.db.ForgetUnpublishedImport(ctx, item.ID); err != nil {
				return err
			}
		} else {
			return err
		}
	}
	staging := filepath.Join(m.dir, ".staging")
	files, err := filepath.Glob(filepath.Join(staging, "upload-*"))
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil {
			return err
		}
	}
	return nil
}

func (m *importManager) ensureLibrary(ctx context.Context, auth navidrome.Credentials) (int, error) {
	m.setupMu.Lock()
	defer m.setupMu.Unlock()
	id, err := m.db.ManagedLibraryID(ctx)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	login, err := m.engine.NativeLogin(ctx, auth)
	if err != nil {
		return 0, err
	}
	id, err = m.engine.EnsureImportLibrary(ctx, login.Token)
	if err != nil {
		return 0, err
	}
	if err := m.engine.ShareImportLibrary(ctx, login.Token, id); err != nil {
		return 0, err
	}
	return id, m.db.SaveManagedLibraryID(ctx, id)
}

func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func (m *importManager) publish(ctx context.Context, item store.MusicImport, temp string) (model.ImportResult, bool, error) {
	m.publishMu.Lock()
	defer m.publishMu.Unlock()
	known, err := m.db.MusicImport(ctx, item.ID)
	duplicate := err == nil
	if duplicate {
		if item.TargetAlbum != "" {
			if err := m.db.TargetImport(ctx, item.ID, item.TargetAlbum); err != nil {
				return item.ImportResult, true, err
			}
		}
		item = known
		_, statErr := os.Stat(filepath.Join(m.dir, item.Path))
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return item.ImportResult, true, statErr
		}
		if item.Published && statErr == nil {
			err := m.db.RetryImport(ctx, item.ID)
			if err != nil {
				return item.ImportResult, true, err
			}
			current, err := m.db.MusicImport(ctx, item.ID)
			return current.ImportResult, true, err
		}
	} else if errors.Is(err, sql.ErrNoRows) {
		if err := m.db.StageImport(ctx, item); err != nil {
			return item.ImportResult, false, err
		}
	} else {
		return item.ImportResult, false, err
	}
	path := filepath.Join(m.dir, item.Path)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return item.ImportResult, duplicate, err
	}
	if err := os.Link(temp, path); err != nil && !errors.Is(err, os.ErrExist) {
		return item.ImportResult, duplicate, err
	}
	for _, directory := range []string{dir, filepath.Dir(dir), m.dir} {
		if err := syncDir(directory); err != nil {
			return item.ImportResult, duplicate, err
		}
	}
	item.Status, item.TrackID, item.ErrorCode = "indexing", "", ""
	err = m.db.PublishImport(ctx, item.ID)
	return item.ImportResult, duplicate, err
}

func (m *importManager) wakeWorker() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func (m *importManager) run(ctx context.Context) {
	timer := time.NewTicker(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-m.wake:
		}
		if err := m.index(ctx); err != nil && ctx.Err() == nil {
			m.log.Warn("import indexing delayed", "error", err)
		}
		if err := m.applyPlaylistTargets(ctx); err != nil && ctx.Err() == nil {
			m.log.Warn("playlist imports delayed", "error", err)
		}
	}
}

func (m *importManager) index(ctx context.Context) (indexErr error) {
	items, err := m.db.PendingImports(ctx)
	if err != nil || len(items) == 0 {
		return err
	}
	defer func() {
		if indexErr == nil || ctx.Err() != nil {
			return
		}
		for _, item := range items {
			if time.Since(item.IndexSince) > time.Minute {
				if err := m.db.MarkImport(ctx, item.ID, "", "index_unavailable"); err != nil {
					m.log.Warn("could not save scanner error", "error", err)
				}
			}
		}
	}()
	lib, err := m.db.ManagedLibraryID(ctx)
	if err != nil {
		return err
	}
	admins, err := m.db.ImportAdmins(ctx)
	if err != nil {
		return err
	}
	var auth navidrome.Credentials
	var login navidrome.NativeSession
	for _, admin := range admins {
		candidate := credentials(admin)
		session, loginErr := m.engine.NativeLogin(ctx, candidate)
		if loginErr != nil {
			err = loginErr
			continue
		}
		if login.Token == "" || session.IsAdmin {
			auth, login = candidate, session
		}
		if session.IsAdmin {
			break
		}
	}
	if login.Token == "" {
		return err
	}
	status, err := m.engine.ScanStatus(ctx, auth)
	if err != nil {
		return err
	}
	var folders []string
	for _, item := range items {
		id, err := m.engine.ImportedTrackID(ctx, login.Token, lib, item.Path)
		if err != nil {
			return err
		}
		if id != "" {
			if err := m.db.MarkImport(ctx, item.ID, id, ""); err != nil {
				return err
			}
			m.engine.ClearCatalog()
			select {
			case m.analyze <- struct{}{}:
			default:
			}
		} else if !status.Scanning && time.Since(item.IndexSince) > 2*time.Minute && (status.LastScan.After(item.IndexSince) || time.Since(item.IndexSince) > 5*time.Minute) {
			if err := m.db.MarkImport(ctx, item.ID, "", "index_failed"); err != nil {
				return err
			}
		} else {
			folders = append(folders, filepath.Dir(item.Path))
		}
	}
	if len(folders) > 0 && !status.Scanning && time.Since(m.lastScan) > 15*time.Second {
		m.lastScan = time.Now()
		return m.engine.StartImportScan(ctx, auth, lib, folders)
	}
	return nil
}
