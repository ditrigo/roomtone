package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"strconv"
	"strings"

	"github.com/disintegration/imaging"

	"roomtone/internal/store"
)

func (s *Server) overrideArtwork(w http.ResponseWriter, r *http.Request, identity store.Identity, artworkID string, size int) {
	trackID, mediaType, data, err := s.db.TrackArtwork(r.Context(), artworkID)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	if _, err := s.engine.Track(r.Context(), credentials(identity), trackID); err != nil {
		s.upstream(w, r, err)
		return
	}
	// Artwork IDs include the original bytes. Size and encoding version select the variant.
	tag := fmt.Sprintf(`"%s-%d-v1"`, artworkID, size)
	if matchesArtworkETag(r.Header.Values("If-None-Match"), tag) {
		artworkCacheHeaders(w.Header())
		w.Header().Set("ETag", "W/"+tag)
		w.WriteHeader(http.StatusNotModified)
		return
	}
	data, err = s.fitArtwork(r.Context(), data, mediaType, size)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	artworkCacheHeaders(w.Header())
	w.Header().Set("ETag", "W/"+tag)
	w.Header().Set("Content-Type", mediaType)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func matchesArtworkETag(values []string, tag string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "*" {
			return true
		}
		for candidate := range strings.SplitSeq(value, ",") {
			if strings.TrimPrefix(strings.TrimSpace(candidate), "W/") == tag {
				return true
			}
		}
	}
	return false
}

func artworkConfig(data []byte) (image.Config, string, error) {
	mediaType := http.DetectContentType(data)
	if mediaType != "image/jpeg" && mediaType != "image/png" {
		return image.Config{}, "", errors.New("unsupported artwork type")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	return config, mediaType, err
}

func (s *Server) fitArtwork(ctx context.Context, data []byte, mediaType string, size int) ([]byte, error) {
	config, detectedType, err := artworkConfig(data)
	if err != nil {
		return nil, err
	}
	if detectedType != mediaType {
		return nil, errors.New("stored artwork type does not match its content")
	}
	if max(config.Width, config.Height) <= size {
		return data, nil
	}

	select {
	case s.artworkSlots <- struct{}{}:
		defer func() { <-s.artworkSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	source, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}
	resized := imaging.Fit(source, size, size, imaging.Linear)
	var output bytes.Buffer
	if mediaType == "image/jpeg" {
		err = jpeg.Encode(&output, resized, &jpeg.Options{Quality: 85})
	} else {
		err = png.Encode(&output, resized)
	}
	return output.Bytes(), err
}
