package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"roomtone/internal/config"
	"roomtone/internal/model"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

type resumableMetadata struct {
	metadataProvider
	block    chan struct{}
	searched chan string
}

func (p resumableMetadata) Search(_ context.Context, kind, query, artist string) ([]model.SourceMetadata, error) {
	p.searched <- query
	return []model.SourceMetadata{{ID: query, Resource: kind, Title: query, Artist: artist, Provider: "fixture", Album: "Mix", DurationMs: 2000}}, nil
}

func (p resumableMetadata) Lookup(ctx context.Context, kind, id string) (model.SourceMetadata, error) {
	if p.block != nil && id == "Second" {
		close(p.block)
		<-ctx.Done()
		return model.SourceMetadata{}, ctx.Err()
	}
	return model.SourceMetadata{ID: id, Resource: kind, Title: id, Album: "Mix", Provider: "fixture"}, nil
}

func TestMetadataJobResumesOnlyUncommittedWork(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMusicFolders.view"):
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","musicFolders":{"musicFolder":[{"id":1}]}}}`)
		case strings.HasSuffix(r.URL.Path, "/search3.view"):
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[
				{"id":"one","title":"First","album":"Mix","albumId":"mix","artist":"Artist","duration":2},
				{"id":"two","title":"Second","album":"Mix","albumId":"mix","artist":"Artist","duration":2}
			]}}}`)
		default:
			t.Errorf("unexpected Navidrome path %s", r.URL.Path)
		}
	}))
	defer engine.Close()
	base, err := url.Parse(engine.URL)
	if err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(t.TempDir(), "roomtone.sqlite")
	open := func() *store.Store {
		db, err := store.Open(t.Context(), database, make([]byte, 32), "owner")
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	server := func(db *store.Store, provider metadataProvider) *Server {
		return &Server{db: db, engine: navidrome.New(base), metadata: provider,
			log: slog.New(slog.NewTextHandler(io.Discard, nil)), config: config.Config{Metadata: config.Metadata{ID: "fixture"}}}
	}

	db := open()
	if _, err := db.CreateSession(t.Context(), "owner", "password", "restart test", time.Hour); err != nil {
		t.Fatal(err)
	}
	checkpoint := metadataCheckpoint{Owner: "owner", Provider: "fixture", Job: metadataJob{ID: "restart", State: "running",
		metadataJobInput: metadataJobInput{Scope: "tracks"}}}
	snapshot, err := json.Marshal(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveMetadataPlan(t.Context(), snapshot, nil); err != nil {
		t.Fatal(err)
	}
	first := resumableMetadata{block: make(chan struct{}), searched: make(chan string, 2)}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := server(db, first)
	s.startMetadataWorker(ctx)
	select {
	case <-first.block:
	case <-time.After(5 * time.Second):
		t.Fatalf("worker never reached second item: %+v", s.metadataJobs.snapshot())
	}
	cancel()
	awaitMetadataJob(t, s, func(job *metadataJob) bool { return job.Processed == 1 })
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db = open()
	defer db.Close()
	second := resumableMetadata{searched: make(chan string, 2)}
	s = server(db, second)
	resume, stop := context.WithCancel(t.Context())
	defer stop()
	s.startMetadataWorker(resume)
	job := awaitMetadataJob(t, s, func(job *metadataJob) bool { return job.State == "completed" })
	if job.Total != 2 || job.Updated != 2 || job.Processed != 2 || len(second.searched) != 1 || <-second.searched != "Second" {
		t.Fatalf("job did not keep its exact progress after reboot: %+v", job)
	}
}

func awaitMetadataJob(t *testing.T, s *Server, complete func(*metadataJob) bool) *metadataJob {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job := s.metadataJobs.snapshot()
		s.metadataJobs.mu.Lock()
		idle := s.metadataJobs.cancel == nil
		s.metadataJobs.mu.Unlock()
		if idle && job != nil && complete(job) {
			return job
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("unexpected metadata job state: %+v", s.metadataJobs.snapshot())
	return nil
}
