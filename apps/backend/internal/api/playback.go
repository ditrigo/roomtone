package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

func (s *Server) playback(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	if raw := r.URL.Query().Get("revision"); raw != "" {
		revision, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || revision < 0 {
			invalid(w, "Specify a valid playback revision.")
			return
		}
		state, changed, err := s.db.PlaybackIfChanged(r.Context(), identity.User.Name, revision)
		if err != nil {
			s.failed(w, r, err)
		} else if !changed {
			w.WriteHeader(http.StatusNoContent)
		} else {
			s.playbackSnapshot(w, r, state)
		}
		return
	}
	state, err := s.db.Playback(r.Context(), identity.User.Name)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	s.playbackSnapshot(w, r, state)
}

func (s *Server) playbackSnapshot(w http.ResponseWriter, r *http.Request, state model.Playback) {
	if err := s.applyTrackOverrides(r.Context(), state.Tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, state)
}

const maxQueue = playlistCapacity
const maxPosition = (7 * 24 * time.Hour) / time.Millisecond

func optionalID(id string) bool { return id == "" || identifier.MatchString(id) }

func validSnapshot(t model.Track) bool {
	return identifier.MatchString(t.ID) && optionalID(t.AlbumID) && optionalID(t.ArtistID) && optionalID(t.ArtworkID) &&
		t.DurationMs >= 0 && t.DurationMs <= int64(maxPosition) &&
		utf8.RuneCountInString(t.Title) <= 2048 && utf8.RuneCountInString(t.Artist) <= 2048 &&
		utf8.RuneCountInString(t.Album) <= 2048 && len(t.Format) <= 64 && len(t.MIME) <= 100
}

func (s *Server) savePlayback(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	var input struct {
		model.PlaybackCursor
		Tracks          []model.Track `json:"tracks"`
		OrderedTrackIDs []string      `json:"orderedTrackIds"`
	}
	if !body(w, r, &input, 16<<20) {
		return
	}
	if len(input.OrderedTrackIDs) > 0 {
		if len(input.Tracks) != 0 || !validCursor(input.PlaybackCursor) {
			invalid(w, "Select a valid catalogue queue.")
			return
		}
		visible, err := s.catalogTracks(r.Context(), identity)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		byID := make(map[string]model.Track, len(visible))
		for _, track := range visible {
			byID[track.ID] = track
		}
		input.Tracks = make([]model.Track, 0, len(input.OrderedTrackIDs))
		for _, id := range input.OrderedTrackIDs {
			track, ok := byID[id]
			if !ok {
				invalid(w, "The catalogue queue contains a missing or repeated track.")
				return
			}
			input.Tracks = append(input.Tracks, track)
			delete(byID, id)
		}
	}
	if !validCursor(input.PlaybackCursor) || input.Tracks == nil || (len(input.OrderedTrackIDs) == 0 && len(input.Tracks) > maxQueue) ||
		(len(input.Tracks) == 0 && (input.Index != -1 || input.PositionMs != 0)) ||
		(len(input.Tracks) > 0 && (input.Index < 0 || input.Index >= len(input.Tracks))) {
		invalid(w, "The playback queue, position or modes are invalid.")
		return
	}
	for _, track := range input.Tracks {
		if !validSnapshot(track) {
			invalid(w, "The queue contains an invalid track.")
			return
		}
	}
	if input.Index >= 0 && input.Tracks[input.Index].DurationMs > 0 {
		input.PositionMs = min(input.PositionMs, input.Tracks[input.Index].DurationMs)
	}
	state, err := s.db.SavePlayback(r.Context(), identity.User.Name, identity.Session.Device, model.Playback{
		Revision: input.Revision, Tracks: input.Tracks, Index: input.Index, PositionMs: input.PositionMs, Repeat: input.Repeat, Shuffle: input.Shuffle,
	})
	if !s.playbackWriteOK(w, r, state, err) {
		return
	}
	s.playbackSnapshot(w, r, state)
}

func validCursor(input model.PlaybackCursor) bool {
	return input.Revision >= 0 && input.Index >= -1 &&
		(input.Repeat == "off" || input.Repeat == "all" || input.Repeat == "one") &&
		input.PositionMs >= 0 && input.PositionMs <= int64(maxPosition)
}

func (s *Server) savePlaybackProgress(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	var input model.PlaybackCursor
	if !body(w, r, &input, 4096) {
		return
	}
	if !validCursor(input) {
		invalid(w, "The playback position or modes are invalid.")
		return
	}
	progress, current, err := s.db.SavePlaybackProgress(r.Context(), identity.User.Name, identity.Session.Device, input)
	if errors.Is(err, store.ErrQueuePosition) {
		invalid(w, "The playback position must belong to the current queue.")
		return
	}
	if s.playbackWriteOK(w, r, current, err) {
		respond(w, http.StatusOK, progress)
	}
}

func (s *Server) playbackWriteOK(w http.ResponseWriter, r *http.Request, current model.Playback, err error) bool {
	if errors.Is(err, store.ErrConflict) {
		if err := s.applyTrackOverrides(r.Context(), current.Tracks); err != nil {
			s.failed(w, r, err)
			return false
		}
		respond(w, http.StatusConflict, struct {
			problemBody
			Playback model.Playback `json:"playback"`
		}{problemBody{"playback_changed", "The queue changed on another device."}, current})
		return false
	}
	if err != nil {
		s.failed(w, r, err)
		return false
	}
	return true
}

func (s *Server) history(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	offset, limit, ok := pagination(w, r, 40)
	if !ok {
		return
	}
	page, err := s.db.History(r.Context(), identity.User.Name, offset, limit)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	overrides, err := s.db.TrackOverrides(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return
	}
	for i := range page.Items {
		track := &page.Items[i].Track
		overrides[track.ID].Apply(track)
	}
	respond(w, http.StatusOK, page)
}

func (s *Server) listen(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var input struct {
		TrackID    string `json:"trackId"`
		ListenedMs int64  `json:"listenedMs"`
		PlayedAt   int64  `json:"playedAt"`
	}
	if !body(w, r, &input, 4096) {
		return
	}
	now := time.Now()
	if !identifier.MatchString(input.TrackID) || input.ListenedMs < 1 || input.ListenedMs > int64(maxPosition) ||
		input.PlayedAt > now.Add(5*time.Minute).UnixMilli() || input.PlayedAt < 1 {
		invalid(w, "This listening event is invalid.")
		return
	}
	event, err := s.db.Listen(r.Context(), identity.User.Name, id)
	if errors.Is(err, sql.ErrNoRows) {
		track, err := s.engine.Track(r.Context(), credentials(identity), input.TrackID)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		event = model.Listen{PlayID: id, Track: track, PlayedAt: min(input.PlayedAt, now.UnixMilli())}
	} else if err != nil {
		s.failed(w, r, err)
		return
	} else if event.Track.ID != input.TrackID {
		s.failed(w, r, store.ErrConflict)
		return
	}
	threshold := int64(30_000)
	if event.Track.DurationMs > 0 {
		threshold = min(threshold, max(500, event.Track.DurationMs/2))
		input.ListenedMs = min(input.ListenedMs, event.Track.DurationMs)
	}
	if input.ListenedMs < threshold {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	event.ListenedMs = input.ListenedMs
	inserted, err := s.db.Record(r.Context(), identity.User.Name, event)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	if inserted {
		settings, err := s.db.Settings(r.Context(), identity.User.Name)
		if err == nil && settings.Scrobble {
			err = s.engine.Scrobble(r.Context(), credentials(identity), input.TrackID, event.PlayedAt)
		}
		if err != nil {
			s.log.Warn("Navidrome scrobble unavailable; listening history was saved", "error", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	days, err := queryNumber(r, "days", 30, 1, 365)
	if err != nil {
		invalid(w, err.Error())
		return
	}
	stats, err := s.db.Stats(r.Context(), identity.User.Name, days, time.Now())
	if err != nil {
		s.failed(w, r, err)
		return
	}
	overrides, err := s.db.TrackOverrides(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return
	}
	for i := range stats.TopTracks {
		track := &stats.TopTracks[i].Track
		overrides[track.ID].Apply(track)
	}
	respond(w, http.StatusOK, stats)
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	settings, err := s.db.Settings(r.Context(), identity.User.Name)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, settings)
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	var input model.SettingsChange
	if !body(w, r, &input, 4096) {
		return
	}
	if (input == model.SettingsChange{}) ||
		(input.StreamQuality != nil && *input.StreamQuality != "original" && *input.StreamQuality != "compatible") {
		invalid(w, "Specify an available setting.")
		return
	}
	for _, profile := range []*string{input.WiFiQuality, input.MobileQuality, input.DownloadQuality} {
		if profile != nil && *profile != "original" && *profile != "compatible" && *profile != "economy" {
			invalid(w, "Specify an available audio quality.")
			return
		}
	}
	settings, err := s.db.UpdateSettings(r.Context(), identity.User.Name, input)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, settings)
}
