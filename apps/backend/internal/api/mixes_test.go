package api

import (
	"fmt"
	"slices"
	"testing"

	"roomtone/internal/model"
)

func TestRadioPersonalizationAndDiscovery(t *testing.T) {
	var catalog []model.Track
	for i := range 80 {
		artist := fmt.Sprintf("artist-%d", i%8)
		catalog = append(catalog, model.Track{ID: fmt.Sprint(i), Artist: artist, Genre: artist})
	}
	history := []model.Listen{{Track: catalog[0]}, {Track: catalog[8]}, {Track: catalog[16]}}
	excluded := map[string]bool{"8": true, "16": true}
	var preferred, neutral int
	for n := range 80 {
		seed := fmt.Sprint(n)
		for _, track := range personalRanking(catalog, history, seed, excluded, 18) {
			if excluded[track.ID] {
				t.Fatal("radio repeated a recently queued track")
			}
			if track.Artist == catalog[0].Artist {
				preferred++
			}
		}
		for _, track := range personalRanking(catalog, nil, seed, excluded, 18) {
			if track.Artist == catalog[0].Artist {
				neutral++
			}
		}
	}
	if preferred <= neutral {
		t.Fatalf("history must influence selection: preferred %d neutral %d", preferred, neutral)
	}
	first := personalRanking(catalog, history, "account/day", nil, 30)
	daily := personalRanking(catalog, history, "account/day", nil, 30)
	other := personalRanking(catalog, history, "other/day", nil, 30)
	byID := func(a, b model.Track) bool { return a.ID == b.ID }
	if len(daily) != 30 || !slices.EqualFunc(first, daily, byID) || slices.EqualFunc(daily, other, byID) {
		t.Fatal("unexpected daily ordering")
	}
}

func TestRadioFollowsAudioAcrossBatchBoundary(t *testing.T) {
	// All tags match; only the acoustic measurements can distinguish these groups.
	var catalog []model.Track
	profiles := map[string]soundProfile{}
	for i := range 24 {
		id := fmt.Sprint(i)
		level := -10.0
		if i%2 == 0 {
			level = -40
		}
		catalog = append(catalog, model.Track{ID: id, Genre: "Rock"})
		profiles[id] = soundProfile{loudness: level, measured: true}
	}
	excluded := map[string]bool{"0": true, "2": true}
	first := radioSequence(catalog, nil, profiles, "session", "2", excluded, 4)
	if len(first) != 4 {
		t.Fatal(first)
	}
	for _, track := range first {
		if excluded[track.ID] || profiles[track.ID].loudness != -40 {
			t.Fatal("unexpected radio transition", track.ID)
		}
		excluded[track.ID] = true
	}
	second := radioSequence(catalog, nil, profiles, "next", first[3].ID, excluded, 4)
	if len(second) != 4 {
		t.Fatal(second)
	}
	for _, track := range second {
		if excluded[track.ID] || profiles[track.ID].loudness != -40 {
			t.Fatal("wrong continuation", track.ID)
		}
		excluded[track.ID] = true
	}
}

func TestRadioUsesGenreWithoutMeasurementsAndCyclesSmallLibraries(t *testing.T) {
	catalog := []model.Track{{ID: "a", Genres: []string{"Noise", "Ambient"}}, {ID: "b", Genre: "ambient"}, {ID: "c", Genre: "Soul"}}
	history := []model.Listen{{Track: model.Track{ID: "unavailable"}}, {Track: catalog[0]}}
	batch := radioSequence(catalog, history, nil, "start", "", nil, 2)
	if len(batch) != 2 || batch[0].ID != "b" {
		t.Fatal("expected similar genre from recent history", batch)
	}
	full := map[string]bool{"a": true, "b": true, "c": true}
	batch = radioSequence(catalog, nil, nil, "refill", "a", full, 18)
	if len(batch) != 2 || batch[0].ID != "b" || batch[1].ID != "c" {
		t.Fatal("failed to refill", batch)
	}
	for _, last := range []string{"", "a", "deleted"} {
		batch = radioSequence(catalog[:1], nil, nil, "single", last, full, 18)
		if len(batch) != 1 || batch[0].ID != "a" {
			t.Fatal("single track", batch)
		}
	}
	if batch = radioSequence(nil, nil, nil, "empty", "", nil, 18); len(batch) != 0 || batch == nil {
		t.Fatal("empty catalog", batch)
	}
}
