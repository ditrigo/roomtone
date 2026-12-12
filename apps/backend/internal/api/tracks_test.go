package api

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"roomtone/internal/model"
)

func TestDuplicateGroupsUseDurationAndNormalizedTags(t *testing.T) {
	tracks := []model.Track{
		{ID: "different-version", Artist: "Artist", Title: "Title", DurationMs: 180_000},
		{ID: "duplicate", Artist: " artist ", Title: " Title ", DurationMs: 72_998},
		{ID: "different-artist", Artist: "Other", Title: "Title", DurationMs: 72_001},
		{ID: "original", Artist: "ARTIST", Title: "Title", DurationMs: 71_001},
		{ID: "duration-missing", Artist: "Artist", Title: "Title"},
	}
	groups := duplicateGroups(tracks)
	want := []string{"original", "duplicate"}
	if len(groups) != 1 || len(groups[0].Tracks) != 2 || !reflect.DeepEqual(
		[]string{groups[0].Tracks[0].ID, groups[0].Tracks[1].ID}, want,
	) {
		t.Fatalf("duplicate groups %+v, want %v", groups, want)
	}
}

func TestExternalDirectoryStates(t *testing.T) {
	dir := t.TempDir()
	if actual := externalDirectory(""); actual != "unconfigured" {
		t.Fatalf("unconfigured directory reported %q", actual)
	}
	if actual := externalDirectory(filepath.Join(dir, "missing")); actual != "unavailable" {
		t.Fatalf("missing directory reported %q", actual)
	}
	if actual := externalDirectory(dir); actual != "empty" {
		t.Fatalf("empty directory reported %q", actual)
	}
	if err := os.WriteFile(filepath.Join(dir, "listing-item"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if actual := externalDirectory(dir); actual != "readable" {
		t.Fatalf("populated directory reported %q", actual)
	}
}
