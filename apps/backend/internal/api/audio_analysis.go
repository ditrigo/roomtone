package api

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"roomtone/internal/audio"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

type analysisSource struct {
	ID          string `json:"id"`
	LibraryID   int    `json:"libraryId"`
	LibraryPath string `json:"libraryPath"`
	Path        string `json:"path"`
	Missing     bool   `json:"missing"`
}

func (s *Server) analyzeLibraries(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := s.scanAudio(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("audio analysis delayed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.analysisWake:
		}
	}
}

func (s *Server) scanAudio(ctx context.Context) error {
	roots := map[string]*os.Root{}
	for upstream, dir := range map[string]string{"/music": s.config.ExternalMusicDir, "/imports": s.config.ImportDir} {
		if dir == "" {
			continue
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			s.log.Warn("audio library unavailable", "library", upstream, "error", err)
			continue
		}
		defer root.Close()
		roots[upstream] = root
	}
	if err := s.discoverAudio(ctx, roots); err != nil && ctx.Err() == nil {
		s.log.Warn("audio catalog discovery delayed", "error", err)
	}
	for name, root := range roots {
		for ctx.Err() == nil {
			tasks, err := s.db.DueAnalysis(ctx, name, time.Now())
			if err != nil {
				return err
			}
			if len(tasks) == 0 {
				break
			}
			for _, task := range tasks {
				if err := s.measureTask(ctx, root, task); err != nil {
					return err
				}
			}
		}
	}
	return ctx.Err()
}

func (s *Server) discoverAudio(ctx context.Context, roots map[string]*os.Root) error {
	sessions, err := s.db.CatalogSessions(ctx, false)
	if err != nil {
		return err
	}
	scanned := map[string]bool{}
accounts:
	for _, identity := range sessions {
		session, err := s.engine.NativeLogin(ctx, credentials(identity))
		if err != nil {
			continue
		}
		var libraries []struct {
			ID   int    `json:"id"`
			Path string `json:"path"`
		}
		if err := s.engine.NativeRequest(ctx, "GET", "/api/library", session.Token, nil, &libraries); err != nil && session.IsAdmin {
			return err
		}
		rootNames := map[int]string{}
		for _, library := range libraries {
			rootNames[library.ID] = library.Path
		}
		for offset := 0; ; offset += 200 {
			var songs []analysisSource
			endpoint := fmt.Sprintf("/api/song?_sort=id&_order=ASC&_start=%d&_end=%d", offset, offset+200)
			err := s.engine.NativeRequest(ctx, "GET", endpoint, session.Token, nil, &songs)
			if err != nil {
				if navidrome.NativeStatus(err, 401, 403) {
					continue accounts
				}
				return err
			}
			var tasks []store.AnalysisTask
			for _, song := range songs {
				if err := ctx.Err(); err != nil {
					return err
				}
				if song.Missing || scanned[song.ID] {
					continue
				}
				name := rootNames[song.LibraryID]
				if roots[name] == nil {
					name = song.LibraryPath
				}
				root := roots[name]
				if root == nil || !filepath.IsLocal(song.Path) {
					continue
				}
				scanned[song.ID] = true
				task := store.AnalysisTask{ID: song.ID, Root: name, Path: song.Path}
				stat, err := root.Stat(song.Path)
				if err == nil && stat.Mode().IsRegular() {
					// Retain the existing signature so measurements made before this release remain valid.
					task.Stamp = fmt.Sprintf("%d:%s:%d:%d", song.LibraryID, song.Path, stat.Size(), stat.ModTime().UnixNano())
				} else {
					task.Error = "source_unavailable"
				}
				tasks = append(tasks, task)
			}
			if len(tasks) > 0 {
				if err := s.db.QueueAnalysis(ctx, tasks); err != nil {
					return err
				}
			}
			if len(songs) < 200 {
				break
			}
		}
		if session.IsAdmin {
			for name := range roots {
				if err := s.db.PruneAnalysis(ctx, name, scanned); err != nil {
					return err
				}
			}
			break
		}
	}
	return nil
}

func (s *Server) measureTask(ctx context.Context, root *os.Root, task store.AnalysisTask) error {
	file, err := root.OpenFile(task.Path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return s.db.FailAnalysis(ctx, task, "source_unavailable", time.Now().Add(5*time.Minute))
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		return s.db.FailAnalysis(ctx, task, "source_unavailable", time.Now().Add(5*time.Minute))
	}
	if !strings.HasSuffix(task.Stamp, fmt.Sprintf(":%d:%d", stat.Size(), stat.ModTime().UnixNano())) {
		return s.db.FailAnalysis(ctx, task, "source_changed", time.Now().Add(5*time.Minute))
	}
	work, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	result, err := audio.Measure(work, file)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		s.log.Warn("audio analysis failed", "track", task.ID, "error", err)
		return s.db.FailAnalysis(ctx, task, "decode_failed", time.Now().Add(15*time.Minute))
	}
	return s.db.CompleteAnalysis(ctx, task, result)
}
