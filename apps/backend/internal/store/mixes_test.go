package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

func TestDailyMixSurvivesRestartThenRotates(t *testing.T) {
	ctx := context.Background()
	key := make([]byte, 32)
	path := filepath.Join(t.TempDir(), "roomtone.sqlite")
	db, err := Open(ctx, path, key, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	check := func(day string, candidates, want []string) {
		t.Helper()
		got, err := db.DailyMix(ctx, "Alice", day, candidates)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("got %v, %v; want %v", got, err, want)
		}
	}
	tracks := []string{"a", "b"}
	check("2026-12-01", tracks, tracks)
	db.Close()
	db, err = Open(ctx, path, key, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	check("2026-12-01", []string{"c"}, tracks)
	check("2026-12-02", []string{"c"}, []string{"c"})
}
