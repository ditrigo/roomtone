package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"roomtone/internal/audio"
	"roomtone/internal/model"
	"roomtone/internal/store"
)

func (s *Server) home(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	recents, err := s.db.Recent(r.Context(), identity.User.Name, 12)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	albums, ok := s.albumPage(w, r, identity, "newest", 0, 16)
	if !ok {
		return
	}
	recents, err = s.filterDeleted(r.Context(), recents)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	if err := s.applyTrackOverrides(r.Context(), recents); err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, model.Home{NewAlbums: albums.Items, Recent: recents})
}

func (s *Server) albums(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	key := r.URL.Query().Get("sort")
	if key == "" {
		key = "title"
	}
	order := map[string]string{"title": "alphabeticalByName", "artist": "alphabeticalByArtist",
		"newest": "newest", "recent": "recent", "frequent": "frequent"}[key]
	if order == "" {
		invalid(w, "This album sort order is invalid.")
		return
	}
	offset, limit, ok := pagination(w, r, 48)
	if !ok {
		return
	}
	page, ok := s.albumPage(w, r, identity, order, offset, limit)
	if !ok {
		return
	}
	respond(w, http.StatusOK, page)
}

func (s *Server) album(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	o, ok := s.albumOverlay(w, r, identity)
	if !ok {
		return
	}
	var album model.AlbumDetail
	var err error
	if strings.HasPrefix(id, albumPrefix) {
		if o != nil {
			for _, a := range o.created {
				if a.ID == id {
					album.Album = a
					break
				}
			}
		}
		if album.ID == "" {
			problem(w, 404, "not_found", "Album not found.")
			return
		}
	} else {
		native, err := s.engine.Album(r.Context(), credentials(identity), id)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		album = native
	}
	if o != nil && (strings.HasPrefix(id, albumPrefix) || o.changed[id]) {
		album.Album = o.summary(album.Album)
		album.Tracks = o.tracks[id]
		if album.Tracks == nil {
			album.Tracks = []model.Track{}
		}
		slices.SortStableFunc(album.Tracks, albumOrder)
	} else if err := s.applyTrackOverrides(r.Context(), album.Tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	album.Tracks, err = s.filterDeleted(r.Context(), album.Tracks)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	album.TrackCount = len(album.Tracks)
	albums := []model.Album{album.Album}
	if !s.enrichAlbums(w, r, albums) {
		return
	}
	album.Album = albums[0]
	measured, err := s.db.Measurements(r.Context(), album.Tracks)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	var combined audio.Analysis
	for _, track := range album.Tracks {
		combined.Merge(measured[track.ID])
	}
	gain := combined.Gain()
	// Until the full album has been analyzed, use unity for the entire programme.
	if len(measured) != len(album.Tracks) {
		gain = 0
	}
	for i := range album.Tracks {
		album.Tracks[i].AlbumGainDB = &gain
	}
	respond(w, http.StatusOK, album)
}

func (s *Server) artists(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	offset, limit, ok := pagination(w, r, 48)
	if !ok {
		return
	}
	page, err := s.engine.Artists(r.Context(), credentials(identity), offset, limit)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if !s.enrichArtists(w, r, identity, page.Items, nil) {
		return
	}
	respond(w, http.StatusOK, page)
}

func (s *Server) artist(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	artist, err := s.engine.Artist(r.Context(), credentials(identity), id)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	o, ok := s.albumOverlay(w, r, identity)
	if !ok {
		return
	}
	if o != nil {
		var extra []model.Album
		for _, a := range o.created {
			if slices.ContainsFunc(o.tracks[a.ID], func(t model.Track) bool { return t.HasArtist(id) }) {
				extra = append(extra, a)
			}
		}
		artist.Albums = o.merge(artist.Albums, extra)
		artist.AlbumCount = len(artist.Albums)
	}
	items := []model.Artist{artist.Artist}
	if !s.enrichArtists(w, r, identity, items, nil) || !s.enrichAlbums(w, r, artist.Albums) {
		return
	}
	artist.Artist = items[0]
	respond(w, http.StatusOK, artist)
}

func (s *Server) track(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.deletedTrack(w, r, id) {
		return
	}
	track, err := s.engine.Track(r.Context(), credentials(identity), id)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	overrides, err := s.db.TrackOverrides(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return
	}
	overrides[id].Apply(&track)
	respond(w, http.StatusOK, track)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if !cleanLabel(query, 120) || !utf8.ValidString(query) {
		invalid(w, "Enter a search term of 1–120 characters.")
		return
	}
	offset, limit, ok := pagination(w, r, 24)
	if !ok {
		return
	}
	result, err := s.engine.SearchCollections(r.Context(), credentials(identity), query, offset, limit)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	tracks, err := s.catalogTracks(r.Context(), identity)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	overrides, err := s.db.TrackOverrides(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return
	}
	o, ok := s.albumOverlay(w, r, identity)
	if !ok {
		return
	}
	if o != nil {
		words := searchWords(query)
		extra := slices.DeleteFunc(slices.Clone(o.created), func(a model.Album) bool {
			return !matchesSearch(words, a.Title+" "+a.Artist)
		})
		native, err := s.engine.MatchingAlbums(r.Context(), credentials(identity), query)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		page := slicePage(o.merge(native, extra), offset, limit)
		result.Albums = page.Items
		result.HasMore = result.HasMore || page.HasMore
	}
	if !s.enrichArtists(w, r, identity, result.Artists, tracks) || !s.enrichAlbums(w, r, result.Albums) {
		return
	}
	matches := matchingTracks(tracks, query, overrides)
	page := slicePage(matches, offset, limit)
	result.Tracks = page.Items
	result.HasMore = page.HasMore || result.HasMore
	respond(w, http.StatusOK, result)
}

func searchWords(query string) []string {
	lower := strings.ToLower(query)
	words := strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
			return r
		}
		return ' '
	}, lower))
	if len(words) == 0 {
		return strings.Fields(lower)
	}
	return words
}

func matchesSearch(words []string, text string) bool {
	text = strings.ToLower(text)
	return len(words) > 0 && !slices.ContainsFunc(words, func(word string) bool {
		return !strings.Contains(text, word)
	})
}

func matchingTracks(tracks []model.Track, query string, overrides map[string]model.TrackOverride) []model.Track {
	words := searchWords(query)
	matches := tracks[:0]
	var aliases []model.Track
	for _, original := range tracks {
		track := original
		override, corrected := overrides[track.ID]
		if corrected {
			override.Apply(&track)
		}
		if matchesSearch(words, trackSearchText(track)) {
			matches = append(matches, track)
		} else if (override.Metadata != (model.TrackMetadata{}) || override.AlbumID != "" || override.Source != nil) &&
			matchesSearch(words, trackSearchText(original)) {
			aliases = append(aliases, track)
		}
	}
	sortTracks(matches, "title")
	sortTracks(aliases, "title")
	return append(matches, aliases...)
}

func trackSearchText(track model.Track) string {
	text := track.Title + " " + track.Artist + " " + track.Album + " " + track.Genre + " " + strings.Join(track.Genres, " ")
	for _, credit := range track.Artists {
		text += " " + credit.Name
	}
	if track.Year > 0 {
		text += " " + strconv.Itoa(track.Year)
	}
	return text
}

func (s *Server) favorites(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	result, err := s.engine.Favorites(r.Context(), credentials(identity))
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	result.Tracks, err = s.filterDeleted(r.Context(), result.Tracks)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	if err := s.applyTrackOverrides(r.Context(), result.Tracks); err != nil {
		s.failed(w, r, err)
		return
	}
	o, ok := s.albumOverlay(w, r, identity)
	if !ok {
		return
	}
	if o != nil {
		extra := slices.DeleteFunc(slices.Clone(o.created), func(a model.Album) bool { return !a.Favorite })
		result.Albums = o.merge(result.Albums, extra)
	}
	if !s.enrichArtists(w, r, identity, result.Artists, nil) || !s.enrichAlbums(w, r, result.Albums) {
		return
	}
	respond(w, http.StatusOK, result)
}

func (s *Server) favorite(on bool) signedIn {
	return func(w http.ResponseWriter, r *http.Request, identity store.Identity) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		kind := r.PathValue("kind")
		switch kind {
		case "tracks", "albums", "artists":
		default:
			invalid(w, "This favorite type is invalid.")
			return
		}
		if kind == "albums" && strings.HasPrefix(id, albumPrefix) {
			o, ok := s.albumOverlay(w, r, identity)
			if !ok {
				return
			}
			if o == nil || !slices.ContainsFunc(o.created, func(a model.Album) bool { return a.ID == id }) {
				problem(w, 404, "not_found", "Album not found.")
				return
			}
			if err := s.db.SaveAlbumFavorite(r.Context(), identity.User.Name, id, on); err != nil {
				s.failed(w, r, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err := s.engine.Favorite(r.Context(), credentials(identity), kind, id, on); err != nil {
			s.upstream(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
