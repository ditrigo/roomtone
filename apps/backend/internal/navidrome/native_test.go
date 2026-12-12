package navidrome

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
)

func TestNativeLoginCoalescesRequestsAndRechecksCredentials(t *testing.T) {
	var denied atomic.Bool
	var logins atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/ping.view":
			if denied.Load() {
				fmt.Fprint(w, `{"subsonic-response":{"status":"failed","error":{"code":40,"message":"invalid"}}}`)
				return
			}
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok"}}`)
		case "/auth/login":
			logins.Add(1)
			fmt.Fprint(w, `{"username":"owner","token":"session","isAdmin":true}`)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer upstream.Close()
	base, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	engine := New(base)
	auth := Credentials{Username: "owner", Password: "fixture"}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			session, err := engine.NativeLogin(t.Context(), auth)
			if err != nil || session.Token != "session" {
				t.Errorf("login: %+v %v", session, err)
			}
		})
	}
	group.Wait()
	if logins.Load() != 1 {
		t.Fatalf("used %d native logins", logins.Load())
	}
	denied.Store(true)
	if _, err := engine.NativeLogin(t.Context(), auth); !IsCode(err, 40) {
		t.Fatalf("invalid credentials accepted: %v", err)
	}
}
