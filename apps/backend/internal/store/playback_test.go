package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"roomtone/internal/model"
)

func TestPlaybackMigrationAndProgress(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := migrations.ReadFile("migrations/001_initial.sql")
	if err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	original := model.Playback{
		Revision: 7, Index: 1, PositionMs: 515, Repeat: "all", Shuffle: true,
		Device: "Old Android", UpdatedAt: 12345,
		Tracks: []model.Track{{ID: "duplicate", DurationMs: 1985}, {ID: "other"}, {ID: "duplicate", DurationMs: 1985}},
	}
	snapshot, err := json.Marshal(original)
	if err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	if _, err := legacy.ExecContext(ctx, string(initial)+`PRAGMA user_version=1;
		INSERT INTO users VALUES ('Alice','admin',1);
		INSERT INTO playback VALUES ('Alice',7,?);`, string(snapshot)); err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, path, bytes.Repeat([]byte{37}, 32), "Alice")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrated, err := db.Playback(ctx, "Alice")
	if err != nil || !reflect.DeepEqual(original, migrated) {
		t.Fatalf("migrated playback: %+v (%v)", migrated, err)
	}
	if _, changed, err := db.PlaybackIfChanged(ctx, "Alice", original.Revision); err != nil || changed {
		t.Fatalf("historical progress changed unexpectedly: %v, %v", changed, err)
	}
	cursor := original.Cursor()
	cursor.Index, cursor.PositionMs = 3, 2500
	if _, _, err := db.SavePlaybackProgress(ctx, "Alice", "New Web", cursor); !errors.Is(err, ErrQueuePosition) {
		t.Fatalf("accepted position outside the queue: %v", err)
	}
	cursor.Index = 2
	progress, _, err := db.SavePlaybackProgress(ctx, "Alice", "New Web", cursor)
	if err != nil || progress.Index != 2 || progress.PositionMs != 1985 || progress.Revision != 8 {
		t.Fatalf("progress was not clamped and stored: %+v (%v)", progress, err)
	}
	_, current, err := db.SavePlaybackProgress(ctx, "Alice", "Old Android", cursor)
	if !errors.Is(err, ErrConflict) || current.Revision != 8 || !reflect.DeepEqual(current.Tracks, original.Tracks) {
		t.Fatalf("stale update did not return the full queue: %+v (%v)", current, err)
	}
	fromSecondDevice, changed, err := db.PlaybackIfChanged(ctx, "Alice", original.Revision)
	if err != nil || !changed || !reflect.DeepEqual(current, fromSecondDevice) {
		t.Fatalf("second device could not read current playback: %+v (%v, %v)", fromSecondDevice, changed, err)
	}
}

func TestDeletingTrackUpdatesQueuesAndPreservesCurrentPosition(t *testing.T) {
	ctx := t.Context()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "catalog.sqlite"), make([]byte, 32), "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	original := model.Playback{
		Index: 1, PositionMs: 200, Repeat: "off",
		Tracks: []model.Track{{ID: "deleted"}, {ID: "current", DurationMs: 400}, {ID: "deleted"}},
	}
	if _, err := db.SavePlayback(ctx, "owner", "device", original); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteTrack(ctx, "deleted"); err != nil {
		t.Fatal(err)
	}
	state, err := db.Playback(ctx, "owner")
	if err != nil || len(state.Tracks) != 1 || state.Tracks[0].ID != "current" ||
		state.Index != 0 || state.PositionMs != 200 || state.Revision != 2 {
		t.Fatalf("unexpected pruned state: %+v (%v)", state, err)
	}
	if err := db.DeleteTrack(ctx, "current"); err != nil {
		t.Fatal(err)
	}
	state, err = db.Playback(ctx, "owner")
	if err != nil || state.Tracks == nil || len(state.Tracks) != 0 || state.Index != -1 || state.PositionMs != 0 {
		t.Fatalf("unexpected empty state: %+v (%v)", state, err)
	}
	original.Revision = state.Revision
	state, err = db.SavePlayback(ctx, "owner", "offline device", original)
	if err != nil || len(state.Tracks) != 0 || state.Index != -1 || state.PositionMs != 0 {
		t.Fatalf("stale device restored deleted tracks: %+v (%v)", state, err)
	}
}
