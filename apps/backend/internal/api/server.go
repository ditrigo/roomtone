// Package api implements the versioned Roomtone HTTP API and hosts the built Web app.
package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"roomtone/internal/config"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

type Server struct {
	analysisWake chan struct{}
	imports      *importManager
	db           *store.Store
	metadata     metadataProvider
	metadataJobs metadataJobs
	discoveries  artistDiscoveries
	engine       *navidrome.Client
	log          *slog.Logger
	config       config.Config
	pairs        pairings
	rate         loginLimiter
	playlists    sync.Mutex
	artworkSlots chan struct{}
}

type signedIn func(http.ResponseWriter, *http.Request, store.Identity)

func New(ctx context.Context, db *store.Store, engine *navidrome.Client, logger *slog.Logger, cfg config.Config) http.Handler {
	s := &Server{db: db, metadata: newHTTPMetadata(cfg.Metadata), engine: engine, log: logger, config: cfg,
		artworkSlots: make(chan struct{}, 2)}
	s.startMetadataWorker(ctx)
	if cfg.ExternalMusicDir != "" || cfg.ImportDir != "" {
		s.analysisWake = make(chan struct{}, 1)
		go s.analyzeLibraries(ctx)
	}
	if cfg.ImportDir != "" {
		s.imports = newImportManager(ctx, cfg.ImportDir, db, engine, logger, s.analysisWake, &s.playlists)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/imports", s.auth(adminOnly(s.uploadMusic)))
	mux.HandleFunc("GET /api/v1/imports", s.auth(adminOnly(s.listImports)))
	mux.HandleFunc("GET /api/v1/imports/{id}", s.auth(adminOnly(s.getImport)))
	mux.HandleFunc("POST /api/v1/imports/{id}/retry", s.auth(adminOnly(s.retryImport)))

	mux.HandleFunc("GET /healthz", s.live)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /api/v1/server", s.serverInfo)
	mux.HandleFunc("POST /api/v1/session", s.signIn(false))
	mux.HandleFunc("POST /api/v1/session/native", s.signIn(true))
	s.registerPairing(mux)
	mux.HandleFunc("GET /api/v1/session", s.auth(s.currentSession))
	mux.HandleFunc("DELETE /api/v1/session", s.auth(s.signOut))
	mux.HandleFunc("GET /api/v1/sessions", s.auth(s.sessions))
	mux.HandleFunc("DELETE /api/v1/sessions/{id}", s.auth(s.revoke))
	mux.HandleFunc("GET /api/v1/mixes/{kind}", s.auth(s.personalMix))
	mux.HandleFunc("GET /api/v1/home", s.auth(s.home))
	mux.HandleFunc("POST /api/v1/albums", s.auth(adminOnly(s.newAlbum)))
	mux.HandleFunc("POST /api/v1/albums/{id}/tracks", s.auth(adminOnly(s.assignAlbum)))
	mux.HandleFunc("GET /api/v1/albums", s.auth(s.albums))
	mux.HandleFunc("GET /api/v1/albums/{id}", s.auth(s.album))
	mux.HandleFunc("GET /api/v1/artists", s.auth(s.artists))
	mux.HandleFunc("GET /api/v1/artists/{id}", s.auth(s.artist))
	mux.HandleFunc("GET /api/v1/artists/{id}/discover", s.auth(s.artistDiscovery))
	mux.HandleFunc("GET /api/v1/tracks", s.auth(s.trackCatalog))
	mux.HandleFunc("GET /api/v1/tracks/selection", s.auth(s.playSelection))
	mux.HandleFunc("GET /api/v1/tracks/recent", s.auth(s.recentlyImportedTracks))
	mux.HandleFunc("GET /api/v1/tracks/duplicates", s.auth(s.duplicates))
	mux.HandleFunc("GET /api/v1/tracks/{id}/similar", s.auth(s.similarTracks))
	mux.HandleFunc("GET /api/v1/tracks/{id}", s.auth(s.track))
	mux.HandleFunc("DELETE /api/v1/tracks/{id}", s.auth(adminOnly(s.removeTrack)))
	mux.HandleFunc("GET /api/v1/admin/metadata/{kind}", s.auth(adminOnly(s.searchMetadata)))
	mux.HandleFunc("GET /api/v1/admin/metadata/{kind}/preview/{sourceId}", s.auth(adminOnly(s.previewMetadata)))
	mux.HandleFunc("PUT /api/v1/admin/metadata/{kind}/{id}", s.auth(adminOnly(s.saveMetadata)))
	mux.HandleFunc("DELETE /api/v1/admin/metadata/{kind}/{id}", s.auth(adminOnly(s.saveMetadata)))
	mux.HandleFunc("POST /api/v1/admin/metadata-jobs", s.auth(adminOnly(s.startMetadataJob)))
	mux.HandleFunc("GET /api/v1/admin/metadata-jobs", s.auth(adminOnly(s.getMetadataJob)))
	mux.HandleFunc("DELETE /api/v1/admin/metadata-jobs/{id}", s.auth(adminOnly(s.stopMetadataJob)))
	mux.HandleFunc("PUT /api/v1/tracks/{id}/metadata", s.auth(adminOnly(s.editTrackMetadata)))
	mux.HandleFunc("DELETE /api/v1/tracks/{id}/metadata", s.auth(adminOnly(s.editTrackMetadata)))
	mux.HandleFunc("PUT /api/v1/tracks/{id}/artwork", s.auth(adminOnly(s.editTrackArtwork)))
	mux.HandleFunc("DELETE /api/v1/tracks/{id}/artwork", s.auth(adminOnly(s.editTrackArtwork)))
	mux.HandleFunc("GET /api/v1/search", s.auth(s.search))
	mux.HandleFunc("GET /api/v1/favorites", s.auth(s.favorites))
	mux.HandleFunc("PUT /api/v1/favorites/{kind}/{id}", s.auth(s.favorite(true)))
	mux.HandleFunc("DELETE /api/v1/favorites/{kind}/{id}", s.auth(s.favorite(false)))
	mux.HandleFunc("GET /api/v1/playlists", s.auth(s.listPlaylists))
	mux.HandleFunc("POST /api/v1/playlists", s.auth(s.createPlaylist))
	mux.HandleFunc("GET /api/v1/playlists/{id}", s.auth(s.playlist))
	mux.HandleFunc("PATCH /api/v1/playlists/{id}", s.auth(s.renamePlaylist))
	mux.HandleFunc("PUT /api/v1/playlists/{id}/tracks", s.auth(s.replacePlaylistTracks))
	mux.HandleFunc("POST /api/v1/playlists/{id}/tracks", s.auth(s.appendPlaylistTracks))
	mux.HandleFunc("DELETE /api/v1/playlists/{id}", s.auth(s.deletePlaylist))
	mux.HandleFunc("GET /api/v1/media/{id}", s.auth(s.media))
	mux.HandleFunc("GET /api/v1/artwork/{id}", s.auth(s.artwork))
	mux.HandleFunc("GET /api/v1/playback", s.auth(s.playback))
	mux.HandleFunc("PUT /api/v1/playback", s.auth(s.savePlayback))
	mux.HandleFunc("PATCH /api/v1/playback", s.auth(s.savePlaybackProgress))
	mux.HandleFunc("GET /api/v1/history", s.auth(s.history))
	mux.HandleFunc("PUT /api/v1/history/{id}", s.auth(s.listen))
	mux.HandleFunc("GET /api/v1/stats", s.auth(s.stats))
	mux.HandleFunc("GET /api/v1/settings", s.auth(s.settings))
	mux.HandleFunc("PATCH /api/v1/settings", s.auth(s.updateSettings))
	mux.HandleFunc("GET /api/v1/admin/status", s.auth(adminOnly(s.serviceStatus)))
	mux.HandleFunc("GET /api/v1/admin/users", s.auth(adminOnly(s.users)))
	mux.HandleFunc("POST /api/v1/admin/users", s.auth(adminOnly(s.addUser)))
	mux.HandleFunc("PATCH /api/v1/admin/users/{name}", s.auth(adminOnly(s.updateUser)))
	web := spa(cfg.WebDir)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			problem(w, http.StatusNotFound, "not_found", "This API route does not exist.")
			return
		}
		web(w, r)
	})
	return s.middleware(mux)
}

func (s *Server) live(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		problem(w, http.StatusServiceUnavailable, "database_unavailable", "The database is unavailable.")
		return
	}
	if err := s.engine.Health(ctx); err != nil {
		problem(w, http.StatusServiceUnavailable, "engine_unavailable", "The music engine is unavailable.")
		return
	}
	s.live(w, r)
}

type problemBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func problem(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, problemBody{Code: code, Message: message})
}

func invalid(w http.ResponseWriter, message string) {
	problem(w, http.StatusBadRequest, "invalid_request", message)
}

func unauthorized(w http.ResponseWriter) {
	problem(w, http.StatusUnauthorized, "unauthorized", "Sign in to continue.")
}

func forbidden(w http.ResponseWriter) {
	problem(w, http.StatusForbidden, "forbidden", "You do not have access to this action.")
}

func (s *Server) failed(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows), navidrome.IsCode(err, 70):
		problem(w, http.StatusNotFound, "not_found", "This item was not found.")
	case errors.Is(err, store.ErrLastAdmin):
		problem(w, http.StatusConflict, "last_admin", "Roomtone needs at least one active administrator.")
	case errors.Is(err, store.ErrConflict):
		problem(w, http.StatusConflict, "conflict", "This item changed. Refresh and try again.")
	case errors.Is(err, store.ErrDisabled):
		unauthorized(w)
	case errors.Is(err, context.Canceled):
		return
	default:
		s.log.Error("database operation failed", "route", r.Pattern, "error", err)
		problem(w, http.StatusInternalServerError, "internal_error", "Something went wrong. Try again.")
	}
}

func (s *Server) upstream(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case navidrome.IsCode(err, 40, 41, 42, 43):
		problem(w, http.StatusUnauthorized, "engine_credentials", "Your music library credentials changed. Sign in again.")
	case navidrome.IsCode(err, 50):
		forbidden(w)
	case navidrome.IsCode(err, 70):
		problem(w, http.StatusNotFound, "not_found", "This item was not found in your library.")
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, context.DeadlineExceeded):
		problem(w, http.StatusGatewayTimeout, "engine_timeout", "The music library is taking too long to respond.")
	default:
		s.log.Warn("music engine request failed", "route", r.Pattern, "error", err)
		problem(w, http.StatusBadGateway, "engine_unavailable", "The music library is temporarily unavailable.")
	}
}

func body(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		problem(w, http.StatusUnsupportedMediaType, "invalid_content_type", "Send an application/json request.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			problem(w, http.StatusRequestEntityTooLarge, "body_too_large", "This request is too large.")
		} else {
			invalid(w, "The request contains invalid JSON or unexpected fields.")
		}
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		invalid(w, "The request must contain exactly one JSON value.")
		return false
	}
	return true
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:+-]{0,159}$`)

func pathID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !identifier.MatchString(id) {
		invalid(w, "This identifier is invalid.")
		return "", false
	}
	return id, true
}

func queryNumber(r *http.Request, key string, fallback, low, high int) (int, error) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, fmt.Errorf("%s must be between %d and %d", key, low, high)
	}
	return n, nil
}

func pagination(w http.ResponseWriter, r *http.Request, defaultLimit int) (int, int, bool) {
	offset, err := queryNumber(r, "offset", 0, 0, 1_000_000)
	if err != nil {
		invalid(w, err.Error())
		return 0, 0, false
	}
	limit, err := queryNumber(r, "limit", defaultLimit, 1, 100)
	if err != nil {
		invalid(w, err.Error())
		return 0, 0, false
	}
	return offset, limit, true
}

func credentials(identity store.Identity) navidrome.Credentials {
	return navidrome.Credentials{Username: identity.User.Name, Password: identity.Password}
}

type trackedWriter struct {
	http.ResponseWriter
	status int
}

func (w *trackedWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *trackedWriter) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.ResponseWriter.Write(b)
}

func (w *trackedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *Server) middleware(next http.Handler) http.Handler {
	imageSources := ""
	if len(s.config.Metadata.ImageOrigins) != 0 {
		imageSources = " " + strings.Join(s.config.Metadata.ImageOrigins, " ")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), autoplay=(self)")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; img-src 'self' data: blob:"+imageSources+"; media-src 'self'; style-src 'self'; font-src 'self'")
		w.Header().Set("Cache-Control", "no-store")
		if s.config.Secure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			client := r.Header.Get("X-Roomtone-Client")
			site := r.Header.Get("Sec-Fetch-Site")
			if (client != "web" && client != "android") || (site != "" && site != "same-origin" && site != "none") {
				forbidden(w)
				return
			}
		}
		tw := &trackedWriter{ResponseWriter: w}
		start := time.Now()
		defer func() {
			if tw.status >= 400 || (strings.HasPrefix(r.URL.Path, "/api/") && time.Since(start) > time.Second) {
				s.log.Info("http request", "route", r.Pattern, "method", r.Method, "status", tw.status, "duration_ms", time.Since(start).Milliseconds())
			}
		}()
		next.ServeHTTP(tw, r)
	})
}

func spa(dir string) http.HandlerFunc {
	web := os.DirFS(dir)
	files := http.FileServerFS(web)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		filename := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if filename != "" && filename != "index.html" {
			info, err := fs.Stat(web, filename)
			if err == nil && !info.IsDir() && !strings.HasPrefix(filename, ".") {
				if path.Ext(filename) == ".apk" {
					w.Header().Set("Content-Type", "application/vnd.android.package-archive")
					w.Header().Set("Content-Disposition", "attachment")
				}
				w.Header().Set("Cache-Control", "public, max-age=3600")
				if strings.HasPrefix(filename, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(filename, "assets/") || strings.Contains(path.Base(filename), ".") {
				http.NotFound(w, r)
				return
			}
		}
		http.ServeFile(w, r, path.Join(dir, "index.html"))
	}
}
