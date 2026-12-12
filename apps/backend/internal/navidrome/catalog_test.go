package navidrome

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestArtistIndexReuseAndAccountIsolation(t *testing.T) {
	var fetches, folder atomic.Int32
	folder.Store(1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getMusicFolders.view") {
			fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","musicFolders":{"musicFolder":[{"id":%d,"name":"Music"}]}}}`, folder.Load())
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/getArtists.view") {
			t.Errorf("unexpected upstream route %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fetches.Add(1)
		user := r.FormValue("u")
		fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","artists":{"index":[{"artist":[{"id":"one","name":"%s One"},{"id":"two","name":"%s Two"}]}]}}}`, user, user)
	}))
	defer upstream.Close()
	base, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	engine := New(base)
	alice := Credentials{Username: "alice", Password: "sample"}
	page, err := engine.Artists(t.Context(), alice, 0, 1)
	if err != nil || len(page.Items) != 1 || page.Items[0].Name != "alice One" || !page.HasMore {
		t.Fatalf("unexpected first artist page %+v (%v)", page, err)
	}
	page, err = engine.Artists(t.Context(), alice, 1, 1)
	if err != nil || len(page.Items) != 1 || page.Items[0].Name != "alice Two" || page.HasMore || fetches.Load() != 1 {
		t.Fatalf("unexpected cached page %+v (%v), %d fetches", page, err, fetches.Load())
	}
	page, err = engine.Artists(t.Context(), Credentials{Username: "bob", Password: "sample"}, 0, 1)
	if err != nil || len(page.Items) != 1 || page.Items[0].Name != "bob One" || fetches.Load() != 2 {
		t.Fatalf("account inherited another user's index: %+v (%v), %d fetches", page, err, fetches.Load())
	}
	folder.Store(2)
	page, err = engine.Artists(t.Context(), alice, 0, 1)
	if err != nil || len(page.Items) != 1 || fetches.Load() != 3 {
		t.Fatalf("changed library access reused the previous index: %+v (%v), %d fetches", page, err, fetches.Load())
	}
	engine.ClearCatalog()
	page, err = engine.Artists(t.Context(), alice, 2, 1)
	if err != nil || len(page.Items) != 0 || fetches.Load() != 4 {
		t.Fatalf("index invalidation or out-of-range page failed: %+v (%v), %d fetches", page, err, fetches.Load())
	}
}
