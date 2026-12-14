package api

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

func (s *Server) media(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if s.deletedTrack(w, r, id) {
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "raw"
	}
	if format != "raw" && format != "mp3" {
		invalid(w, "Select original audio or MP3 compatibility mode.")
		return
	}
	bitrate := r.URL.Query().Get("bitrate")
	if bitrate != "" && (format != "mp3" || (bitrate != "96" && bitrate != "192")) {
		invalid(w, "Select a supported MP3 bitrate.")
		return
	}
	if format == "mp3" && bitrate == "" {
		bitrate = "192"
	}
	byteRange := r.Header.Get("Range")
	if byteRange != "" && (!strings.HasPrefix(byteRange, "bytes=") || len(byteRange) > 96 || strings.Contains(byteRange, ",")) {
		problem(w, http.StatusRequestedRangeNotSatisfiable, "invalid_range", "Request a single byte range.")
		return
	}
	auth := credentials(identity)
	resp, err := s.engine.Media(r.Context(), auth, id, format, bitrate, byteRange)
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	if match := r.Header.Get("If-Range"); byteRange != "" && match != "" &&
		resp.StatusCode == http.StatusPartialContent && match != resp.Header.Get("ETag") && match != resp.Header.Get("Last-Modified") {
		resp.Body.Close()
		resp, err = s.engine.Media(r.Context(), auth, id, format, bitrate, "")
		if err != nil {
			s.upstream(w, r, err)
			return
		}
	}
	s.copyMedia(w, r, resp, identity.User.Name)
}

func (s *Server) artwork(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	size := r.URL.Query().Get("size")
	if size == "" {
		size = "320"
	}
	if size != "96" && size != "320" && size != "640" && size != "960" {
		invalid(w, "Select an available artwork size.")
		return
	}
	if strings.HasPrefix(id, "rtcover-") {
		pixels, _ := strconv.Atoi(size)
		s.overrideArtwork(w, r, identity, id, pixels)
		return
	}
	resp, err := s.engine.Artwork(r.Context(), credentials(identity), id, size, r.Header.Values("If-None-Match"))
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	s.copyMedia(w, r, resp, "")
}

func artworkCacheHeaders(header http.Header) {
	header.Set("Cache-Control", "private, max-age=300")
	header.Add("Vary", "Cookie, Authorization")
}

func (s *Server) copyMedia(w http.ResponseWriter, r *http.Request, resp *http.Response, username string) {
	image := username == ""
	defer resp.Body.Close()
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType == "application/json" {
		err := navidrome.BinaryError(resp.Body)
		if err == nil {
			err = errors.New("OpenSubsonic returned metadata instead of media")
		}
		s.upstream(w, r, err)
		return
	}
	if !image && resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		if contentRange := resp.Header.Get("Content-Range"); contentRange != "" {
			w.Header().Set("Content-Range", contentRange)
		}
		problem(w, http.StatusRequestedRangeNotSatisfiable, "invalid_range", "The requested range is outside this file.")
		return
	}
	if resp.StatusCode == http.StatusNotFound {
		problem(w, http.StatusNotFound, "not_found", "This media was not found.")
		return
	}
	notModified := image && resp.StatusCode == http.StatusNotModified
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent && !notModified {
		s.upstream(w, r, errors.New("unexpected media response status"))
		return
	}
	if image {
		if !notModified && (!strings.HasPrefix(mediaType, "image/") || mediaType == "image/svg+xml") {
			problem(w, http.StatusNotFound, "artwork_unavailable", "Artwork is unavailable.")
			return
		}
		artworkCacheHeaders(w.Header())
	} else if !strings.HasPrefix(mediaType, "audio/") && mediaType != "application/octet-stream" &&
		mediaType != "application/ogg" && mediaType != "video/mp4" && mediaType != "video/x-matroska" {
		s.upstream(w, r, errors.New("unexpected audio content type"))
		return
	}
	for _, header := range []string{"Content-Type", "Content-Range", "Content-Length", "Accept-Ranges", "ETag", "Last-Modified"} {
		if value := resp.Header.Get(header); value != "" {
			w.Header().Set(header, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead && !notModified {
		n, err := io.Copy(w, resp.Body)
		if !image && n > 0 {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
			defer cancel()
			if recordErr := s.db.RecordAudioTraffic(ctx, username, time.Now(), n); recordErr != nil {
				s.log.Warn("audio traffic could not be recorded", "error", recordErr)
			}
		}
		if err != nil && !errors.Is(r.Context().Err(), context.Canceled) {
			s.log.Warn("media transfer interrupted", "route", r.Pattern, "error", err)
			panic(http.ErrAbortHandler)
		}
	}
}
