package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

func (s *Server) applyTrackOverrides(ctx context.Context, tracks []model.Track) error {
	if len(tracks) == 0 {
		return nil
	}
	overrides, err := s.db.TrackOverrides(ctx)
	if err != nil {
		return err
	}
	applyTrackOverrides(tracks, overrides)
	return nil
}

func applyTrackOverrides(tracks []model.Track, overrides map[string]model.TrackOverride) {
	for index := range tracks {
		if override, ok := overrides[tracks[index].ID]; ok {
			override.Apply(&tracks[index])
		}
	}
}

func (s *Server) trackCatalog(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	offset, limit, ok := pagination(w, r, 48)
	if !ok {
		return
	}
	mode := r.URL.Query().Get("sort")
	switch mode {
	case "", "title", "artist", "album", "year":
	default:
		invalid(w, "This track sort order is invalid.")
		return
	}
	genre := strings.TrimSpace(r.URL.Query().Get("genre"))
	year, err := queryNumber(r, "year", 0, 1, 9999)
	if err != nil || (genre != "" && !cleanLabel(genre, 100)) {
		invalid(w, "Select a valid genre and year.")
		return
	}
	tracks, err := s.catalogTracks(r.Context(), identity)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if err := s.applyTrackOverrides(r.Context(), tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	genres := make(map[string]struct{})
	years := make(map[int]struct{})
	filtered := tracks[:0]
	for _, track := range tracks {
		tags := track.Genres
		if len(tags) == 0 && track.Genre != "" {
			tags = []string{track.Genre}
		}
		matchesGenre := genre == ""
		for _, tag := range tags {
			genres[tag] = struct{}{}
			matchesGenre = matchesGenre || strings.EqualFold(genre, tag)
		}
		if track.Year > 0 {
			years[track.Year] = struct{}{}
		}
		if matchesGenre && (year == 0 || track.Year == year) {
			filtered = append(filtered, track)
		}
	}
	sortTracks(filtered, mode)
	genreList := slices.SortedFunc(maps.Keys(genres), func(a, b string) int {
		if result := strings.Compare(strings.ToLower(a), strings.ToLower(b)); result != 0 {
			return result
		}
		return strings.Compare(a, b)
	})
	yearList := slices.Sorted(maps.Keys(years))
	slices.Reverse(yearList)
	if genreList == nil {
		genreList = []string{}
	}
	if yearList == nil {
		yearList = []int{}
	}
	respond(w, http.StatusOK, model.CatalogPage{
		Page:    slicePage(filtered, offset, limit),
		Filters: model.CatalogFilters{Genres: genreList, Years: yearList},
	})
}

// playSelection resolves a whole collection from the caller's visible libraries in one snapshot.
func (s *Server) playSelection(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	artist := r.URL.Query().Get("artistId")
	if artist != "" && !identifier.MatchString(artist) {
		invalid(w, "Select a valid artist.")
		return
	}
	tracks, err := s.catalogTracks(r.Context(), identity)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if err := s.applyTrackOverrides(r.Context(), tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	if artist != "" {
		tracks = slices.DeleteFunc(tracks, func(track model.Track) bool { return !track.HasArtist(artist) })
	}
	sortTracks(tracks, "title")
	if tracks == nil {
		tracks = []model.Track{}
	}
	respond(w, http.StatusOK, tracks)
}

func sortTracks(tracks []model.Track, mode string) {
	slices.SortFunc(tracks, func(a, b model.Track) int {
		compare := func(aLabel, bLabel string) int {
			return strings.Compare(strings.ToLower(aLabel), strings.ToLower(bLabel))
		}
		switch mode {
		case "artist":
			if result := compare(a.Artist, b.Artist); result != 0 {
				return result
			}
		case "album":
			if result := compare(a.Album, b.Album); result != 0 {
				return result
			}
		case "year":
			if a.Year != b.Year {
				return b.Year - a.Year
			}
		}
		if result := compare(a.Title, b.Title); result != 0 {
			return result
		}
		return strings.Compare(a.ID, b.ID)
	})
}

func slicePage[T any](items []T, offset, limit int) model.Page[T] {
	start := min(offset, len(items))
	end := min(start+limit, len(items))
	return model.Page[T]{Items: items[start:end], HasMore: end < len(items)}
}

func duplicateGroups(tracks []model.Track) []model.DuplicateGroup {
	type signature struct {
		artist string
		title  string
	}
	normalize := func(value string) string { return strings.ToLower(strings.Join(strings.Fields(value), " ")) }
	slices.SortFunc(tracks, func(a, b model.Track) int {
		if result := strings.Compare(a.Album, b.Album); result != 0 {
			return result
		}
		return strings.Compare(a.ID, b.ID)
	})
	byTag := make(map[signature][]model.Track)
	signatures := make([]signature, 0)
	for _, track := range tracks {
		key := signature{artist: normalize(track.Artist), title: normalize(track.Title)}
		if key.artist == "" || key.title == "" || track.DurationMs <= 0 {
			continue
		}
		if _, exists := byTag[key]; !exists {
			signatures = append(signatures, key)
		}
		byTag[key] = append(byTag[key], track)
	}
	slices.SortFunc(signatures, func(a, b signature) int {
		if result := strings.Compare(a.artist, b.artist); result != 0 {
			return result
		}
		return strings.Compare(a.title, b.title)
	})
	groups := make([]model.DuplicateGroup, 0)
	for _, key := range signatures {
		matches := byTag[key]
		slices.SortStableFunc(matches, func(a, b model.Track) int { return int(a.DurationMs - b.DurationMs) })
		for len(matches) > 1 {
			end := 1
			for end < len(matches) && matches[end].DurationMs-matches[0].DurationMs <= 2000 {
				end++
			}
			if end > 1 {
				groups = append(groups, model.DuplicateGroup{Tracks: matches[:end]})
			}
			matches = matches[end:]
		}
	}
	return groups
}

func (s *Server) duplicates(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	offset, limit, ok := pagination(w, r, 32)
	if !ok {
		return
	}
	tracks, err := s.catalogTracks(r.Context(), identity)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if err := s.applyTrackOverrides(r.Context(), tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, slicePage(duplicateGroups(tracks), offset, limit))
}

func (s *Server) editTrackMetadata(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.engine.Track(r.Context(), credentials(identity), id); err != nil {
		s.upstream(w, r, err)
		return
	}
	if r.Method == http.MethodDelete {
		if err := s.db.RemoveTrackOverride(r.Context(), id, false); err != nil {
			s.failed(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var input model.TrackMetadata
	if !body(w, r, &input, 8192) {
		return
	}
	for i, value := range []*string{input.Title, input.Artist, input.Album, input.Genre} {
		if value == nil {
			continue
		}
		*value = strings.TrimSpace(*value)
		if (i != 3 || *value != "") && !cleanLabel(*value, 240) {
			invalid(w, "Enter valid titles, artist and genre.")
			return
		}
	}
	if input.Year != nil && (*input.Year < 0 || *input.Year > 9999) {
		invalid(w, "Enter a valid year.")
		return
	}
	if input == (model.TrackMetadata{}) {
		invalid(w, "Enter at least one metadata correction.")
		return
	}
	if err := s.db.SaveTrackMetadata(r.Context(), id, input); err != nil {
		s.failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

const artworkLimit = 5 << 20

func (s *Server) editTrackArtwork(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.engine.Track(r.Context(), credentials(identity), id); err != nil {
		s.upstream(w, r, err)
		return
	}
	if r.Method == http.MethodDelete {
		if err := s.db.RemoveTrackOverride(r.Context(), id, true); err != nil {
			s.failed(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, artworkLimit)
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			problem(w, http.StatusRequestEntityTooLarge, "artwork_too_large", "Select an image up to 5 MB.")
		} else {
			invalid(w, "Roomtone could not read this image.")
		}
		return
	}
	settings, mediaType, err := artworkConfig(payload)
	if err != nil || settings.Width > 4096 ||
		settings.Height > 4096 || settings.Width <= 0 || settings.Height <= 0 {
		problem(w, http.StatusUnprocessableEntity, "artwork_invalid", "Select a PNG or JPEG image up to 4096 pixels per side.")
		return
	}
	if _, _, err := image.Decode(bytes.NewReader(payload)); err != nil {
		problem(w, http.StatusUnprocessableEntity, "artwork_invalid", "This image could not be decoded.")
		return
	}
	digest := sha256.Sum256(append([]byte(id+"\x00"), payload...))
	artworkID := fmt.Sprintf("rtcover-%x", digest)
	if err := s.db.SaveTrackArtwork(r.Context(), id, artworkID, mediaType, payload); err != nil {
		s.failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) recentlyImportedTracks(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	offset, limit, ok := pagination(w, r, 48)
	if !ok {
		return
	}
	ids, err := s.db.ImportedTrackIDs(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return
	}
	recent := make([]model.Track, 0, len(ids))
	if len(ids) != 0 {
		// Navidrome decides which libraries the current account has permission to browse.
		tracks, err := s.catalogTracks(r.Context(), identity)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		byID := make(map[string]model.Track, len(tracks))
		for _, track := range tracks {
			byID[track.ID] = track
		}
		for _, id := range ids {
			if track, ok := byID[id]; ok {
				recent = append(recent, track)
			}
		}
		if err := s.applyTrackOverrides(r.Context(), recent); err != nil {
			s.failed(w, r, err)
			return
		}
	}
	respond(w, http.StatusOK, slicePage(recent, offset, limit))
}
