package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

const playlistCapacity = 10000

func validTracks(ids []string) bool {
	if len(ids) > playlistCapacity {
		return false
	}
	for _, id := range ids {
		if !identifier.MatchString(id) {
			return false
		}
	}
	return true
}

func (s *Server) listPlaylists(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	items, err := s.engine.Playlists(r.Context(), credentials(identity))
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	respond(w, http.StatusOK, items)
}

func (s *Server) playlistResponse(w http.ResponseWriter, r *http.Request, status int, item model.PlaylistDetail) {
	tracks, err := s.filterDeleted(r.Context(), item.Tracks)
	if len(tracks) != len(item.Tracks) {
		item.TrackCount = len(tracks)
		item.DurationMs = 0
		for _, track := range tracks {
			item.DurationMs += track.DurationMs
		}
	}
	item.Tracks = tracks
	if err != nil {
		s.failed(w, r, err)
		return
	}
	if err := s.applyTrackOverrides(r.Context(), item.Tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, status, item)
}

func (s *Server) playlist(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	item, err := s.engine.Playlist(r.Context(), credentials(identity), id)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	s.playlistResponse(w, r, http.StatusOK, item)
}

func (s *Server) createPlaylist(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	var input struct {
		Name string   `json:"name"`
		IDs  []string `json:"ids"`
	}
	if !body(w, r, &input, 2<<20) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !cleanLabel(input.Name, 120) || !validTracks(input.IDs) {
		invalid(w, "Enter a playlist name and valid tracks.")
		return
	}
	item, err := s.engine.SavePlaylist(r.Context(), credentials(identity), "", input.Name, input.IDs)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	s.playlistResponse(w, r, http.StatusCreated, item)
}

func (s *Server) ownedPlaylist(w http.ResponseWriter, r *http.Request, identity store.Identity, id string) (model.PlaylistDetail, bool) {
	item, err := s.engine.Playlist(r.Context(), credentials(identity), id)
	if err != nil {
		s.upstream(w, r, err)
		return item, false
	}
	if !item.Editable {
		forbidden(w)
		return item, false
	}
	return item, true
}

func (s *Server) renamePlaylist(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if !body(w, r, &input, 4096) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !cleanLabel(input.Name, 120) {
		invalid(w, "Enter a playlist name of 1–120 characters.")
		return
	}
	s.playlists.Lock()
	defer s.playlists.Unlock()
	if _, owned := s.ownedPlaylist(w, r, identity, id); !owned {
		return
	}
	if err := s.engine.RenamePlaylist(r.Context(), credentials(identity), id, input.Name); err != nil {
		s.upstream(w, r, err)
		return
	}
	item, err := s.engine.Playlist(r.Context(), credentials(identity), id)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	s.playlistResponse(w, r, http.StatusOK, item)
}

func (s *Server) replacePlaylistTracks(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision string   `json:"revision"`
		IDs      []string `json:"ids"`
	}
	if !body(w, r, &input, 2<<20) {
		return
	}
	if len(input.Revision) != 64 || input.IDs == nil || !validTracks(input.IDs) {
		invalid(w, "Specify the current playlist revision and its ordered tracks.")
		return
	}
	s.playlists.Lock()
	defer s.playlists.Unlock()
	item, ok := s.ownedPlaylist(w, r, identity, id)
	if !ok {
		return
	}
	if item.Revision != input.Revision {
		problem(w, http.StatusConflict, "playlist_changed", "This playlist changed on another device. Refresh and try again.")
		return
	}
	var updated model.PlaylistDetail
	var err error
	if len(input.IDs) == 0 {
		updated, err = s.engine.ClearPlaylist(r.Context(), credentials(identity), item)
	} else {
		updated, err = s.engine.SavePlaylist(r.Context(), credentials(identity), id, "", input.IDs)
	}
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if updated.TrackCount != len(input.IDs) ||
		!slices.EqualFunc(updated.Tracks, input.IDs, func(track model.Track, id string) bool { return track.ID == id }) {
		s.upstream(w, r, fmt.Errorf("music engine returned unexpected entries after updating playlist %s", id))
		return
	}
	s.playlistResponse(w, r, http.StatusOK, updated)
}

func (s *Server) appendPlaylistTracks(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var input struct {
		IDs []string `json:"ids"`
	}
	if !body(w, r, &input, 2<<20) {
		return
	}
	if len(input.IDs) == 0 || !validTracks(input.IDs) {
		invalid(w, "Specify at least one valid track to add.")
		return
	}
	s.playlists.Lock()
	defer s.playlists.Unlock()
	item, ok := s.ownedPlaylist(w, r, identity, id)
	if !ok {
		return
	}
	if len(item.Tracks)+len(input.IDs) > playlistCapacity {
		invalid(w, "A playlist can hold up to 10,000 tracks.")
		return
	}
	if err := s.engine.AppendToPlaylist(r.Context(), credentials(identity), id, input.IDs); err != nil {
		s.upstream(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deletePlaylist(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s.playlists.Lock()
	defer s.playlists.Unlock()
	if _, ok := s.ownedPlaylist(w, r, identity, id); !ok {
		return
	}
	if err := s.engine.DeletePlaylist(r.Context(), credentials(identity), id); err != nil {
		s.upstream(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
