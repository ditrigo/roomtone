package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"roomtone/internal/config"
	"roomtone/internal/model"
)

var (
	externalID          = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)
	errMetadataNotFound = errors.New("metadata record not found")
	errMetadataBusy     = errors.New("metadata provider rate limit reached")
)

func validMetadataKind(kind string) bool {
	return kind == "track" || kind == "artist" || kind == "album"
}

func (s *Server) requireMetadata(w http.ResponseWriter) bool {
	if s.metadata != nil {
		return true
	}
	problem(w, http.StatusServiceUnavailable, "metadata_disabled", "No metadata provider is configured.")
	return false
}

func (s *Server) matchesProvider(value model.SourceMetadata) bool {
	return s.config.Metadata.ID != "" && value.Provider == s.config.Metadata.ID && externalID.MatchString(value.ID)
}

type httpMetadata struct {
	config config.Metadata
	client http.Client
}

func (p *httpMetadata) Search(ctx context.Context, kind, query, artist string) ([]model.SourceMetadata, error) {
	return p.list(ctx, kind, url.Values{"kind": {kind}, "q": {query}, "artist": {artist}}, "search")
}

func (p *httpMetadata) Lookup(ctx context.Context, kind, id string) (model.SourceMetadata, error) {
	return p.record(ctx, kind, id, "records", kind, id)
}

func (p *httpMetadata) TrackByISRC(ctx context.Context, isrc string) (model.SourceMetadata, error) {
	return p.record(ctx, "track", "", "isrc", isrc)
}

func (p *httpMetadata) AlbumTracks(ctx context.Context, id string) ([]model.SourceMetadata, error) {
	return p.list(ctx, "track", nil, "albums", id, "tracks")
}

func (p *httpMetadata) ArtistTop(ctx context.Context, id string) ([]model.SourceMetadata, error) {
	return p.list(ctx, "track", nil, "artists", id, "top")
}

func (p *httpMetadata) ArtistRelated(ctx context.Context, id string) ([]model.SourceMetadata, error) {
	return p.list(ctx, "artist", nil, "artists", id, "related")
}

func (p *httpMetadata) record(ctx context.Context, kind, id string, route ...string) (model.SourceMetadata, error) {
	var value model.SourceMetadata
	if err := p.get(ctx, nil, &value, route...); err != nil {
		return model.SourceMetadata{}, err
	}
	if !p.normalize(&value, kind) || id != "" && value.ID != id {
		return model.SourceMetadata{}, errors.New("metadata provider returned an invalid record")
	}
	return value, nil
}

func (p *httpMetadata) list(ctx context.Context, kind string, query url.Values, route ...string) ([]model.SourceMetadata, error) {
	values := []model.SourceMetadata{}
	if err := p.get(ctx, query, &values, route...); err != nil {
		return nil, err
	}
	if len(values) > 500 {
		return nil, errors.New("metadata provider returned too many records")
	}
	out := make([]model.SourceMetadata, 0, len(values))
	for _, value := range values {
		if p.normalize(&value, kind) {
			out = append(out, value)
		}
	}
	return out, nil
}

func (p *httpMetadata) normalize(value *model.SourceMetadata, kind string) bool {
	if !externalID.MatchString(value.ID) || !cleanLabel(value.Title, 500) || value.Resource != kind {
		return false
	}
	value.Provider = p.config.ID
	if image := metadataHTTPS(value.ImageURL); image == nil || !slices.Contains(p.config.ImageOrigins, "https://"+image.Host) {
		value.ImageURL = ""
	}
	if metadataHTTPS(value.SourceURL) == nil {
		value.SourceURL = ""
	}
	return true
}

func metadataHTTPS(raw string) *url.URL {
	address, err := url.Parse(raw)
	if err != nil || address.Scheme != "https" || address.Hostname() == "" || address.User != nil {
		return nil
	}
	return address
}

func (p *httpMetadata) get(ctx context.Context, query url.Values, target any, route ...string) error {
	for _, segment := range route {
		if !externalID.MatchString(segment) {
			return errMetadataNotFound
		}
	}
	address := p.config.URL.JoinPath(append([]string{"v1"}, route...)...)
	address.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	res, err := p.client.Do(req)
	if err != nil {
		return errors.New("metadata provider request failed")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusNotImplemented:
		return errMetadataNotFound
	case http.StatusTooManyRequests:
		return errMetadataBusy
	default:
		return fmt.Errorf("metadata provider HTTP status %d", res.StatusCode)
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit {
		return errors.New("metadata provider response unreadable or too large")
	}
	if err := json.Unmarshal(data, target); err != nil || strings.TrimSpace(string(data)) == "null" {
		return errors.New("metadata provider returned invalid JSON")
	}
	return nil
}

func newHTTPMetadata(cfg config.Metadata) metadataProvider {
	if cfg.URL == nil {
		return nil
	}
	return &httpMetadata{config: cfg, client: http.Client{Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
