package api

import (
	"slices"

	"roomtone/internal/model"
)

// The last queued track anchors a continuation. A new station can also start
// from recent listening, or use the taste ranking for a cold start.
func radioSequence(tracks []model.Track, history []model.Listen, profiles map[string]soundProfile, salt, last string, excluded map[string]bool, limit int) []model.Track {
	result := make([]model.Track, 0, min(limit, len(tracks)))
	if len(tracks) == 0 || limit == 0 {
		return result
	}
	visible := make(map[string]model.Track, len(tracks))
	for _, t := range tracks {
		visible[t.ID] = t
	}
	anchor, ok := visible[last]
	if !ok {
		for _, listen := range history {
			if anchor, ok = visible[listen.Track.ID]; ok {
				break
			}
		}
	}
	ranked := tasteRanking(tracks, history, salt, excluded)
	if len(ranked) == 0 {
		// In small libraries start another pass without repeating the boundary track.
		ranked = tasteRanking(tracks, history, salt, map[string]bool{last: len(visible) > 1})
	}
	if !ok {
		anchor = ranked[0].t
		result = append(result, anchor)
	}

	type candidate struct {
		track model.Track
		bias  float64
	}
	pool := make([]candidate, 0, len(ranked))
	for i, entry := range ranked {
		if entry.t.ID == anchor.ID {
			continue
		}
		// Keep the station close to its starting point. Taste breaks close calls.
		prior := 1 - float64(i)/float64(len(ranked))
		pool = append(pool, candidate{entry.t, 0.22*affinity(anchor, entry.t, profiles) + 0.10*prior})
	}
	// The only unqueued item may be the history anchor itself.
	if len(pool) == 0 && len(result) == 0 {
		return append(result, ranked[0].t)
	}
	prev := anchor
	for len(pool) > 0 && len(result) < limit {
		at := 0
		best := -1.0
		for i, c := range pool {
			score := 0.68*affinity(prev, c.track, profiles) + c.bias
			if prev.ArtistID != "" && c.track.ArtistID == prev.ArtistID {
				score -= 0.07
			}
			if score > best {
				best, at = score, i
			}
		}
		prev = pool[at].track
		result = append(result, prev)
		pool = slices.Delete(pool, at, at+1)
	}
	return result
}
