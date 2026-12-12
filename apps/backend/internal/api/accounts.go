package api

import (
	"database/sql"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"roomtone/internal/config"
	"roomtone/internal/model"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

type attemptBucket struct {
	count int
	until time.Time
}

type loginLimiter struct {
	mu    sync.Mutex
	items map[string]attemptBucket
	sweep time.Time
}

func (l *loginLimiter) allow(ip, username string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.sweep) {
		l.sweep = now.Add(time.Minute)
		if l.items == nil {
			l.items = make(map[string]attemptBucket)
		}
		for key, b := range l.items {
			if !now.Before(b.until) {
				delete(l.items, key)
			}
		}
	}
	if len(l.items) >= 8192 {
		return false
	}
	keys := [2]string{"ip:" + ip, "name:" + strings.ToLower(username)}
	for i, key := range keys {
		b := l.items[key]
		if now.Before(b.until) && b.count >= [2]int{30, 8}[i] {
			return false
		}
	}
	for _, key := range keys {
		b := l.items[key]
		if !now.Before(b.until) {
			b = attemptBucket{until: now.Add(time.Minute)}
		}
		b.count++
		l.items[key] = b
	}
	return true
}

func (l *loginLimiter) success(username string) {
	l.mu.Lock()
	delete(l.items, "name:"+strings.ToLower(username))
	l.mu.Unlock()
}

type sessionResponse struct {
	User    model.User    `json:"user"`
	Session model.Session `json:"session"`
	Token   string        `json:"token,omitempty"`
}

func (s *Server) cookie(token string, expires time.Time, maxAge int) *http.Cookie {
	name := "roomtone_session"
	if s.config.Secure {
		name = "__Host-roomtone_session"
	}
	return &http.Cookie{
		Name: name, Value: token, Path: "/", HttpOnly: true, Secure: s.config.Secure,
		SameSite: http.SameSiteStrictMode, Expires: expires, MaxAge: maxAge,
	}
}

func (s *Server) token(r *http.Request) string {
	if authorization := r.Header.Get("Authorization"); authorization != "" {
		scheme, token, ok := strings.Cut(authorization, " ")
		if ok && strings.EqualFold(scheme, "Bearer") {
			return token
		}
		return ""
	}
	cookie, err := r.Cookie(s.cookie("", time.Time{}, 0).Name)
	if err == nil {
		return cookie.Value
	}
	return ""
}

func (s *Server) auth(next signedIn) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		identity, err := s.db.Authenticate(r.Context(), s.token(r))
		var ending store.SessionEnd
		if errors.As(err, &ending) {
			message := "Sign in to continue."
			switch ending {
			case store.SessionExpired:
				message = "Your session expired. Sign in again."
			case store.SessionRevoked:
				message = "This device's access has been revoked. Sign in again."
			case store.AccountDisabled:
				message = "Your Roomtone account has been disabled."
			}
			problem(w, http.StatusUnauthorized, string(ending), message)
			return
		}
		if errors.Is(err, sql.ErrNoRows) {
			unauthorized(w)
			return
		}
		if err != nil {
			s.failed(w, r, err)
			return
		}
		if encoded := r.Header.Get("X-Roomtone-Account"); encoded != "" {
			account, err := url.PathUnescape(encoded)
			if err != nil || account != identity.User.Name {
				problem(w, http.StatusConflict, "account_changed", "The active account changed.")
				return
			}
		}
		next(w, r, identity)
	}
}

func cleanLabel(value string, maxRunes int) bool {
	return value != "" && utf8.RuneCountInString(value) <= maxRunes && strings.IndexFunc(value, unicode.IsControl) == -1
}

func (s *Server) signIn(native bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected := "web"
		if native {
			expected = "android"
		}
		if r.Header.Get("X-Roomtone-Client") != expected {
			forbidden(w)
			return
		}
		var input struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Device   string `json:"device"`
		}
		if !body(w, r, &input, 8192) {
			return
		}
		input.Username = strings.TrimSpace(input.Username)
		input.Device = strings.TrimSpace(input.Device)
		if !config.Username.MatchString(input.Username) || input.Password == "" || len(input.Password) > 1024 || !cleanLabel(input.Device, 64) {
			invalid(w, "Enter a valid username, password and device name.")
			return
		}
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if s.config.TrustProxy {
			if forwarded := net.ParseIP(r.Header.Get(s.config.ProxyIPHeader)); forwarded != nil {
				ip = forwarded.String()
			}
		}
		if !s.rate.allow(ip, input.Username, time.Now()) {
			w.Header().Set("Retry-After", "60")
			problem(w, http.StatusTooManyRequests, "rate_limited", "Too many sign-in attempts. Wait a minute and try again.")
			return
		}
		reject := func() {
			problem(w, http.StatusUnauthorized, "invalid_credentials", "Check your credentials and your Roomtone access.")
		}
		user, err := s.db.User(r.Context(), input.Username)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !user.Enabled) {
			reject()
			return
		}
		if err != nil {
			s.failed(w, r, err)
			return
		}
		err = s.engine.Ping(r.Context(), navidrome.Credentials{Username: user.Name, Password: input.Password})
		if navidrome.IsCode(err, 40, 41, 42, 43, 50) {
			reject()
			return
		}
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		createSession := s.db.CreateSession
		if !native {
			createSession = s.db.CreateBrowserSession
		}
		token, err := createSession(r.Context(), user.Name, input.Password, input.Device, s.config.SessionTTL)
		if err != nil {
			s.failed(w, r, err)
			return
		}
		select {
		case s.analysisWake <- struct{}{}:
		default:
		}
		identity, err := s.db.Authenticate(r.Context(), token)
		if err != nil {
			s.failed(w, r, err)
			return
		}
		s.rate.success(user.Name)
		response := sessionResponse{User: identity.User, Session: identity.Session}
		if native {
			response.Token = token
		} else {
			if old, err := s.db.Authenticate(r.Context(), s.token(r)); err == nil {
				if err := s.db.Revoke(r.Context(), old.User.Name, old.Session.ID); err != nil {
					s.log.Warn("replacing browser session failed", "error", err)
				}
			}
			http.SetCookie(w, s.cookie(token, time.UnixMilli(identity.Session.ExpiresAt), int(s.config.SessionTTL.Seconds())))
		}
		respond(w, http.StatusCreated, response)
	}
}

func (s *Server) currentSession(w http.ResponseWriter, _ *http.Request, identity store.Identity) {
	respond(w, http.StatusOK, sessionResponse{User: identity.User, Session: identity.Session})
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	s.revokeSession(w, r, identity, identity.Session.ID, store.SignedOut)
}

func (s *Server) sessions(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	sessions, err := s.db.Sessions(r.Context(), identity)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, sessions)
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	id, ok := pathID(w, r)
	if ok {
		s.revokeSession(w, r, identity, id, store.SessionRevoked)
	}
}

func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request, identity store.Identity, id string, reason store.SessionEnd) {
	if err := s.db.EndSession(r.Context(), identity.User.Name, id, reason); err != nil {
		s.failed(w, r, err)
		return
	}
	if id == identity.Session.ID {
		http.SetCookie(w, s.cookie("", time.Unix(1, 0), -1))
	}
	w.WriteHeader(http.StatusNoContent)
}

func adminOnly(next signedIn) signedIn {
	return func(w http.ResponseWriter, r *http.Request, identity store.Identity) {
		if identity.User.Role != "admin" {
			forbidden(w)
			return
		}
		next(w, r, identity)
	}
}

func (s *Server) users(w http.ResponseWriter, r *http.Request, _ store.Identity) {
	users, err := s.db.Users(r.Context())
	if err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, users)
}

func validRole(role string) bool { return role == "admin" || role == "listener" }

func (s *Server) addUser(w http.ResponseWriter, r *http.Request, identity store.Identity) {
	var input struct {
		Name          string `json:"name"`
		Role          string `json:"role"`
		Password      string `json:"password"`
		CreateAccount bool   `json:"createAccount"`
	}
	if !body(w, r, &input, 4096) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !config.Username.MatchString(input.Name) || !validRole(input.Role) || input.Password == "" || len(input.Password) > 1024 ||
		(input.CreateAccount && utf8.RuneCountInString(input.Password) < 12) {
		invalid(w, "Enter a valid username, role and password. New passwords need at least 12 characters.")
		return
	}
	switch _, err := s.db.User(r.Context(), input.Name); {
	case err == nil:
		problem(w, http.StatusConflict, "duplicate_user", "A Roomtone user with this name already exists.")
		return
	case !errors.Is(err, sql.ErrNoRows):
		s.failed(w, r, err)
		return
	}
	if input.CreateAccount {
		session, err := s.engine.NativeLogin(r.Context(), credentials(identity))
		if navidrome.NativeStatus(err, http.StatusUnauthorized, http.StatusForbidden) || err == nil && !session.IsAdmin {
			problem(w, http.StatusForbidden, "engine_admin_required", "Use the music service owner's account to create a new account.")
			return
		}
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		exists, err := s.engine.HasUser(r.Context(), session, input.Name)
		if err != nil {
			s.upstream(w, r, err)
			return
		}
		if exists {
			problem(w, http.StatusConflict, "engine_user_exists", "This music account already exists. Link the existing account instead.")
			return
		}
		if err := s.engine.CreateUser(r.Context(), session, input.Name, input.Password); err != nil {
			if navidrome.NativeStatus(err, http.StatusConflict, http.StatusBadRequest, http.StatusUnprocessableEntity) {
				problem(w, http.StatusConflict, "engine_user_not_created", "The music service rejected the new account. Check the name or link the existing account.")
				return
			}
			s.upstream(w, r, err)
			return
		}
	}
	err := s.engine.Ping(r.Context(), navidrome.Credentials{Username: input.Name, Password: input.Password})
	if navidrome.IsCode(err, 40, 41, 42, 43, 50) {
		problem(w, http.StatusUnprocessableEntity, "engine_user_invalid", "The music service did not accept this username and password. Access was not granted.")
		return
	}
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	user := model.User{Name: input.Name, Role: input.Role, Enabled: true}
	if err := s.db.AddUser(r.Context(), user); err != nil {
		if errors.Is(err, store.ErrConflict) {
			problem(w, http.StatusConflict, "duplicate_user", "A Roomtone user with this name already exists.")
			return
		}
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusCreated, user)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, _ store.Identity) {
	name := r.PathValue("name")
	var input struct {
		Role    *string `json:"role"`
		Enabled *bool   `json:"enabled"`
	}
	if !body(w, r, &input, 4096) {
		return
	}
	if !config.Username.MatchString(name) || (input.Role != nil && !validRole(*input.Role)) || (input.Role == nil && input.Enabled == nil) {
		invalid(w, "Specify a valid account change.")
		return
	}
	user, err := s.db.UpdateUser(r.Context(), name, input.Role, input.Enabled)
	if err != nil {
		s.failed(w, r, err)
		return
	}
	respond(w, http.StatusOK, user)
}
