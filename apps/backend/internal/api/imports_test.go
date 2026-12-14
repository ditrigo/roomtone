package api

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

func TestImportStorageRecoveryAndConcurrency(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "music.db"), make([]byte, 32), "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	manager := &importManager{db: db, dir: t.TempDir()}
	stage := filepath.Join(manager.dir, ".staging")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(stage, "upload-test")
	if err := os.WriteFile(temp, []byte("complete"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	item := store.MusicImport{ImportResult: model.ImportResult{ID: strings.Repeat("a", 64), FileName: "tone.flac", CreatedAt: now}, Path: "aa/hash/tone.flac", IndexSince: now}
	var wg sync.WaitGroup
	duplicates := make(chan bool, 2)
	for range 2 {
		wg.Go(func() {
			_, duplicate, err := manager.publish(ctx, item, temp)
			if err != nil {
				t.Error(err)
			}
			duplicates <- duplicate
		})
	}
	wg.Wait()
	first, second := <-duplicates, <-duplicates
	if first == second {
		t.Fatal("expected one new import and one duplicate")
	}
	for i, linked := range []bool{false, true} {
		staged := item
		staged.ID = strings.Repeat(string(rune('b'+i)), 64)
		staged.Path = staged.ID + "/tone.flac"
		if err := db.StageImport(ctx, staged); err != nil {
			t.Fatal(err)
		}
		if linked {
			dest := filepath.Join(manager.dir, staged.Path)
			if err := os.Mkdir(filepath.Dir(dest), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Link(temp, dest); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := manager.recover(ctx); err != nil {
		t.Fatal(err)
	}
	visible, err := db.RecentImports(ctx, 0, 10)
	if err != nil || len(visible.Items) != 2 {
		t.Fatalf("restored %+v: %v", visible, err)
	}
	if _, err := os.Stat(temp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial upload remained: %v", err)
	}
}

func TestInterruptedMultipartAndStorageFull(t *testing.T) {
	var raw bytes.Buffer
	m := multipart.NewWriter(&raw)
	part, err := m.CreateFormFile("file", "original.flac")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, "partial FLAC"); err != nil {
		t.Fatal(err)
	}
	// Simulate disconnection before the boundary that acknowledges a complete part.
	server := &Server{log: slog.Default(), imports: &importManager{dir: t.TempDir(), slots: make(chan struct{}, 1)}}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/imports", &raw)
	req.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	server.uploadMusic(w, req, store.Identity{})
	if w.Code != 400 || !strings.Contains(w.Body.String(), "upload_interrupted") {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	files, err := os.ReadDir(filepath.Join(server.imports.dir, ".staging"))
	if err != nil || len(files) != 0 {
		t.Fatalf("staging files %+v: %v", files, err)
	}
	w = httptest.NewRecorder()
	server.importStorageError(w, &os.PathError{Op: "write", Err: syscall.ENOSPC})
	if w.Code != 507 || !strings.Contains(w.Body.String(), "storage_full") {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

func TestFullDiskDuringUpload(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("requires a device that reports ENOSPC")
	}
	defer full.Close()
	var raw bytes.Buffer
	writer := multipart.NewWriter(&raw)
	part, err := writer.CreateFormFile("file", "test.flac")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("audio")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/imports", &raw)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	s := &Server{log: slog.Default()}
	if _, _, accepted := s.receiveAudio(w, r, full); accepted || w.Code != 507 {
		t.Fatalf("full disk: accepted=%v status=%d", accepted, w.Code)
	}
}

func TestImportDatabaseFull(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE sample(original BLOB); PRAGMA max_page_count=2"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("INSERT INTO sample VALUES (zeroblob(1048576))")
	w := httptest.NewRecorder()
	server := &Server{log: slog.Default()}
	server.importStorageError(w, err)
	if w.Code != http.StatusInsufficientStorage {
		t.Fatalf("full database: %v, got %d", err, w.Code)
	}
}
