package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"roomtone/internal/model"
)

func openTest(t *testing.T) (*Store, string, []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.sqlite")
	key := bytes.Repeat([]byte{37}, 32)
	db, err := Open(t.Context(), path, key, "Alice")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, path, key
}

func TestSessionLifecycleAndLastAdmin(t *testing.T) {
	db, path, key := openTest(t)
	ctx := t.Context()
	password := "a test passphrase that must not occur in SQLite"
	token, err := db.CreateSession(ctx, "alice", password, "Test browser", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := db.Authenticate(ctx, token)
	if err != nil || identity.User.Name != "Alice" || identity.Password != password || !identity.Session.Current {
		t.Fatalf("authenticate test session: error=%v", err)
	}
	for _, file := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(password)) || bytes.Contains(data, []byte(token)) {
			t.Fatal("SQLite contains unencrypted login or session credentials")
		}
	}
	disabled := false
	if _, err := db.UpdateUser(ctx, "Alice", nil, &disabled); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("last admin status: %v", err)
	}
	if err := db.AddUser(ctx, model.User{Name: "Bob", Role: "admin", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpdateUser(ctx, "Alice", nil, &disabled); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Authenticate(ctx, token); !errors.Is(err, AccountDisabled) {
		t.Fatalf("disabled account had a live session: %v", err)
	}
	if _, err := db.CreateSession(ctx, "Alice", password, "Test app", time.Hour); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled account could open a new session: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	other, err := Open(ctx, path, bytes.Repeat([]byte{38}, 32), "")
	if err == nil {
		other.Close()
		t.Fatal("accepted an unrelated session key")
	}
	reopened, err := Open(ctx, path, key, "Someone else")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, err := reopened.User(ctx, "Someone else"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("bootstrapped a second account: %v", err)
	}
}

func TestExpiredAndRevokedSessions(t *testing.T) {
	db, _, _ := openTest(t)
	ctx := t.Context()
	token, err := db.CreateSession(ctx, "Alice", "fixture", "Test app", -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Authenticate(ctx, token); !errors.Is(err, SessionExpired) {
		t.Fatalf("expired session authenticated: %v", err)
	}
	expired := token
	token, err = db.CreateSession(ctx, "Alice", "fixture", "Test app", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Authenticate(ctx, expired); !errors.Is(err, SessionExpired) {
		t.Fatalf("expired session reason was lost after a new login: %v", err)
	}
	identity, err := db.Authenticate(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Revoke(ctx, "unrelated", identity.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Authenticate(ctx, token); err != nil {
		t.Fatalf("unrelated user revoked a session: %v", err)
	}
	if err := db.Revoke(ctx, identity.User.Name, identity.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Authenticate(ctx, token); !errors.Is(err, SessionRevoked) {
		t.Fatalf("revoked session authenticated: %v", err)
	}
}

func TestPlaybackRevisionConcurrentUpdates(t *testing.T) {
	db, _, _ := openTest(t)
	ctx := t.Context()
	original, err := db.Playback(ctx, "Alice")
	if err != nil || original.Revision != 0 || original.Index != -1 || original.Tracks == nil {
		t.Fatalf("initial queue: %+v (%v)", original, err)
	}
	var work sync.WaitGroup
	results := make(chan error, 2)
	for _, id := range []string{"a", "b"} {
		work.Go(func() {
			input := model.EmptyPlayback()
			input.Index = 0
			input.Tracks = []model.Track{{ID: id, Title: id}}
			response, err := db.SavePlayback(context.WithoutCancel(ctx), "Alice", id, input)
			if response.Revision != 1 || len(response.Tracks) != 1 || response.Device != response.Tracks[0].ID {
				t.Errorf("unexpected playback result: %+v (%v)", response, err)
			}
			results <- err
		})
	}
	work.Wait()
	close(results)
	var success, conflict int
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrConflict):
			conflict++
		default:
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("revision race: success=%d, conflict=%d", success, conflict)
	}
}

func TestListenIdempotenceAndUTCStats(t *testing.T) {
	db, _, _ := openTest(t)
	now := time.Date(2026, 11, 23, 1, 2, 3, 0, time.UTC)
	track := model.Track{ID: "track", Title: "Song", ArtistID: "artist", Artist: "Artist"}
	event := model.Listen{PlayID: "play", Track: track, ListenedMs: 6000, PlayedAt: now.Add(-2 * time.Hour).UnixMilli()}
	ctx := t.Context()
	if first, err := db.Record(ctx, "Alice", event); err != nil || !first {
		t.Fatalf("initial play: first=%v err=%v", first, err)
	}
	event.ListenedMs = 9999
	if first, err := db.Record(ctx, "Alice", event); err != nil || first {
		t.Fatalf("retry: first=%v err=%v", first, err)
	}
	event.ListenedMs = 8000
	if _, err := db.Record(ctx, "Alice", event); err != nil {
		t.Fatal(err)
	}
	event.Track.ID = "wrong"
	if _, err := db.Record(ctx, "Alice", event); !errors.Is(err, ErrConflict) {
		t.Fatalf("play id reused for another track: %v", err)
	}
	stats, err := db.Stats(ctx, "Alice", 2, now)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Plays != 1 || stats.ListenedMs != 9999 || stats.TrackCount != 1 ||
		stats.Daily[0].Date != "2026-11-22" || stats.Daily[0].Plays != 1 || stats.Daily[1].Plays != 0 ||
		stats.TopArtists[0].ID != "artist" || stats.TopTracks[0].Track.ID != "track" {
		t.Fatalf("unexpected listening stats: %+v", stats)
	}
}

func TestPairingRequiresActiveParent(t *testing.T) {
	for _, change := range []string{"expired", "disabled"} {
		t.Run(change, func(t *testing.T) {
			db, _, _ := openTest(t)
			ctx := t.Context()
			if err := db.AddUser(ctx, model.User{Name: "Listener", Role: "listener", Enabled: true}); err != nil {
				t.Fatal(err)
			}
			token, err := db.CreateBrowserSession(ctx, "Listener", "test", "browser", time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			parent, err := db.Authenticate(ctx, token)
			if err != nil {
				t.Fatal(err)
			}
			if change == "expired" {
				_, err = db.db.Exec("UPDATE sessions SET expires_at=0 WHERE id=?", parent.Session.ID)
			} else {
				disabled := false
				_, err = db.UpdateUser(ctx, "Listener", nil, &disabled)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.CreatePairedSession(ctx, parent.Session.ID, "phone", time.Hour); !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("unavailable parent: %v", err)
			}
		})
	}
}

func TestRejectsFutureSchemaWithoutDowngrading(t *testing.T) {
	db, path, key := openTest(t)
	ctx := t.Context()
	if _, err := db.db.ExecContext(ctx, `PRAGMA user_version=99999;
		CREATE TABLE future_data (value TEXT);
		INSERT INTO future_data VALUES ('preserved')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if reopened, err := Open(ctx, path, key, "Alice"); err == nil {
		reopened.Close()
		t.Fatal("opened an unsupported schema")
	} else if err.Error() != "database schema is newer than this server" {
		t.Fatal(err)
	}

	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var version int
	var value string
	if err := raw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := raw.QueryRowContext(ctx, "SELECT value FROM future_data").Scan(&value); err != nil {
		t.Fatal(err)
	}
	if version != 99999 || value != "preserved" {
		t.Fatalf("future database changed: version %d, value %q", version, value)
	}
}
