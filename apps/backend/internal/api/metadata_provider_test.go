package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"roomtone/internal/config"
	"roomtone/internal/store"
)

func TestHTTPMetadataProvider(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || len(r.Cookies()) != 0 {
			t.Error("provider received credentials")
		}
		switch r.URL.EscapedPath() {
		case "/catalog/v1/search":
			if r.URL.Query().Get("q") != "Би-2 & друзья" || r.URL.Query().Get("artist") != "Duet" {
				t.Errorf("unexpected query: %v", r.URL.Query())
			}
			fmt.Fprint(w, `[{"provider":"ignored","id":"ext-123","resource":"track","title":"Track","imageUrl":"https://covers.test/a.png","sourceUrl":"https://provider.test/tracks/ext-123"},{"id":"wrong-kind","resource":"artist","title":"Artist"}]`)
		case "/catalog/v1/records/track/ext-123":
			fmt.Fprint(w, `{"id":"ext-123","resource":"track","title":"Track","imageUrl":"https://other.test/x.png","sourceUrl":"http://other.test/record"}`)
		case "/catalog/v1/records/track/unavailable":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/catalog/v1/records/track/redirect":
			http.Redirect(w, r, "/target", http.StatusFound)
		case "/catalog/v1/records/track/oversized":
			fmt.Fprint(w, strings.Repeat("x", 2<<20+1))
		case "/catalog/v1/isrc/GBDUW0000053":
			w.WriteHeader(http.StatusNotImplemented)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer upstream.Close()
	base, err := url.Parse(upstream.URL + "/catalog")
	if err != nil {
		t.Fatal(err)
	}
	provider := newHTTPMetadata(config.Metadata{URL: base, ID: "fixture", ImageOrigins: []string{"https://covers.test"}})
	ctx := t.Context()
	items, err := provider.Search(ctx, "track", "Би-2 & друзья", "Duet")
	if err != nil || len(items) != 1 || items[0].Provider != "fixture" || items[0].ImageURL == "" || items[0].SourceURL == "" {
		t.Fatalf("unexpected search response: %+v, %v", items, err)
	}
	item, err := provider.Lookup(ctx, "track", "ext-123")
	if err != nil || item.ImageURL != "" || item.SourceURL != "" {
		t.Fatalf("unexpected lookup response: %+v, %v", item, err)
	}
	if _, err := provider.TrackByISRC(ctx, "GBDUW0000053"); !errors.Is(err, errMetadataNotFound) {
		t.Fatalf("unexpected optional request error: %v", err)
	}
	if _, err := provider.Lookup(ctx, "track", "unavailable"); !errors.Is(err, errMetadataBusy) {
		t.Fatalf("unexpected rate limit error: %v", err)
	}
	for _, id := range []string{"redirect", "oversized"} {
		if _, err := provider.Lookup(ctx, "track", id); err == nil {
			t.Errorf("unexpected response for %s", id)
		}
	}
}

func TestMetadataSearchWithoutProvider(t *testing.T) {
	s := Server{}
	w := httptest.NewRecorder()
	s.searchMetadata(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/metadata/track?q=test", nil), store.Identity{})
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"metadata_disabled"`) {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body)
	}
}

func TestMetadataProviderUnavailable(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer upstream.Close()
	base, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	provider := newHTTPMetadata(config.Metadata{URL: base, ID: "example"})
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := provider.Search(ctx, "track", "Night", ""); err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("expected deadline, got %v", err)
	}
	upstream.Close()
	if _, err := provider.Search(t.Context(), "track", "Night", ""); err == nil {
		t.Fatal("closed provider returned success")
	}
}
