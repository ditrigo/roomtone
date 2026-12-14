package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"

	"roomtone/internal/store"
)

type invitation struct {
	parent, username string
	expires          time.Time
	proof            [32]byte
	device, code     string
	attempts         int
	approved         bool
}

type pairings struct {
	sync.Mutex
	items map[string]*invitation
}

// Invitations live only on this instance. A restart invalidates pending transfers.
func (s *Server) registerPairing(mux *http.ServeMux) {
	s.pairs.items = make(map[string]*invitation)
	browser := func(h signedIn) http.HandlerFunc { return s.pairClient("web", s.auth(h)) }
	mux.HandleFunc("POST /api/v1/pairing/start", browser(s.startPair))
	mux.HandleFunc("POST /api/v1/pairing/confirm", browser(s.confirmPair))
	mux.HandleFunc("POST /api/v1/pairing/cancel", browser(s.cancelPair))
	mux.HandleFunc("POST /api/v1/pairing/claim", s.pairClient("android", s.claimPair))
	mux.HandleFunc("POST /api/v1/pairing/redeem", s.pairClient("android", s.redeemPair))
}

func (s *Server) pairClient(client string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		proxiedTLS := s.config.Secure && s.config.TrustProxy && r.Header.Get("X-Forwarded-Proto") == "https"
		if (r.TLS == nil && !proxiedTLS) || r.Header.Get("X-Roomtone-Client") != client || r.Header.Get("Authorization") != "" {
			forbidden(w)
			return
		}
		next(w, r)
	}
}

func (s *Server) startPair(w http.ResponseWriter, r *http.Request, i store.Identity) {
	if !i.BrowserLogin {
		problem(w, 403, "pairing_signin_required", "Confirm your browser login to create a QR code.")
		return
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		s.failed(w, r, err)
		return
	}
	id := base64.RawURLEncoding.EncodeToString(secret[:])
	s.pairs.Lock()
	defer s.pairs.Unlock()
	now := time.Now()
	for key, item := range s.pairs.items {
		if !item.expires.After(now) || item.parent == i.Session.ID {
			delete(s.pairs.items, key)
		}
	}
	if len(s.pairs.items) >= 1024 {
		problem(w, 429, "pairing_busy", "Try creating a QR code later.")
		return
	}
	expires := time.UnixMilli(min(now.Add(5*time.Minute).UnixMilli(), i.Session.ExpiresAt))
	s.pairs.items[id] = &invitation{parent: i.Session.ID, username: i.User.Name, expires: expires}
	respond(w, 201, map[string]any{"id": id, "expiresAt": expires.UnixMilli()})
}

func (p *pairings) lookup(id string) *invitation {
	item := p.items[id]
	if item != nil && !item.expires.After(time.Now()) {
		delete(p.items, id)
		return nil
	}
	return item
}

func unavailable(w http.ResponseWriter) {
	problem(w, 410, "pairing_unavailable", "Create a new QR code in Roomtone and scan it again.")
}

type phoneClaim struct {
	ID    string `json:"id"`
	Proof string `json:"proof"`
}

func (p phoneClaim) digest() ([32]byte, bool) {
	b, err := base64.RawURLEncoding.Strict().DecodeString(p.Proof)
	return sha256.Sum256(b), err == nil && len(b) == 32 && len(p.Proof) == 43
}

func (s *Server) claimPair(w http.ResponseWriter, r *http.Request) {
	var in struct {
		phoneClaim
		Device string `json:"device"`
	}
	if !body(w, r, &in, 1024) {
		return
	}
	proof, ok := in.digest()
	if !ok || !cleanLabel(in.Device, 64) {
		invalid(w, "Invalid device claim.")
		return
	}
	s.pairs.Lock()
	defer s.pairs.Unlock()
	item := s.pairs.lookup(in.ID)
	if item == nil || (item.device != "" && item.proof != proof) {
		unavailable(w)
		return
	}
	if item.device == "" {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			s.failed(w, r, err)
			return
		}
		item.code = fmt.Sprintf("%06d", n.Int64())
		item.proof, item.device = proof, in.Device
	}
	respond(w, 200, map[string]any{"code": item.code, "username": item.username, "expiresAt": item.expires.UnixMilli()})
}

func (s *Server) confirmPair(w http.ResponseWriter, r *http.Request, i store.Identity) {
	var in struct{ ID, Code string }
	if !body(w, r, &in, 1024) {
		return
	}
	s.pairs.Lock()
	defer s.pairs.Unlock()
	item := s.pairs.lookup(in.ID)
	if item == nil || item.parent != i.Session.ID {
		unavailable(w)
		return
	}
	if item.device == "" || subtle.ConstantTimeCompare([]byte(item.code), []byte(in.Code)) != 1 {
		item.attempts++
		if item.attempts >= 5 {
			delete(s.pairs.items, in.ID)
			unavailable(w)
			return
		}
		problem(w, 400, "pairing_code", "Enter the six digits displayed on your phone.")
		return
	}
	item.approved = true
	w.WriteHeader(204)
}

func (s *Server) cancelPair(w http.ResponseWriter, r *http.Request, i store.Identity) {
	var in struct{ ID string }
	if !body(w, r, &in, 1024) {
		return
	}
	s.pairs.Lock()
	defer s.pairs.Unlock()
	if item := s.pairs.lookup(in.ID); item != nil && item.parent == i.Session.ID {
		delete(s.pairs.items, in.ID)
	}
	w.WriteHeader(204)
}

func (s *Server) redeemPair(w http.ResponseWriter, r *http.Request) {
	var in phoneClaim
	if !body(w, r, &in, 1024) {
		return
	}
	hash, ok := in.digest()
	s.pairs.Lock()
	defer s.pairs.Unlock()
	item := s.pairs.lookup(in.ID)
	if item == nil || !ok || item.device == "" || item.proof != hash {
		unavailable(w)
		return
	}
	if !item.approved {
		problem(w, 409, "pairing_pending", "Enter the phone code in your browser and confirm first.")
		return
	}
	token, err := s.db.CreatePairedSession(r.Context(), item.parent, item.device, s.config.SessionTTL)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, store.ErrDisabled) {
		delete(s.pairs.items, in.ID)
		unavailable(w)
		return
	}
	if err != nil {
		s.failed(w, r, err)
		return
	}
	delete(s.pairs.items, in.ID)
	identity, err := s.db.Authenticate(r.Context(), token)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, 201, sessionResponse{User: identity.User, Session: identity.Session, Token: token})
}
