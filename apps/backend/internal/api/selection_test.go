package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"roomtone/internal/model"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

func TestLargeCatalogQueueResolvesVisibleTracksAndResumesBeyondTenThousand(t *testing.T) {
	const count = 10001
	ids := make([]string, count)
	for i := range ids {
		ids[i] = fmt.Sprintf("song-%05d", i)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMusicFolders.view"):
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","musicFolders":{"musicFolder":[{"id":1}]}}}`)
		case strings.HasSuffix(r.URL.Path, "/search3.view"):
			start, _ := strconv.Atoi(r.FormValue("songOffset"))
			limit, _ := strconv.Atoi(r.FormValue("songCount"))
			songs := make([]map[string]string, 0, limit)
			for _, id := range ids[start:min(start+limit, count)] {
				songs = append(songs, map[string]string{"id": id, "title": id})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{"status": "ok", "searchResult3": map[string]any{"song": songs}}})
		default:
			t.Errorf("unexpected upstream route %s", r.URL.Path)
		}
	}))
	defer upstream.Close()
	base, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "roomtone.sqlite"), make([]byte, 32), "owner")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	server := Server{engine: navidrome.New(base), db: db}
	identity := store.Identity{User: model.User{Name: "owner"}, Session: model.Session{Device: "test"}}
	post := func(handler signedIn, payload any, code int) {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPut, "/api/v1/playback", bytes.NewReader(data))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler(response, request, identity)
		if response.Code != code {
			t.Fatalf("status %d: %.300s", response.Code, response.Body.String())
		}
	}
	input := map[string]any{"tracks": []model.Track{}, "orderedTrackIds": ids, "revision": 0, "index": 0, "repeat": "off", "shuffle": false, "positionMs": 0}
	post(server.savePlayback, input, 200)
	post(server.savePlaybackProgress, model.PlaybackCursor{Revision: 1, Index: count - 1, Repeat: "off"}, 200)
	queue, err := db.Playback(t.Context(), "owner")
	if err != nil || len(queue.Tracks) != count || queue.Tracks[queue.Index].ID != ids[count-1] {
		t.Fatal("large queue did not round-trip", err)
	}
	input["orderedTrackIds"] = []string{ids[0], "inaccessible"}
	post(server.savePlayback, input, 400)
}
