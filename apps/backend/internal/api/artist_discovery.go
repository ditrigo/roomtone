package api

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

type discoveryTrack struct {
	Source model.SourceMetadata `json:"source"`
	Track  *model.Track         `json:"track,omitempty"`
}

type relatedArtist struct {
	Source model.SourceMetadata `json:"source"`
	Artist *model.Artist        `json:"artist,omitempty"`
}

type artistDiscoveryResult struct {
	TopTracks      []discoveryTrack `json:"topTracks"`
	RelatedArtists []relatedArtist  `json:"relatedArtists"`
	Incomplete     bool             `json:"incomplete,omitempty"`
}

type artistDiscoveryData struct {
	top, related []model.SourceMetadata
	fetched      time.Time
	incomplete   bool
}

type artistDiscoveries struct {
	mu    sync.Mutex
	cache map[string]artistDiscoveryData
}

func (s *Server) artistDiscovery(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	if !s.requireMetadata(w) {
		return
	}
	if !s.config.Metadata.Discovery {
		problem(w, http.StatusNotFound, "metadata_discovery_disabled", "Artist discovery is disabled.")
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx, auth := r.Context(), credentials(identity)
	artist, err := s.engine.Artist(ctx, auth, id)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	saved, err := s.db.CatalogMetadata(ctx, "artist")
	if err != nil {
		s.failed(w, r, err)
		return
	}
	source := saved[id]
	if !s.matchesProvider(source) {
		candidates, err := s.metadata.Search(ctx, "artist", artist.Name, "")
		if err != nil {
			s.metadataError(w, err)
			return
		}
		source, _ = pickMetadata(candidates, func(value model.SourceMetadata) bool {
			return sameMetadataName(value.Title, artist.Name)
		})
	}
	result := artistDiscoveryResult{TopTracks: []discoveryTrack{}, RelatedArtists: []relatedArtist{}}
	if source.ID == "" {
		respond(w, http.StatusOK, result)
		return
	}
	data, err := s.discoveryData(ctx, source.ID)
	if err != nil {
		s.metadataError(w, err)
		return
	}
	result.Incomplete = data.incomplete
	if len(data.top) > 0 {
		tracks, err := s.catalogTracks(ctx, identity)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		overrides, err := s.db.TrackOverrides(ctx)
		if err != nil {
			s.failed(w, r, err)
			return
		}
		for _, remote := range data.top {
			item := discoveryTrack{Source: remote}
			local := discoveryLocalTrack(tracks, overrides, remote)
			if local != nil {
				overrides[local.ID].Apply(local)
				item.Track = local
			}
			result.TopTracks = append(result.TopTracks, item)
		}
	}
	if len(data.related) > 0 {
		artists := make([]model.Artist, 0)
		for offset := 0; ; {
			page, err := s.engine.Artists(ctx, auth, offset, 250)
			if err != nil {
				s.upstream(w, r, err)
				return
			}
			artists = append(artists, page.Items...)
			if !page.HasMore {
				break
			}
			offset += len(page.Items)
		}
		for _, remote := range data.related {
			item := relatedArtist{Source: remote, Artist: discoveryLocalArtist(artists, saved, remote)}
			result.RelatedArtists = append(result.RelatedArtists, item)
		}
	}
	respond(w, http.StatusOK, result)
}

func (s *Server) discoveryData(ctx context.Context, id string) (artistDiscoveryData, error) {
	cache := &s.discoveries
	cache.mu.Lock()
	data := cache.cache[id]
	cache.mu.Unlock()
	if time.Since(data.fetched) < 15*time.Minute {
		return data, nil
	}
	var topErr, relatedErr error
	var wait sync.WaitGroup
	wait.Go(func() { data.top, topErr = s.metadata.ArtistTop(ctx, id) })
	wait.Go(func() { data.related, relatedErr = s.metadata.ArtistRelated(ctx, id) })
	wait.Wait()
	if errors.Is(topErr, errMetadataNotFound) {
		topErr = nil
	}
	if errors.Is(relatedErr, errMetadataNotFound) {
		relatedErr = nil
	}
	if topErr != nil && relatedErr != nil {
		return artistDiscoveryData{}, errors.Join(topErr, relatedErr)
	}
	data.incomplete = topErr != nil || relatedErr != nil
	data.fetched = time.Now()
	if !data.incomplete {
		cache.mu.Lock()
		if cache.cache == nil || len(cache.cache) >= 256 {
			cache.cache = make(map[string]artistDiscoveryData)
		}
		cache.cache[id] = data
		cache.mu.Unlock()
	}
	return data, nil
}

func discoveryLocalTrack(tracks []model.Track, overrides map[string]model.TrackOverride, source model.SourceMetadata) *model.Track {
	for _, track := range tracks {
		value := overrides[track.ID].Source
		if value != nil && value.Provider != "" && value.Provider == source.Provider && value.ID == source.ID {
			return &track
		}
	}
	var found *model.Track
	for _, track := range tracks {
		if !trackMetadataMatch(track, source, false) {
			continue
		}
		if found != nil {
			return nil
		}
		found = &track
	}
	return found
}

func discoveryLocalArtist(artists []model.Artist, saved map[string]model.SourceMetadata, source model.SourceMetadata) *model.Artist {
	var linked, found *model.Artist
	ambiguous := false
	for _, artist := range artists {
		if value := saved[artist.ID]; value.Provider != "" && value.Provider == source.Provider {
			if value.ID == source.ID {
				if linked != nil {
					return nil
				}
				value.ApplyToArtist(&artist)
				linked = &artist
			}
			continue
		}
		if sameMetadataName(artist.Name, source.Title) {
			ambiguous = found != nil
			found = &artist
		}
	}
	if linked != nil {
		return linked
	}
	if ambiguous {
		return nil
	}
	return found
}
