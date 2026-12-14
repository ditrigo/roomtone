package api

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

const maxImportSize = 1 << 30

var (
	importID      = regexp.MustCompile(`^[a-f0-9]{64}$`)
	audioDemuxers = map[string]string{
		".aac": "aac", ".aiff": "aiff", ".alac": "mov", ".flac": "flac",
		".m4a": "mov", ".mp3": "mp3", ".oga": "ogg", ".ogg": "ogg",
		".opus": "ogg", ".wav": "wav", ".wma": "asf", ".wv": "wv",
	}
)

func (s *Server) uploadMusic(w http.ResponseWriter, r *http.Request, _ store.Identity) {
	if s.imports == nil {
		problem(w, http.StatusServiceUnavailable, "import_unavailable", "Music uploads are unavailable on this server.")
		return
	}
	select {
	case s.imports.slots <- struct{}{}:
		defer func() { <-s.imports.slots }()
	default:
		w.Header().Set("Retry-After", "5")
		problem(w, http.StatusServiceUnavailable, "import_busy", "Too many uploads are active. Try again shortly.")
		return
	}
	staging := filepath.Join(s.imports.dir, ".staging")
	if err := os.MkdirAll(staging, 0o700); err != nil {
		s.importStorageError(w, err)
		return
	}
	temp, err := os.CreateTemp(staging, "upload-")
	if err != nil {
		s.importStorageError(w, err)
		return
	}
	defer os.Remove(temp.Name())
	defer temp.Close()

	item, demuxer, ok := s.receiveAudio(w, r, temp)
	if !ok {
		return
	}
	if err := temp.Close(); err != nil {
		s.importStorageError(w, err)
		return
	}

	// Content already accepted and decoded can be retried without decoding again.
	record, err := s.db.MusicImport(r.Context(), item.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.failed(w, r, err)
		return
	}
	if !record.Published {
		if err := s.validateAudio(r.Context(), temp.Name(), demuxer); err != nil {
			if r.Context().Err() != nil {
				return
			}
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				problem(w, http.StatusUnprocessableEntity, "invalid_audio", "This file is damaged or contains no playable audio.")
			} else {
				s.log.Warn("audio validation unavailable", "error", err)
				problem(w, http.StatusServiceUnavailable, "import_unavailable", "Audio validation is temporarily unavailable.")
			}
			return
		}
	}
	// A session may be revoked while a slow body is being received.
	s.auth(adminOnly(func(w http.ResponseWriter, r *http.Request, current store.Identity) {
		s.finishUpload(w, r, current, item, temp.Name())
	}))(w, r)
}

func (s *Server) finishUpload(w http.ResponseWriter, r *http.Request, identity store.Identity, item store.MusicImport, temp string) {
	if _, err := s.imports.ensureLibrary(r.Context(), credentials(identity)); err != nil {
		s.log.Warn("import library setup failed", "error", err)
		if navidrome.NativeStatus(err, http.StatusForbidden, http.StatusUnauthorized) {
			problem(w, http.StatusForbidden, "import_library_unavailable", "A music server administrator must initialize the import library.")
		} else {
			problem(w, http.StatusServiceUnavailable, "import_unavailable", "The music server could not open the managed library. Check its storage and connection.")
		}
		return
	}

	playlist := r.URL.Query().Get("playlistId")
	if playlist != "" {
		if !identifier.MatchString(playlist) || r.URL.Query().Get("albumId") != "" {
			invalid(w, "Select a valid playlist.")
			return
		}
		if _, ok := s.ownedPlaylist(w, r, identity, playlist); !ok {
			return
		}
	}
	if id := r.URL.Query().Get("albumId"); id != "" {
		if !s.registerTarget(w, r, identity, id) {
			return
		}
		item.TargetAlbum = id
	}
	result, duplicate, err := s.imports.publish(r.Context(), item, temp)
	if err != nil {
		if r.Context().Err() == nil {
			s.importStorageError(w, err)
		}
		return
	}
	if playlist != "" {
		if err := s.db.QueueImportPlaylist(r.Context(), item.ID, identity.User.Name, playlist); err != nil {
			s.importStorageError(w, err)
			return
		}
		result.PlaylistStatus = "pending"
	}
	status := http.StatusCreated
	if duplicate {
		status = http.StatusOK
		result.Duplicate = true
	}
	s.imports.wakeWorker()
	respond(w, status, result)
}

type uploadBody struct {
	io.ReadCloser
	controller *http.ResponseController
	until      time.Time
}

func (b uploadBody) Read(buf []byte) (int, error) {
	deadline := time.Now().Add(45 * time.Second)
	if b.until.Before(deadline) {
		deadline = b.until
	}
	_ = b.controller.SetReadDeadline(deadline)
	return b.ReadCloser.Read(buf)
}

func (s *Server) receiveAudio(w http.ResponseWriter, r *http.Request, temp *os.File) (store.MusicImport, string, bool) {
	var item store.MusicImport
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "multipart/form-data" {
		problem(w, http.StatusUnsupportedMediaType, "invalid_content_type", "Send one audio file in a multipart request.")
		return item, "", false
	}
	const maxBody = maxImportSize + 64<<10
	if r.ContentLength > maxBody {
		importTooLarge(w)
		return item, "", false
	}
	controller := http.NewResponseController(w)
	defer controller.SetReadDeadline(time.Time{})
	r.Body = http.MaxBytesReader(w, uploadBody{
		ReadCloser: r.Body, controller: controller, until: time.Now().Add(2 * time.Hour),
	}, maxBody)
	reader, err := r.MultipartReader()
	if err != nil {
		invalid(w, "The multipart request is invalid.")
		return item, "", false
	}
	part, err := reader.NextRawPart()
	if err != nil {
		s.uploadReadError(w, r, err)
		return item, "", false
	}
	name := strings.TrimSpace(filepath.Base(strings.ReplaceAll(part.FileName(), `\`, "/")))
	ext := strings.ToLower(filepath.Ext(name))
	demuxer, supported := audioDemuxers[ext]
	if part.FormName() != "file" || !utf8.ValidString(name) || len(name) > 200 ||
		!cleanLabel(name, 200) || strings.HasPrefix(name, ".") {
		invalid(w, "Choose an audio file with a valid file name.")
		return item, "", false
	}
	if !supported {
		problem(w, http.StatusUnsupportedMediaType, "unsupported_audio", "This audio file type is not supported.")
		return item, "", false
	}

	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(temp, hash), io.LimitReader(part, maxImportSize+1))
	if err != nil {
		s.uploadReadError(w, r, err)
		return item, "", false
	}
	if size > maxImportSize {
		importTooLarge(w)
		return item, "", false
	}
	if size == 0 {
		problem(w, http.StatusUnprocessableEntity, "invalid_audio", "This audio file is empty.")
		return item, "", false
	}
	if _, err := reader.NextRawPart(); err == nil {
		invalid(w, "Send one audio file per request.")
		return item, "", false
	} else if err != io.EOF {
		s.uploadReadError(w, r, err)
		return item, "", false
	}
	if err := temp.Sync(); err != nil {
		s.importStorageError(w, err)
		return item, "", false
	}
	id := hex.EncodeToString(hash.Sum(nil))
	item.ID = id
	item.Path = filepath.Join(id[:2], id, name[:len(name)-len(ext)]+ext)
	item.FileName = name
	item.CreatedAt = time.Now().UTC()
	item.IndexSince = item.CreatedAt
	return item, demuxer, true
}

func (s *Server) validateAudio(ctx context.Context, path, demuxer string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-xerror", "-err_detect", "explode",
		"-max_alloc", "67108864", "-threads", "1", "-protocol_whitelist", "file",
		"-f", demuxer, "-i", path, "-map", "0:a:0", "-abort_on", "empty_output", "-f", "null", "-").Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func importTooLarge(w http.ResponseWriter) {
	problem(w, http.StatusRequestEntityTooLarge, "body_too_large", "Choose an audio file no larger than 1 GiB.")
}

func (s *Server) uploadReadError(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	var fileError *os.PathError
	switch {
	case r.Context().Err() != nil:
	case errors.As(err, &tooLarge):
		importTooLarge(w)
	case errors.As(err, &fileError):
		s.importStorageError(w, err)
	default:
		problem(w, http.StatusBadRequest, "upload_interrupted", "The upload did not finish. Send this file again.")
	}
}

func (s *Server) importStorageError(w http.ResponseWriter, err error) {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) || store.IsStorageFull(err) {
		problem(w, http.StatusInsufficientStorage, "storage_full", "The server has no room for this upload.")
		return
	}
	s.log.Error("music import storage unavailable", "error", err)
	problem(w, http.StatusServiceUnavailable, "import_unavailable", "The server's upload storage is temporarily unavailable.")
}

func (s *Server) getImport(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	item, ok := s.readImport(w, r)
	if ok {
		if playlist := r.URL.Query().Get("playlistId"); playlist != "" {
			status, err := s.db.ImportPlaylistStatus(r.Context(), item.ID, identity.User.Name, playlist)
			if err != nil {
				s.failed(w, r, err)
				return
			}
			item.PlaylistStatus = status
		}
		respond(w, http.StatusOK, item.ImportResult)
	}
}

func (s *Server) readImport(w http.ResponseWriter, r *http.Request) (store.MusicImport, bool) {
	id := r.PathValue("id")
	if !importID.MatchString(id) {
		invalid(w, "This import identifier is invalid.")
		return store.MusicImport{}, false
	}
	item, err := s.db.MusicImport(r.Context(), id)
	if err == nil && !item.Published {
		err = sql.ErrNoRows
	}
	if err != nil {
		s.failed(w, r, err)
		return store.MusicImport{}, false
	}
	return item, true
}

func (s *Server) retryImport(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	item, ok := s.readImport(w, r)
	if !ok {
		return
	}
	if s.imports == nil {
		problem(w, http.StatusServiceUnavailable, "import_unavailable", "Music uploads are unavailable on this server.")
		return
	}
	if item.ErrorCode != "" {
		if _, err := s.imports.ensureLibrary(r.Context(), credentials(identity)); err != nil {
			s.upstream(w, r, err)
			return
		}
		if err := s.db.RetryImport(r.Context(), item.ID); err != nil {
			s.failed(w, r, err)
			return
		}
		s.imports.wakeWorker()
	}
	s.getImport(w, r, identity)
}

func (s *Server) listImports(w http.ResponseWriter, r *http.Request, _ store.Identity) {
	offset, limit, ok := pagination(w, r, 30)
	if !ok {
		return
	}
	items, err := s.db.RecentImports(r.Context(), offset, limit)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, items)
}
