package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"roomtone/internal/config"
	"roomtone/internal/model"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

type testAlbumMetadata struct{ metadataProvider }

func (testAlbumMetadata) AlbumTracks(_ context.Context, id string) ([]model.SourceMetadata, error) {
	if id != "10" {
		return nil, fmt.Errorf("unexpected release %s", id)
	}
	return []model.SourceMetadata{
		{ID: "11", Title: "One More Time", ISRC: "GBDUW0000053", TrackNumber: 1, DiscNumber: 1},
		{ID: "12", Title: "Other", TrackNumber: 2, DiscNumber: 1, DurationMs: 2000},
		{ID: "13", Title: "Other", TrackNumber: 2, DiscNumber: 1, DurationMs: 2000},
	}, nil
}

func (testAlbumMetadata) Lookup(_ context.Context, kind, id string) (model.SourceMetadata, error) {
	if kind != "track" || id != "11" {
		return model.SourceMetadata{}, fmt.Errorf("unexpected lookup %s/%s", kind, id)
	}
	return model.SourceMetadata{ID: id, Provider: "test-provider", Resource: kind, Title: "One More Time",
		Album: "Other edition", Genre: "Electronic", ISRC: "GBDUW0000053"}, nil
}

func TestAlbumMetadataJobAppliesReleaseAndLeavesAmbiguousAndSavedTracks(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMusicFolders.view"):
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","musicFolders":{"musicFolder":[{"id":1}]}}}`)
		case strings.HasSuffix(r.URL.Path, "/search3.view"):
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[
				{"id":"exact","title":"One More Time","albumId":"discovery","isrc":["GBDUW0000053"]},
				{"id":"ambiguous","title":"Other","albumId":"discovery","track":2,"discNumber":1,"duration":2},
				{"id":"saved","title":"Existing","albumId":"discovery"},
				{"id":"outside","title":"One More Time","albumId":"another","isrc":["GBDUW0000053"]}
			]}}}`)
		default:
			t.Errorf("unexpected Navidrome path %s", r.URL)
		}
	}))
	defer engine.Close()
	base, err := url.Parse(engine.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "catalog.sqlite"), make([]byte, 32), "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SaveCatalogMetadata(ctx, "track", "saved", model.SourceMetadata{ID: "20", Title: "Existing selection"}); err != nil {
		t.Fatal(err)
	}
	s := Server{db: db, engine: navidrome.New(base), metadata: testAlbumMetadata{}, config: config.Config{Metadata: config.Metadata{ID: "test-provider"}}}
	job := metadataJob{metadataJobInput: metadataJobInput{Scope: "albumTracks", AlbumID: "discovery"}}
	identity := store.Identity{User: model.User{Name: "owner", Role: "admin"}}
	release := model.SourceMetadata{Provider: "test-provider", ID: "10", Title: "Discovery", Date: "2001-03-07"}
	checkpoint := metadataCheckpoint{Job: job, Owner: "owner", Provider: "test-provider", Release: release}
	data, err := json.Marshal(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveMetadataPlan(ctx, data, nil); err != nil {
		t.Fatal(err)
	}
	s.metadataJobs.current = &checkpoint
	if err := s.fillMetadataJob(ctx, checkpoint, identity, nil); err != nil {
		t.Fatal(err)
	}
	job = *s.metadataJobs.snapshot()
	if job.Total != 3 || job.Updated != 1 || job.Existing != 1 || job.Ambiguous != 1 || len(job.Issues) != 1 {
		t.Fatalf("unexpected report: %+v", job)
	}
	saved, err := db.CatalogMetadata(ctx, "track")
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || saved["saved"].Title != "Existing selection" || saved["exact"].Album != "Discovery" ||
		saved["exact"].TrackNumber != 1 || saved["exact"].Date != release.Date {
		t.Fatalf("unexpected saved metadata: %+v", saved)
	}
}

func TestMetadataMatchesKeepDifferentTracksAndReleasesSeparate(t *testing.T) {
	local := model.Track{Title: "One More Time", Artist: "Daft Punk", Album: "Discovery", DurationMs: 320000}
	exact := model.SourceMetadata{ID: "11", Title: local.Title, Artist: local.Artist, Album: local.Album, DurationMs: 319000}
	if !trackMetadataMatch(local, exact, false) {
		t.Fatal("same song and release failed to match")
	}
	live := exact
	live.Title += " (Live)"
	if trackMetadataMatch(local, live, false) {
		t.Fatal("matched a live version")
	}
	other := exact
	other.Album = "Greatest Hits"
	if trackMetadataMatch(local, other, false) {
		t.Fatal("matched a different release")
	}
	local.ISRCs = []string{"GBDUW0000053"}
	exact.ISRC = "GBDUW0000054"
	if trackMetadataMatch(local, exact, true) {
		t.Fatal("matched a conflicting recording code")
	}
}
