package api

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strings"

	"roomtone/internal/audio"
	"roomtone/internal/model"
	"roomtone/internal/store"
)

type soundProfile struct {
	brightness, motion, loudness float64
	measured                     bool
}

func profile(a audio.Analysis) soundProfile {
	level, ok := a.Integrated()
	return soundProfile{math.Log1p(100 * a.Brightness), math.Log1p(a.Motion), level, ok}
}

func (s *Server) soundProfiles(ctx context.Context, tracks []model.Track) (map[string]soundProfile, error) {
	measurements, err := s.db.Measurements(ctx, tracks)
	if err != nil {
		return nil, err
	}
	profiles := make(map[string]soundProfile, len(measurements))
	for id, a := range measurements {
		profiles[id] = profile(a)
	}
	return profiles, nil
}

func sharedGenre(a, b model.Track) bool {
	for _, g := range trackGenres(a) {
		for _, other := range trackGenres(b) {
			if g != "" && strings.EqualFold(g, other) {
				return true
			}
		}
	}
	return false
}

func affinity(a, b model.Track, profiles map[string]soundProfile) float64 {
	var score float64
	if (a.ArtistID != "" && a.ArtistID == b.ArtistID) || (a.Artist != "" && strings.EqualFold(a.Artist, b.Artist)) {
		score += 0.24
	}
	if sharedGenre(a, b) {
		score += 0.36
	}
	if a.AlbumID != "" && a.AlbumID == b.AlbumID {
		score += 0.10
	}
	if a.Year > 0 && b.Year > 0 {
		score += 0.10 * math.Exp(-math.Abs(float64(a.Year-b.Year))/12)
	}
	if a.DurationMs > 0 && b.DurationMs > 0 {
		score += 0.20 * math.Exp(-math.Abs(math.Log(float64(a.DurationMs)/float64(b.DurationMs))))
	}
	x, y := profiles[a.ID], profiles[b.ID]
	if x.measured && y.measured {
		distance := math.Abs(x.brightness-y.brightness) + 1.2*math.Abs(x.motion-y.motion) + math.Abs(x.loudness-y.loudness)/16
		score = 0.35*score + 0.65*math.Exp(-distance)
	}
	return score
}

func (s *Server) similarTracks(w http.ResponseWriter, r *http.Request, i store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tracks, err := s.catalogTracks(r.Context(), i)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if err := s.applyTrackOverrides(r.Context(), tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	pos := slices.IndexFunc(tracks, func(t model.Track) bool { return t.ID == id })
	if pos < 0 {
		problem(w, 404, "not_found", "Track not found.")
		return
	}
	seed := tracks[pos]
	profiles, err := s.soundProfiles(r.Context(), tracks)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	result := make([]model.Track, 0, 25)
	pool := slices.Delete(tracks, pos, pos+1)
	prev := seed
	seen := map[string]bool{id: true}
	for len(pool) > 0 && len(result) < 25 {
		best := -1
		var high float64
		for index, t := range pool {
			if seen[t.ID] {
				continue
			}
			score := 0.6*affinity(seed, t, profiles) + 0.4*affinity(prev, t, profiles)
			if best < 0 || score > high || (score == high && t.ID < pool[best].ID) {
				best, high = index, score
			}
		}
		if best < 0 {
			break
		}
		prev = pool[best]
		seen[prev.ID] = true
		result = append(result, prev)
		pool = slices.Delete(pool, best, best+1)
	}
	respond(w, 200, result)
}
