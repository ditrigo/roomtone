package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

type metadataProvider interface {
	Search(context.Context, string, string, string) ([]model.SourceMetadata, error)
	Lookup(context.Context, string, string) (model.SourceMetadata, error)
	TrackByISRC(context.Context, string) (model.SourceMetadata, error)
	AlbumTracks(context.Context, string) ([]model.SourceMetadata, error)
	ArtistTop(context.Context, string) ([]model.SourceMetadata, error)
	ArtistRelated(context.Context, string) ([]model.SourceMetadata, error)
}

type metadataJobInput struct {
	Scope   string `json:"scope"`
	AlbumID string `json:"albumId,omitempty"`
}

type metadataIssue struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type metadataJob struct {
	metadataJobInput
	ID        string          `json:"id"`
	State     string          `json:"state"`
	Total     int             `json:"total"`
	Processed int             `json:"processed"`
	Updated   int             `json:"updated"`
	Existing  int             `json:"existing"`
	Unmatched int             `json:"unmatched"`
	Ambiguous int             `json:"ambiguous"`
	Errors    int             `json:"errors"`
	Issues    []metadataIssue `json:"issues,omitempty"`
	Error     string          `json:"error,omitempty"`
}

type metadataCheckpoint struct {
	Job      metadataJob
	Owner    string
	Provider string
	Release  model.SourceMetadata
}

type metadataJobs struct {
	mu      sync.Mutex
	current *metadataCheckpoint
	targets []metadataTargetKey
	cancel  context.CancelFunc
	wake    chan struct{}
	loadErr error
}

func (j *metadataJobs) snapshot() *metadataJob {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.current == nil {
		return nil
	}
	job := j.current.Job
	job.Issues = slices.Clone(job.Issues)
	return &job
}

func (j *metadataJobs) signal() {
	select {
	case j.wake <- struct{}{}:
	default:
	}
}

func activeMetadataJob(job *metadataCheckpoint) bool {
	return job != nil && (job.Job.State == "running" || job.Job.State == "waiting")
}

func (s *Server) getMetadataJob(w http.ResponseWriter, r *http.Request, _ store.Identity) {
	if err := s.metadataJobs.loadErr; err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, map[string]*metadataJob{"job": s.metadataJobs.snapshot()})
}

func (s *Server) startMetadataJob(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	if !s.requireMetadata(w) {
		return
	}
	var input metadataJobInput
	if !body(w, r, &input, 4096) {
		return
	}
	var release model.SourceMetadata
	switch input.Scope {
	case "all", "artists", "albums", "tracks":
		if input.AlbumID != "" {
			invalid(w, "Select a catalog scope without an album.")
			return
		}
	case "albumTracks":
		if !identifier.MatchString(input.AlbumID) {
			invalid(w, "Select an album.")
			return
		}
		if !s.metadataAlbumAccessible(w, r, identity, input.AlbumID) {
			return
		}
		values, err := s.db.CatalogMetadata(r.Context(), "album")
		if err != nil {
			s.failed(w, r, err)
			return
		}
		release = values[input.AlbumID]
		if !s.matchesProvider(release) {
			problem(w, http.StatusConflict, "metadata_album_required", "Link this album to a release from the active provider first.")
			return
		}
	default:
		invalid(w, "Select a valid metadata scope.")
		return
	}

	jobs := &s.metadataJobs
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if jobs.loadErr != nil {
		s.failed(w, r, jobs.loadErr)
		return
	}
	if jobs.cancel != nil || activeMetadataJob(jobs.current) {
		problem(w, http.StatusConflict, "metadata_job_running", "A metadata job is already running.")
		return
	}
	job := &metadataCheckpoint{Job: metadataJob{metadataJobInput: input, ID: rand.Text(), State: "running"},
		Owner: identity.User.Name, Provider: s.config.Metadata.ID, Release: release}
	data, err := json.Marshal(job)
	if err == nil {
		err = s.db.SaveMetadataPlan(r.Context(), data, nil)
	}
	if err != nil {
		s.failed(w, r, err)
		return
	}
	jobs.current, jobs.targets = job, nil
	jobs.signal()
	respond(w, http.StatusAccepted, job.Job)
}

func (s *Server) metadataAlbumAccessible(w http.ResponseWriter, r *http.Request, identity store.Identity, id string) bool {
	if !strings.HasPrefix(id, albumPrefix) {
		if _, err := s.engine.Album(r.Context(), credentials(identity), id); err != nil {
			s.upstream(w, r, err)
			return false
		}
		return true
	}
	albums, err := s.db.CreatedAlbums(r.Context(), identity.User.Name)
	if err != nil {
		s.failed(w, r, err)
		return false
	}
	if !slices.ContainsFunc(albums, func(album model.Album) bool { return album.ID == id }) {
		problem(w, http.StatusNotFound, "not_found", "Album not found.")
		return false
	}
	return true
}

func (s *Server) stopMetadataJob(w http.ResponseWriter, r *http.Request, _ store.Identity) {
	jobs := &s.metadataJobs
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if jobs.current == nil || jobs.current.Job.ID != r.PathValue("id") {
		problem(w, http.StatusNotFound, "not_found", "Metadata job not found.")
		return
	}
	if activeMetadataJob(jobs.current) {
		next := *jobs.current
		next.Job.State, next.Job.Error = "cancelled", ""
		if err := s.saveMetadataReport(r.Context(), &next); err != nil {
			s.failed(w, r, err)
			return
		}
		jobs.current = &next
		if jobs.cancel != nil {
			jobs.cancel()
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

type metadataTargetKey struct {
	Kind string
	ID   string
}

type metadataTarget struct {
	Kind   string
	ID     string
	Title  string
	Artist string
	Year   int
	Track  model.Track
}

func (s *Server) metadataTargets(ctx context.Context, identity store.Identity, input metadataJobInput) ([]metadataTarget, error) {
	var targets []metadataTarget
	auth := credentials(identity)
	if input.Scope == "all" || input.Scope == "artists" {
		for offset := 0; ; {
			page, err := s.engine.Artists(ctx, auth, offset, 250)
			if err != nil {
				return nil, err
			}
			for _, artist := range page.Items {
				targets = append(targets, metadataTarget{Kind: "artist", ID: artist.ID, Title: artist.Name})
			}
			if !page.HasMore {
				break
			}
			offset += len(page.Items)
		}
	}
	if input.Scope == "artists" {
		return targets, nil
	}
	tracks, err := s.catalogTracks(ctx, identity)
	if err != nil {
		return nil, err
	}
	overrides, err := s.db.TrackOverrides(ctx)
	if err != nil {
		return nil, err
	}
	overlay := &albumOverlay{tracks: make(map[string][]model.Track), changed: make(map[string]bool)}
	for index, original := range tracks {
		track := original
		overrides[track.ID].Apply(&track)
		tracks[index] = track
		if original.AlbumID != track.AlbumID {
			overlay.changed[original.AlbumID], overlay.changed[track.AlbumID] = true, true
		}
		overlay.tracks[track.AlbumID] = append(overlay.tracks[track.AlbumID], track)
	}
	if input.Scope == "all" || input.Scope == "albums" {
		var albums []model.Album
		for offset := 0; ; {
			page, err := s.engine.Albums(ctx, auth, "alphabeticalByName", offset, 250)
			if err != nil {
				return nil, err
			}
			albums = append(albums, page.Items...)
			if !page.HasMore {
				break
			}
			offset += len(page.Items)
		}
		created, err := s.db.CreatedAlbums(ctx, identity.User.Name)
		if err != nil {
			return nil, err
		}
		for index := range created {
			created[index] = overlay.summary(created[index])
		}
		for _, album := range overlay.merge(albums, created) {
			targets = append(targets, metadataTarget{Kind: "album", ID: album.ID, Title: album.Title, Artist: album.Artist, Year: album.Year})
		}
	}
	if input.Scope == "albums" {
		return targets, nil
	}
	if input.Scope == "albumTracks" {
		tracks = overlay.tracks[input.AlbumID]
	}
	slices.SortStableFunc(tracks, func(a, b model.Track) int { return strings.Compare(a.AlbumID, b.AlbumID) })
	for _, track := range tracks {
		artist := track.Artist
		if len(track.Artists) > 0 && track.Artists[0].Name != "" {
			artist = track.Artists[0].Name
		}
		targets = append(targets, metadataTarget{Kind: "track", ID: track.ID, Title: track.Title, Artist: artist, Track: track})
	}
	return targets, nil
}

var (
	errMetadataProvider = errors.New("repeated metadata provider failures")
	errMetadataCatalog  = errors.New("music catalog unavailable")
)

func (s *Server) fillMetadataJob(ctx context.Context, checkpoint metadataCheckpoint, identity store.Identity, plan []metadataTargetKey) error {
	job, release := checkpoint.Job, checkpoint.Release
	visible, err := s.metadataTargets(ctx, identity, job.metadataJobInput)
	if err != nil {
		return errors.Join(errMetadataCatalog, err)
	}
	if plan == nil {
		plan = make([]metadataTargetKey, 0, len(visible))
		for _, target := range visible {
			plan = append(plan, metadataTargetKey{target.Kind, target.ID})
		}
		if err := s.saveMetadataTargets(ctx, plan); err != nil {
			return err
		}
	}
	allowed := make(map[metadataTargetKey]metadataTarget, len(visible))
	for _, target := range visible {
		allowed[metadataTargetKey{target.Kind, target.ID}] = target
	}

	have := make(map[string]map[string]model.SourceMetadata, 3)
	for _, kind := range []string{"artist", "album", "track"} {
		values, err := s.db.CatalogMetadata(ctx, kind)
		if err != nil {
			return err
		}
		have[kind] = values
	}
	var releaseID string
	var releaseTracks []model.SourceMetadata
	var releaseError error
	failures := 0
	for _, key := range plan[job.Processed:] {
		if err := ctx.Err(); err != nil {
			return err
		}
		target, visible := allowed[key]
		if !visible {
			target = metadataTarget{Kind: key.Kind, ID: key.ID, Title: key.ID}
			if _, err := s.advanceMetadataJob(ctx, target, "unmatched", model.SourceMetadata{}); err != nil {
				return err
			}
			continue
		}
		if _, exists := have[target.Kind][target.ID]; exists {
			if _, err := s.advanceMetadataJob(ctx, target, "existing", model.SourceMetadata{}); err != nil {
				return err
			}
			continue
		}
		var candidate model.SourceMetadata
		var releaseEntry model.SourceMetadata
		var parent model.SourceMetadata
		var reason string
		if target.Kind == "track" {
			parent = release
			if job.Scope != "albumTracks" {
				parent = have["album"][target.Track.AlbumID]
			}
			if s.matchesProvider(parent) {
				if releaseID != parent.ID {
					releaseTracks, releaseError = s.metadata.AlbumTracks(ctx, parent.ID)
					releaseID = parent.ID
				}
				if releaseError != nil && !errors.Is(releaseError, errMetadataNotFound) {
					err = releaseError
				}
				candidate, reason = pickMetadata(releaseTracks, func(value model.SourceMetadata) bool {
					return trackMetadataMatch(target.Track, value, true)
				})
				releaseEntry = candidate
			}
			if err == nil && reason != "ambiguous" && candidate.ID == "" && job.Scope != "albumTracks" {
				candidate, reason, err = s.findTrackMetadata(ctx, target)
			}
		} else {
			var candidates []model.SourceMetadata
			candidates, err = s.metadata.Search(ctx, target.Kind, target.Title, target.Artist)
			candidate, reason = pickMetadata(candidates, func(value model.SourceMetadata) bool {
				return sameMetadataName(target.Title, value.Title) && (target.Kind == "artist" ||
					(sameMetadataName(target.Artist, value.Artist) && (target.Year <= 0 || value.Year() <= 0 || target.Year == value.Year())))
			})
		}
		if err == nil && candidate.ID != "" {
			candidate, err = s.metadata.Lookup(ctx, target.Kind, candidate.ID)
			if err == nil && releaseEntry.ID != "" {
				candidate.Album = parent.Title
				if parent.Date != "" {
					candidate.Date = parent.Date
				}
				if parent.ImageURL != "" {
					candidate.ImageURL = parent.ImageURL
				}
				if parent.Genre != "" {
					candidate.Genre = parent.Genre
				}
				candidate.TrackNumber, candidate.DiscNumber = releaseEntry.TrackNumber, releaseEntry.DiscNumber
			}
		}
		if errors.Is(err, errMetadataNotFound) {
			err, reason = nil, "unmatched"
		}
		if err != nil {
			s.log.Debug("Metadata provider lookup failed", "kind", target.Kind, "error", err)
			if _, saveErr := s.advanceMetadataJob(ctx, target, "error", model.SourceMetadata{}); saveErr != nil {
				return saveErr
			}
			failures++
			if errors.Is(err, errMetadataBusy) || failures >= 3 {
				return errors.Join(errMetadataProvider, err)
			}
			err = nil
			continue
		}
		failures = 0
		if reason != "" {
			candidate = model.SourceMetadata{}
		} else if candidate.ID == "" {
			reason = "unmatched"
		}
		saved, err := s.advanceMetadataJob(ctx, target, reason, candidate)
		if err != nil {
			return err
		}
		if saved {
			have[target.Kind][target.ID] = candidate
		}
	}
	return nil
}

func (s *Server) findTrackMetadata(ctx context.Context, target metadataTarget) (model.SourceMetadata, string, error) {
	for _, tag := range target.Track.ISRCs {
		value, err := s.metadata.TrackByISRC(ctx, tag)
		if err != nil && !errors.Is(err, errMetadataNotFound) {
			return model.SourceMetadata{}, "", err
		}
		if value.ID != "" && trackMetadataMatch(target.Track, value, false) {
			return value, "", nil
		}
	}
	candidates, err := s.metadata.Search(ctx, "track", target.Title, target.Artist)
	value, reason := pickMetadata(candidates, func(value model.SourceMetadata) bool {
		return trackMetadataMatch(target.Track, value, false)
	})
	return value, reason, err
}

func (job *metadataJob) record(target metadataTarget, reason string) {
	job.Processed++
	switch reason {
	case "updated":
		job.Updated++
	case "existing":
		job.Existing++
	case "unmatched":
		job.Unmatched++
	case "ambiguous":
		job.Ambiguous++
	case "error":
		job.Errors++
	}
	if reason != "updated" && reason != "existing" && len(job.Issues) < 40 {
		job.Issues = append(job.Issues, metadataIssue{Kind: target.Kind, ID: target.ID, Title: target.Title, Reason: reason})
	}
}
