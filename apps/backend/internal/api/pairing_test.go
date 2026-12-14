package api

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"roomtone/internal/config"
	"roomtone/internal/store"
)

func TestDevicePairing(t *testing.T) {
	ctx := t.Context()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "pair.db"), make([]byte, 32), "Alice")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{db: db, config: config.Config{Secure: true, SessionTTL: time.Hour}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	mux := http.NewServeMux()
	s.registerPairing(mux)
	handler := s.middleware(mux)
	browser := func() string {
		secret, err := db.CreateBrowserSession(ctx, "Alice", "test password", "Browser", time.Minute*30)
		if err != nil {
			t.Fatal(err)
		}
		return secret
	}
	post := func(action, client, cookie string, body map[string]string) *httptest.ResponseRecorder {
		buf, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "https://roomtone.test/api/v1/pairing/"+action, bytes.NewReader(buf))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Roomtone-Client", client)
		if cookie != "" {
			r.AddCookie(s.cookie(cookie, time.Time{}, 0))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	check := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("expected %d, received %d", status, w.Code)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable pairing response")
		}
	}
	newID := func(cookie string) string {
		w := post("start", "web", cookie, nil)
		check(w, 201)
		var invite struct {
			ID        string
			ExpiresAt int64
		}
		if json.Unmarshal(w.Body.Bytes(), &invite) != nil || len(invite.ID) != 43 || time.Until(time.UnixMilli(invite.ExpiresAt)) > 5*time.Minute {
			t.Fatal("invalid invitation")
		}
		return invite.ID
	}
	proof := func() string { b := make([]byte, 32); rand.Read(b); return base64.RawURLEncoding.EncodeToString(b) }
	parent, other := browser(), browser()
	check(post("start", "web", "", nil), 401)
	check(post("start", "android", parent, nil), 403)
	for _, target := range []string{"http://roomtone.test", "https://roomtone.test"} {
		r := httptest.NewRequest("POST", target+"/api/v1/pairing/start", nil)
		r.Header.Set("X-Roomtone-Client", "web")
		r.Header.Set("X-Forwarded-Proto", "https")
		if strings.HasPrefix(target, "https:") {
			r.Header.Set("Authorization", "Bearer "+parent)
		}
		r.AddCookie(s.cookie(parent, time.Time{}, 0))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		check(w, 403)
	}
	start := func() (string, map[string]string, string) {
		id, p := newID(parent), proof()
		claim := map[string]string{"id": id, "proof": p, "device": "Android test"}
		w := post("claim", "android", "", claim)
		check(w, 200)
		var c struct{ Code, Username string }
		if json.Unmarshal(w.Body.Bytes(), &c) != nil || !regexp.MustCompile(`^[0-9]{6}$`).MatchString(c.Code) || c.Username != "Alice" {
			t.Fatal("invalid phone claim")
		}
		check(post("claim", "android", "", claim), 200)
		return id, map[string]string{"id": id, "proof": p}, c.Code
	}
	id, device, code := start()
	confirm := map[string]string{"id": id, "code": code}
	check(post("claim", "android", "", map[string]string{"id": id, "device": "Other Android", "proof": proof()}), 410)
	check(post("confirm", "web", other, confirm), 410)
	check(post("redeem", "android", "", device), 409)
	check(post("confirm", "web", parent, confirm), 204)
	check(post("redeem", "android", "", map[string]string{"id": id, "proof": proof()}), 410)
	ch := make(chan *httptest.ResponseRecorder, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() { ch <- post("redeem", "android", "", device) })
	}
	group.Wait()
	a, b := <-ch, <-ch
	if a.Code == 410 {
		a, b = b, a
	}
	check(a, 201)
	check(b, 410)
	var session sessionResponse
	if json.Unmarshal(a.Body.Bytes(), &session) != nil || session.Token == parent || session.Token == "" || session.Session.Device != "Android test" {
		t.Fatal("invalid paired session")
	}
	child, err := db.Authenticate(ctx, session.Token)
	if err != nil || child.Password != "test password" {
		t.Fatal("child cannot access library")
	}
	check(post("start", "web", session.Token, nil), 403)
	source, err := db.Authenticate(ctx, parent)
	if err != nil || child.Session.ExpiresAt > source.Session.ExpiresAt {
		t.Fatal("child outlives grant")
	}
	id, device, _ = start()
	check(post("cancel", "web", parent, map[string]string{"id": id}), 204)
	check(post("redeem", "android", "", device), 410)
	id, device, code = start()
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for n := range 5 {
		status := 400
		if n == 4 {
			status = 410
		}
		check(post("confirm", "web", parent, map[string]string{"id": id, "code": wrong}), status)
	}
	check(post("redeem", "android", "", device), 410)
	old, oldDevice, _ := start()
	id, device, code = start()
	check(post("confirm", "web", parent, map[string]string{"id": old, "code": code}), 410)
	check(post("redeem", "android", "", oldDevice), 410)
	s.pairs.items[id].expires = time.Now()
	check(post("redeem", "android", "", device), 410)
	id, device, code = start()
	check(post("confirm", "web", parent, map[string]string{"id": id, "code": code}), 204)
	if err := db.Revoke(ctx, source.User.Name, source.Session.ID); err != nil {
		t.Fatal(err)
	}
	check(post("redeem", "android", "", device), 410)
	if _, err := db.Authenticate(ctx, session.Token); err != nil {
		t.Fatal("already issued device session was affected by parent logout")
	}
}
