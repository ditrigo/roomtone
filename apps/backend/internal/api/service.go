package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"roomtone/internal/model"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

func (s *Server) serverInfo(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	state := "unavailable"
	switch setup, err := s.engine.NeedsOwner(ctx); {
	case err == nil && setup:
		state = "needs_owner"
	case err == nil:
		state = "ready"
	case s.engine.Health(ctx) == nil:
		state = "unknown"
	}
	info := struct {
		Service           string `json:"service"`
		Setup             string `json:"setup"`
		MetadataProvider  string `json:"metadataProvider,omitempty"`
		MetadataDiscovery bool   `json:"metadataDiscovery,omitempty"`
	}{"roomtone", state, s.config.Metadata.ID, s.config.Metadata.Discovery}
	respond(w, http.StatusOK, info)
}

type serviceStatus struct {
	State       string                `json:"state"`
	ExternalDir string                `json:"externalDirectory"`
	Reason      string                `json:"reason,omitempty"`
	Scan        *navidrome.ScanStatus `json:"scan,omitempty"`
	LastImport  *model.ImportResult   `json:"lastImport,omitempty"`
	Build       model.Build           `json:"build"`
	Storage     []diskStatus          `json:"storage"`
	Imports     store.ImportBacklog   `json:"imports"`
	Analysis    store.AnalysisStatus  `json:"analysis"`
}

type diskStatus struct {
	Area      string  `json:"area"`
	FreeBytes *uint64 `json:"freeBytes,omitempty"`
}

func diskSpace(area, directory string) diskStatus {
	result := diskStatus{Area: area}
	var stat syscall.Statfs_t
	if syscall.Statfs(directory, &stat) == nil {
		available := uint64(stat.Bavail) * uint64(stat.Bsize)
		result.FreeBytes = &available
	}
	return result
}

func externalDirectory(path string) string {
	if path == "" {
		return "unconfigured"
	}
	file, err := os.Open(path)
	if err != nil {
		return "unavailable"
	}
	defer file.Close()
	_, err = file.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return "empty"
	}
	if err != nil {
		return "unavailable"
	}
	return "readable"
}

func (s *Server) serviceStatus(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status := serviceStatus{ExternalDir: externalDirectory(s.config.ExternalMusicDir), Build: s.config.Build,
		Storage: []diskStatus{diskSpace("database", filepath.Dir(s.config.DBPath))}}
	if s.config.ImportDir != "" {
		status.Storage = append(status.Storage, diskSpace("imports", s.config.ImportDir))
	}
	var err error
	status.Imports, err = s.db.ImportBacklog(ctx)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	status.Analysis, err = s.db.AnalysisStatus(ctx)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	scanCtx, stopScan := context.WithTimeout(ctx, 3*time.Second)
	scan, err := s.engine.ScanStatus(scanCtx, credentials(identity))
	stopScan()
	switch {
	case navidrome.IsCode(err, 40, 41, 42, 43):
		status.State = "credentials_invalid"
	case err != nil:
		status.State = "unavailable"
		s.log.Warn("music service status unavailable", "error", err)
	case scan.Scanning:
		status.State = "scanning"
		status.Scan = &scan
	case scan.Error != "":
		status.State = "scan_error"
		status.Scan = &scan
		status.Reason = scan.Error
	case scan.LastScan.IsZero():
		status.State = "waiting"
		status.Scan = &scan
	case scan.Count == 0:
		status.State = "empty"
		status.Scan = &scan
	default:
		status.State = "ready"
		status.Scan = &scan
	}
	recent, err := s.db.RecentImports(r.Context(), 0, 1)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	if len(recent.Items) > 0 {
		status.LastImport = &recent.Items[0]
	}
	respond(w, http.StatusOK, status)
}
