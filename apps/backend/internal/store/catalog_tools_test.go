package store

import (
	"path/filepath"
	"testing"

	"roomtone/internal/model"
)

func TestProviderCreditsAndPreviouslySavedMetadataRoundTrip(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	db, err := Open(ctx, path, make([]byte, 32), "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	if _, err := db.db.ExecContext(ctx, `INSERT INTO catalog_metadata(kind,id,payload) VALUES('track','legacy',?)`,
		`{"id":"94708d7b-bf07-4c94-8b5a-4ebbaba31b5f","resource":"recording","title":"Saved title"}`); err != nil {
		t.Fatal(err)
	}
	metadata := model.SourceMetadata{Provider: "test-provider", Resource: "track", ID: "101", Title: "Provider title", Artist: "Кино",
		Genre: "Rock", ImageURL: "https://artwork.example.test/images/cover/a.jpg",
		Contributors: []model.ArtistCredit{{ID: "11", Name: "Кино"}, {ID: "12", Name: "ТРАВМА"}}}
	if err := db.SaveCatalogMetadata(ctx, "track", "song", metadata); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveCatalogMetadata(ctx, "artist", "featured", model.SourceMetadata{
		Provider: "test-provider", Resource: "artist", ID: "12", Title: "ТРАВМА",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, path, make([]byte, 32), "owner")
	if err != nil {
		t.Fatal(err)
	}
	overrides, err := db.TrackOverrides(ctx)
	if err != nil {
		t.Fatal(err)
	}
	original := model.Track{Title: "Original", Artist: "Кино", ArtistID: "primary",
		Artists: []model.ArtistCredit{{ID: "primary", Name: "Кино"}}}
	tracks := original
	overrides["song"].Apply(&tracks)
	if tracks.Title != "Provider title" || tracks.Artist != "Кино, ТРАВМА" || !tracks.HasArtist("featured") || !tracks.HasArtist("primary") {
		t.Fatalf("applied Provider metadata: %+v", tracks)
	}
	if tracks.ArtworkURL != metadata.ImageURL || tracks.Genre != "Rock" || len(tracks.DisplayArtists) != 2 ||
		tracks.DisplayArtists[0].ID != "primary" || tracks.DisplayArtists[1].ID != "featured" {
		t.Fatalf("display fields: %+v", tracks)
	}
	if err := db.SaveTrackArtwork(ctx, "song", "rtcover-handpicked", "image/png", []byte("cover")); err != nil {
		t.Fatal(err)
	}
	manualGenre := "Other genre"
	if err := db.SaveTrackMetadata(ctx, "song", model.TrackMetadata{Genre: &manualGenre}); err != nil {
		t.Fatal(err)
	}
	overrides, err = db.TrackOverrides(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tracks = original
	overrides["song"].Apply(&tracks)
	if tracks.ArtworkID != "rtcover-handpicked" || tracks.ArtworkURL != "" || tracks.Genre != manualGenre {
		t.Fatalf("manual overrides: %+v", tracks)
	}
	var legacy model.Track
	overrides["legacy"].Apply(&legacy)
	if legacy.Title != "Saved title" || legacy.SourceMetadata == nil || legacy.SourceMetadata.Provider != "" {
		t.Fatalf("previously saved metadata: %+v", legacy)
	}
	if err := db.RemoveCatalogMetadata(ctx, "track", "song"); err != nil {
		t.Fatal(err)
	}
	if entries, err := db.TrackOverrides(ctx); err != nil || entries["song"].Source != nil {
		t.Fatalf("remove Provider metadata: %v", err)
	}
}
