package api

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

type mixCandidate struct {
	t     model.Track
	score float64
}

func tasteRanking(tracks []model.Track, history []model.Listen, salt string, exclude map[string]bool) []mixCandidate {
	artists, genres, played := map[string]float64{}, map[string]float64{}, map[string]float64{}
	learn := func(t model.Track, w float64) {
		artists[strings.ToLower(t.Artist)] += w
		for _, g := range trackGenres(t) {
			genres[strings.ToLower(g)] += w
		}
	}
	for i, h := range history {
		w := 1 / math.Sqrt(float64(i+1))
		learn(h.Track, w)
		played[h.Track.ID] += w
	}
	for _, t := range tracks {
		if t.Favorite {
			learn(t, 1.5)
		}
	}
	ranked := make([]mixCandidate, 0, len(tracks))
	for _, t := range tracks {
		if exclude[t.ID] {
			continue
		}
		h := sha256.Sum256([]byte(salt + "\x00" + t.ID))
		random := float64(binary.BigEndian.Uint64(h[:8])>>11) / float64(uint64(1)<<53)
		taste := 0.0
		if t.Artist != "" {
			taste += math.Log1p(artists[strings.ToLower(t.Artist)])
		}
		for _, g := range trackGenres(t) {
			taste += 0.5 * math.Log1p(genres[strings.ToLower(g)])
		}
		if t.Favorite {
			taste += 1
		}
		// Weighted sampling leaves room for discovery, even in a large collection.
		score := -math.Log(math.Max(random, 1e-12)) / (1 + taste) / (1 + 0.2*math.Min(played[t.ID], 2))
		ranked = append(ranked, mixCandidate{t, score})
	}
	slices.SortFunc(ranked, func(a, b mixCandidate) int {
		if n := cmp.Compare(a.score, b.score); n != 0 {
			return n
		}
		return cmp.Compare(a.t.ID, b.t.ID)
	})
	return ranked
}

func personalRanking(tracks []model.Track, history []model.Listen, salt string, exclude map[string]bool, limit int) []model.Track {
	ranked := tasteRanking(tracks, history, salt, exclude)
	result := make([]model.Track, 0, min(len(ranked), limit))
	for len(ranked) > 0 && len(result) < limit {
		at := 0
		if len(result) > 0 {
			if ranked[0].t.Artist == result[len(result)-1].Artist {
				for j := 1; j < min(16, len(ranked)); j++ {
					if ranked[j].t.Artist != ranked[0].t.Artist {
						at = j
						break
					}
				}
			}
		}
		result = append(result, ranked[at].t)
		ranked = slices.Delete(ranked, at, at+1)
	}
	return result
}

func trackGenres(t model.Track) []string {
	if len(t.Genres) > 0 {
		return t.Genres
	}
	if t.Genre != "" {
		return []string{t.Genre}
	}
	return nil
}

func (s *Server) personalMix(w http.ResponseWriter, r *http.Request, i store.Identity) {
	kind := r.PathValue("kind")
	if kind != "flow" && kind != "daily" {
		problem(w, 404, "not_found", "Unknown mix.")
		return
	}
	ctx := r.Context()
	lastTrack := ""
	excluded := map[string]bool{}
	if v := r.URL.Query().Get("exclude"); v != "" {
		ids := strings.Split(v, ",")
		if len(ids) > 100 || !validTracks(ids) {
			invalid(w, "Invalid recent tracks.")
			return
		}
		lastTrack = ids[len(ids)-1]
		for _, id := range ids {
			excluded[id] = true
		}
	}
	tracks, err := s.catalogTracks(ctx, i)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if err = s.applyTrackOverrides(ctx, tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	history, err := s.db.History(ctx, i.User.Name, 0, 100)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	day := time.Now().UTC().Format(time.DateOnly)
	seed := i.User.Name + "/" + day
	if kind == "flow" {
		seed = i.User.Name + "/" + time.Now().UTC().Format(time.RFC3339Nano)
		profiles, err := s.soundProfiles(ctx, tracks)
		if err != nil {
			s.failed(w, r, err)
			return
		}
		items := radioSequence(tracks, history.Items, profiles, seed, lastTrack, excluded, 18)
		respond(w, 200, items)
		return
	}
	items := personalRanking(tracks, history.Items, seed, nil, 30)
	ids := make([]string, len(items))
	for j, t := range items {
		ids[j] = t.ID
	}
	ids, err = s.db.DailyMix(ctx, i.User.Name, day, ids)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	visible := map[string]model.Track{}
	for _, t := range tracks {
		visible[t.ID] = t
	}
	items = make([]model.Track, 0, len(ids))
	for _, id := range ids {
		if t, ok := visible[id]; ok {
			items = append(items, t)
		}
	}
	respond(w, 200, items)
}
