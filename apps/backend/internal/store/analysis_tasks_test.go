package store

import (
	"path/filepath"
	"testing"
	"time"

	"roomtone/internal/audio"
)

func TestAnalysisQueueRetainsCompletionAndFailures(t *testing.T) {
	ctx := t.Context()
	database := filepath.Join(t.TempDir(), "roomtone.sqlite")
	open := func() *Store {
		store, err := Open(ctx, database, make([]byte, 32), "owner")
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	s := open()
	now := time.Now()
	completed := AnalysisTask{ID: "done", Root: "/music", Path: "done.flac", Stamp: "old"}
	failed := AnalysisTask{ID: "error", Root: "/music", Path: "error.flac", Stamp: "broken"}
	pending := AnalysisTask{ID: "pending", Root: "/music", Path: "pending.flac", Stamp: "new"}
	if err := s.SaveAnalysis(ctx, completed.ID, completed.Stamp, audio.Analysis{}); err != nil {
		t.Fatal(err)
	}
	if err := s.QueueAnalysis(ctx, []AnalysisTask{completed, failed, pending}); err != nil {
		t.Fatal(err)
	}
	if err := s.FailAnalysis(ctx, failed, "decode_failed", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	defer s.Close()
	items, err := s.DueAnalysis(ctx, "/music", now)
	if err != nil || len(items) != 1 || items[0] != pending {
		t.Fatalf("unexpected resumed tasks %+v, %v", items, err)
	}
	status, err := s.AnalysisStatus(ctx)
	if err != nil || status.Completed != 1 || status.Pending != 1 || status.Failed != 1 ||
		len(status.RecentFailures) != 1 || status.RecentFailures[0].Code != "decode_failed" {
		t.Fatalf("unexpected diagnostic %+v, %v", status, err)
	}
	if err := s.CompleteAnalysis(ctx, pending, audio.Analysis{}); err != nil {
		t.Fatal(err)
	}
	failed.Stamp = "replacement"
	if err := s.QueueAnalysis(ctx, []AnalysisTask{failed}); err != nil {
		t.Fatal(err)
	}
	items, err = s.DueAnalysis(ctx, "/music", now)
	if err != nil || len(items) != 1 || items[0] != failed {
		t.Fatalf("replacement file was not scheduled: %+v, %v", items, err)
	}
}
