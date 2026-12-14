package api

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

func (s *Server) searchMetadata(w http.ResponseWriter, r *http.Request, _ store.Identity) {
	if !s.requireMetadata(w) {
		return
	}
	kind := r.PathValue("kind")
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	artist := strings.TrimSpace(r.URL.Query().Get("artist"))
	if !validMetadataKind(kind) || !cleanLabel(query, 200) || (artist != "" && !cleanLabel(artist, 200)) {
		invalid(w, "Select a metadata type and enter a search term.")
		return
	}
	results, err := s.metadata.Search(r.Context(), kind, query, artist)
	if err != nil {
		s.metadataError(w, err)
		return
	}
	respond(w, http.StatusOK, results)
}

func (s *Server) previewMetadata(w http.ResponseWriter, r *http.Request, _ store.Identity) {
	if !s.requireMetadata(w) {
		return
	}
	kind, id := r.PathValue("kind"), r.PathValue("sourceId")
	if !validMetadataKind(kind) || !externalID.MatchString(id) {
		invalid(w, "Select a valid metadata result.")
		return
	}
	value, err := s.metadata.Lookup(r.Context(), kind, id)
	if err != nil {
		s.metadataError(w, err)
		return
	}
	respond(w, http.StatusOK, value)
}

func (s *Server) metadataError(w http.ResponseWriter, err error) {
	if errors.Is(err, errMetadataNotFound) {
		problem(w, http.StatusNotFound, "metadata_not_found", "This record is no longer available from the metadata provider.")
		return
	}
	s.log.Warn("Metadata provider request failed", "error", err)
	problem(w, http.StatusBadGateway, "metadata_unavailable", "The metadata provider is unavailable. Try again shortly.")
}

func (s *Server) saveMetadata(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	if r.Method != http.MethodDelete && !s.requireMetadata(w) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	kind := r.PathValue("kind")
	ctx, auth := r.Context(), credentials(identity)
	var err error
	switch kind {
	case "track":
		if s.deletedTrack(w, r, id) {
			return
		}
		_, err = s.engine.Track(ctx, auth, id)
	case "album":
		if strings.HasPrefix(id, albumPrefix) {
			items, dbErr := s.db.CreatedAlbums(ctx, identity.User.Name)
			if dbErr != nil {
				s.failed(w, r, dbErr)
				return
			}
			if !slices.ContainsFunc(items, func(a model.Album) bool { return a.ID == id }) {
				problem(w, 404, "not_found", "Album not found.")
				return
			}
		} else {
			_, err = s.engine.Album(ctx, auth, id)
		}
	case "artist":
		_, err = s.engine.Artist(ctx, auth, id)
	default:
		invalid(w, "Select a metadata type.")
		return
	}
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if r.Method == http.MethodDelete {
		err = s.db.RemoveCatalogMetadata(ctx, kind, id)
	} else {
		var input struct {
			ID string `json:"id"`
		}
		if !body(w, r, &input, 4096) {
			return
		}
		if !externalID.MatchString(input.ID) {
			invalid(w, "Select a valid metadata result.")
			return
		}
		value, lookupErr := s.metadata.Lookup(ctx, kind, input.ID)
		if lookupErr != nil {
			s.metadataError(w, lookupErr)
			return
		}
		err = s.db.SaveCatalogMetadata(ctx, kind, id, value)
	}
	if err != nil {
		s.failed(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func applyAlbumMetadata(items []model.Album, values map[string]model.SourceMetadata) {
	for i := range items {
		album := &items[i]
		if value, ok := values[album.ID]; ok {
			value.ApplyToAlbum(album)
		}
	}
}

func decorateArtists(items []model.Artist, tracks []model.Track, values map[string]model.SourceMetadata) {
	counts := make(map[string]int, len(items))
	for _, track := range tracks {
		if track.ArtistID != "" {
			counts[track.ArtistID]++
		}
		for i, artist := range track.Artists {
			if artist.ID != "" && artist.ID != track.ArtistID && !slices.ContainsFunc(track.Artists[:i], func(a model.ArtistCredit) bool { return a.ID == artist.ID }) {
				counts[artist.ID]++
			}
		}
	}
	for i := range items {
		item := &items[i]
		item.TrackCount = counts[item.ID]
		if value, ok := values[item.ID]; ok {
			value.ApplyToArtist(item)
		}
	}
}

func (s *Server) filterDeleted(ctx context.Context, tracks []model.Track) ([]model.Track, error) {
	deleted, err := s.db.DeletedTracks(ctx)
	if err != nil || len(deleted) == 0 {
		return tracks, err
	}
	return slices.DeleteFunc(tracks, func(t model.Track) bool { return deleted[t.ID] }), nil
}

func (s *Server) catalogTracks(ctx context.Context, identity store.Identity) ([]model.Track, error) {
	tracks, err := s.engine.CatalogTracks(ctx, credentials(identity))
	if err != nil {
		return nil, err
	}
	return s.filterDeleted(ctx, tracks)
}

func (s *Server) deletedTrack(w http.ResponseWriter, r *http.Request, id string) bool {
	deleted, err := s.db.IsTrackDeleted(r.Context(), id)
	if err != nil {
		s.failed(w, r, err)
	} else if deleted {
		problem(w, 404, "not_found", "Track not found.")
	}
	return deleted || err != nil
}

func (s *Server) removeTrack(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx, auth := r.Context(), credentials(identity)
	deleted, err := s.db.IsTrackDeleted(ctx, id)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	if !deleted {
		if _, err := s.engine.Track(ctx, auth, id); err != nil {
			s.upstream(w, r, err)
			return
		}
		if err := s.db.DeleteTrack(ctx, id); err != nil {
			s.failed(w, r, err)
			return
		}
	}
	if s.imports != nil {
		folders, err := s.imports.removeDeleted(ctx)
		if err != nil {
			s.failed(w, r, err)
			return
		}
		if len(folders) > 0 {
			lib, err := s.db.ManagedLibraryID(ctx)
			if err == nil {
				err = s.engine.StartImportScan(ctx, auth, lib, folders)
			}
			if err != nil {
				s.log.Warn("Deletion will be indexed by the next scan", "error", err)
			}
		}
	}
	s.engine.ClearCatalog()
	w.WriteHeader(http.StatusNoContent)
}

func (m *importManager) removeDeleted(ctx context.Context) ([]string, error) {
	m.publishMu.Lock()
	defer m.publishMu.Unlock()
	items, err := m.db.DeletedImports(ctx)
	if err != nil || len(items) == 0 {
		return nil, err
	}
	root, err := os.OpenRoot(m.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var folders []string
	for _, item := range items {
		if err := root.Remove(item.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return folders, err
		}
		if err := m.db.ForgetDeletedImport(ctx, item.ID); err != nil {
			return folders, err
		}
		folders = append(folders, filepath.Dir(item.Path))
	}
	return folders, nil
}

func (s *Server) enrichAlbums(w http.ResponseWriter, r *http.Request, items []model.Album) bool {
	if len(items) == 0 {
		return true
	}
	values, err := s.db.CatalogMetadata(r.Context(), "album")
	if err != nil {
		s.failed(w, r, err)
		return false
	}
	applyAlbumMetadata(items, values)
	return true
}

func (s *Server) enrichArtists(w http.ResponseWriter, r *http.Request, identity store.Identity, items []model.Artist, tracks []model.Track) bool {
	if len(items) == 0 {
		return true
	}
	ctx := r.Context()
	if tracks == nil {
		var err error
		tracks, err = s.catalogTracks(ctx, identity)
		if err != nil {
			s.upstream(w, r, err)
			return false
		}
	}
	tracks = slices.Clone(tracks)
	if err := s.applyTrackOverrides(ctx, tracks); err != nil {
		s.failed(w, r, err)
		return false
	}
	values, err := s.db.CatalogMetadata(ctx, "artist")
	if err != nil {
		s.failed(w, r, err)
		return false
	}
	decorateArtists(items, tracks, values)
	return true
}
