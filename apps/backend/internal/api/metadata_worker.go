package api

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"roomtone/internal/model"
	"roomtone/internal/store"
)

func (s *Server) startMetadataWorker(ctx context.Context) {
	jobs := &s.metadataJobs
	jobs.wake = make(chan struct{}, 1)
	report, targets, err := s.db.MetadataJob(ctx)
	if err == nil && len(report) != 0 {
		err = json.Unmarshal(report, &jobs.current)
	}
	if err == nil && len(targets) != 0 {
		err = json.Unmarshal(targets, &jobs.targets)
	}
	if err == nil && jobs.current != nil && (jobs.current.Job.Processed < 0 || jobs.current.Job.Processed > len(jobs.targets)) {
		err = errors.New("invalid saved metadata job progress")
	}
	if err != nil {
		jobs.loadErr = err
		s.log.Error("Cannot load the metadata job", "error", err)
		return
	}
	go s.metadataWorker(ctx)
}

func (s *Server) metadataWorker(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		s.resumeMetadataJob(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.metadataJobs.wake:
		case <-ticker.C:
		}
	}
}

func (s *Server) resumeMetadataJob(ctx context.Context) {
	jobs := &s.metadataJobs
	jobs.mu.Lock()
	if !activeMetadataJob(jobs.current) {
		jobs.mu.Unlock()
		return
	}
	checkpoint := *jobs.current
	jobs.mu.Unlock()

	if s.metadata == nil || checkpoint.Provider != s.config.Metadata.ID {
		s.waitMetadataJob(ctx, checkpoint.Job.ID, "metadata_waiting_provider")
		return
	}
	admins, err := s.db.CatalogSessions(ctx, true)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Warn("Cannot resume the metadata job", "error", err)
		}
		return
	}
	index := slices.IndexFunc(admins, func(identity store.Identity) bool { return identity.User.Name == checkpoint.Owner })
	if index < 0 {
		s.waitMetadataJob(ctx, checkpoint.Job.ID, "metadata_waiting_owner")
		return
	}

	jobs.mu.Lock()
	if !activeMetadataJob(jobs.current) || jobs.current.Job.ID != checkpoint.Job.ID {
		jobs.mu.Unlock()
		return
	}
	checkpoint.Job.State, checkpoint.Job.Error = "running", ""
	if err := s.saveMetadataReport(ctx, &checkpoint); err != nil {
		jobs.mu.Unlock()
		if ctx.Err() == nil {
			s.log.Warn("Cannot resume the metadata job", "error", err)
		}
		return
	}
	work, cancel := context.WithCancel(ctx)
	jobs.current, jobs.cancel = &checkpoint, cancel
	plan := jobs.targets
	jobs.mu.Unlock()

	err = s.fillMetadataJob(work, checkpoint, admins[index], plan)
	cancel()
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	jobs.cancel = nil
	// A shutdown leaves the last committed checkpoint ready to resume. An
	// operator cancellation is recorded before the running context is cancelled.
	if ctx.Err() != nil || jobs.current.Job.State == "cancelled" {
		return
	}
	next := *jobs.current
	next.Job.State = "completed"
	if err != nil {
		s.log.Warn("Catalog metadata job failed", "error", err)
		next.Job.State, next.Job.Error = "failed", "metadata_job_failed"
		if errors.Is(err, errMetadataCatalog) {
			next.Job.State, next.Job.Error = "waiting", "metadata_waiting_catalog"
		} else if errors.Is(err, errMetadataBusy) || errors.Is(err, errMetadataProvider) {
			next.Job.Error = "metadata_unavailable"
		}
	}
	if err := s.saveMetadataReport(ctx, &next); err != nil {
		s.log.Warn("Cannot finish the metadata job", "error", err)
		return
	}
	jobs.current = &next
}

func (s *Server) waitMetadataJob(ctx context.Context, id, reason string) {
	jobs := &s.metadataJobs
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if !activeMetadataJob(jobs.current) || jobs.current.Job.ID != id || jobs.current.Job.Error == reason {
		return
	}
	next := *jobs.current
	next.Job.State, next.Job.Error = "waiting", reason
	if err := s.saveMetadataReport(ctx, &next); err != nil {
		if ctx.Err() == nil {
			s.log.Warn("Cannot save metadata job status", "error", err)
		}
		return
	}
	jobs.current = &next
}

func (s *Server) saveMetadataReport(ctx context.Context, checkpoint *metadataCheckpoint) error {
	data, err := json.Marshal(checkpoint)
	if err != nil {
		return err
	}
	return s.db.SaveMetadataReport(ctx, data)
}

func (s *Server) saveMetadataTargets(ctx context.Context, targets []metadataTargetKey) error {
	data, err := json.Marshal(targets)
	if err != nil {
		return err
	}
	jobs := &s.metadataJobs
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	next := *jobs.current
	next.Job.Total = len(targets)
	report, err := json.Marshal(&next)
	if err != nil {
		return err
	}
	if err := s.db.SaveMetadataPlan(ctx, report, data); err != nil {
		return err
	}
	jobs.current, jobs.targets = &next, targets
	return nil
}

func (s *Server) advanceMetadataJob(ctx context.Context, target metadataTarget, reason string, candidate model.SourceMetadata) (bool, error) {
	jobs := &s.metadataJobs
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	next := *jobs.current
	next.Job.Issues = slices.Clone(next.Job.Issues)
	var updated bool
	err := s.db.SaveMetadataMatch(ctx, target.Kind, target.ID, candidate, func(saved bool) ([]byte, error) {
		updated = saved
		if candidate.ID != "" {
			reason = "existing"
			if saved {
				reason = "updated"
			}
		}
		next.Job.record(target, reason)
		return json.Marshal(&next)
	})
	if err == nil {
		jobs.current = &next
	}
	return updated, err
}
