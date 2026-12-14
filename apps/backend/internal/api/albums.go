package api

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

const albumPrefix = "rtalbum-"

func (s *Server) newAlbum(w http.ResponseWriter, r *http.Request, i store.Identity) {
	var input struct {
		Title string `json:"title"`
	}
	if !body(w, r, &input, 2048) {
		return
	}
	title := strings.TrimSpace(input.Title)
	if !cleanLabel(title, 240) {
		invalid(w, "Enter an album title.")
		return
	}
	var key [16]byte
	rand.Read(key[:])
	album := model.Album{ID: albumPrefix + hex.EncodeToString(key[:]), Title: title}
	if err := s.db.RegisterAlbum(r.Context(), album.ID, title, true); err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusCreated, album)
}

func (s *Server) registerTarget(w http.ResponseWriter, r *http.Request, i store.Identity, id string) bool {
	if !identifier.MatchString(id) {
		invalid(w, "Select a valid album.")
		return false
	}
	if strings.HasPrefix(id, albumPrefix) {
		albums, err := s.db.CreatedAlbums(r.Context(), i.User.Name)
		if err != nil {
			s.failed(w, r, err)
			return false
		}
		if slices.ContainsFunc(albums, func(a model.Album) bool { return a.ID == id }) {
			return true
		}
		problem(w, 404, "not_found", "Album not found.")
		return false
	}
	album, err := s.engine.Album(r.Context(), credentials(i), id)
	if err != nil {
		s.upstream(w, r, err)
		return false
	}
	if err := s.db.RegisterAlbum(r.Context(), id, album.Title, false); err != nil {
		s.failed(w, r, err)
		return false
	}
	return true
}

func (s *Server) assignAlbum(w http.ResponseWriter, r *http.Request, i store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var input struct {
		TrackIDs []string `json:"trackIds"`
	}
	if !body(w, r, &input, 2<<20) {
		return
	}
	if len(input.TrackIDs) == 0 || len(input.TrackIDs) > 10000 {
		invalid(w, "Select between 1 and 10,000 tracks.")
		return
	}
	if !s.registerTarget(w, r, i, id) {
		return
	}
	tracks, err := s.catalogTracks(r.Context(), i)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	visible := make(map[string]bool, len(tracks))
	for _, track := range tracks {
		visible[track.ID] = true
	}
	for _, id := range input.TrackIDs {
		if !visible[id] {
			problem(w, 404, "not_found", "A selected track is unavailable.")
			return
		}
	}
	if err := s.db.AssignTracks(r.Context(), id, input.TrackIDs); err != nil {
		s.failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// The overlay is built from tracks the listener can access, including for counts and artwork.
type albumOverlay struct {
	tracks  map[string][]model.Track
	changed map[string]bool
	created []model.Album
}

func (s *Server) albumOverlay(w http.ResponseWriter, r *http.Request, i store.Identity) (*albumOverlay, bool) {
	active, err := s.db.HasAlbumChanges(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return nil, false
	}
	if !active {
		return nil, true
	}
	overrides, err := s.db.TrackOverrides(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return nil, false
	}
	created, err := s.db.CreatedAlbums(r.Context(), i.User.Name)
	if err != nil {
		s.failed(w, r, err)
		return nil, false
	}
	tracks, err := s.catalogTracks(r.Context(), i)
	if err != nil {
		s.upstream(w, r, err)
		return nil, false
	}
	overlay := &albumOverlay{tracks: map[string][]model.Track{}, changed: map[string]bool{}}
	for _, track := range tracks {
		original := track.AlbumID
		override := overrides[track.ID]
		override.Apply(&track)
		if original != track.AlbumID {
			overlay.changed[original], overlay.changed[track.AlbumID] = true, true
		}
		overlay.tracks[track.AlbumID] = append(overlay.tracks[track.AlbumID], track)
	}
	for _, a := range created {
		if len(overlay.tracks[a.ID]) > 0 || i.User.Role == "admin" {
			overlay.created = append(overlay.created, overlay.summary(a))
		}
	}
	return overlay, true
}

func (o *albumOverlay) summary(a model.Album) model.Album {
	tracks := o.tracks[a.ID]
	a.TrackCount = len(tracks)
	a.DurationMs = 0
	for index, t := range tracks {
		a.DurationMs += t.DurationMs
		if strings.HasPrefix(a.ID, albumPrefix) {
			if index == 0 {
				a.Artist, a.ArtistID, a.ArtworkID, a.Year = t.Artist, t.ArtistID, t.ArtworkID, t.Year
				a.Artists = t.Artists
			}
			if a.Artist != t.Artist {
				a.Artist, a.ArtistID = "", ""
				a.Artists = nil
			}
		}
	}
	return a
}

func (o *albumOverlay) merge(native []model.Album, extra []model.Album) []model.Album {
	result := slices.Clone(extra)
	for _, a := range native {
		if o.changed[a.ID] {
			a = o.summary(a)
			if a.TrackCount == 0 {
				continue
			}
		}
		result = append(result, a)
	}
	if result == nil {
		return []model.Album{}
	}
	return result
}

func (s *Server) albumPage(w http.ResponseWriter, r *http.Request, i store.Identity, order string, offset, limit int) (model.Page[model.Album], bool) {
	o, ok := s.albumOverlay(w, r, i)
	if !ok {
		return model.Page[model.Album]{}, false
	}
	auth := credentials(i)
	if o == nil {
		page, err := s.engine.Albums(r.Context(), auth, order, offset, limit)
		if err != nil {
			s.upstream(w, r, err)
			return page, false
		}
		return page, s.enrichAlbums(w, r, page.Items)
	}
	var native []model.Album
	for start := 0; ; start += 250 {
		p, err := s.engine.Albums(r.Context(), auth, order, start, 250)
		if err != nil {
			s.upstream(w, r, err)
			return p, false
		}
		native = append(native, p.Items...)
		if !p.HasMore {
			break
		}
	}
	extra := o.created
	if order == "recent" || order == "frequent" {
		extra = nil
	}
	albums := o.merge(native, extra)
	if order == "alphabeticalByName" || order == "alphabeticalByArtist" {
		slices.SortStableFunc(albums, func(a, b model.Album) int {
			if order == "alphabeticalByArtist" {
				if n := strings.Compare(strings.ToLower(a.Artist), strings.ToLower(b.Artist)); n != 0 {
					return n
				}
			}
			return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
		})
	}
	page := slicePage(albums, offset, limit)
	return page, s.enrichAlbums(w, r, page.Items)
}

func albumOrder(a, b model.Track) int {
	if a.Disc != b.Disc {
		return a.Disc - b.Disc
	}
	if a.Number != b.Number {
		return a.Number - b.Number
	}
	if n := strings.Compare(a.Title, b.Title); n != 0 {
		return n
	}
	return strings.Compare(a.ID, b.ID)
}
