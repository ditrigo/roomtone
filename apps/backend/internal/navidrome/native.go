package navidrome

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

type NativeSession struct {
	Token    string `json:"token"`
	Username string `json:"username"`
	IsAdmin  bool   `json:"isAdmin"`
}

type nativeError struct {
	status int
}

func (e *nativeError) Error() string {
	return fmt.Sprintf("Navidrome native API HTTP status %d", e.status)
}

func NativeStatus(err error, status ...int) bool {
	var native *nativeError
	return errors.As(err, &native) && slices.Contains(status, native.status)
}

func (c *Client) NativeLogin(ctx context.Context, auth Credentials) (NativeSession, error) {
	// Revalidate the caller's current credentials on every use. Coalesce only
	// the native login, which has a separate per-IP limit shared by all users.
	if err := c.Ping(ctx, auth); err != nil {
		return NativeSession{}, err
	}
	key := catalogKey{username: auth.Username, password: sha256.Sum256([]byte(auth.Password))}
	return c.nativeSessions.get(ctx, auth, key, c.openNativeSession)
}

func (c *Client) openNativeSession(ctx context.Context, auth Credentials) (NativeSession, error) {
	var session NativeSession
	input := map[string]string{"username": auth.Username, "password": auth.Password}
	err := c.NativeRequest(ctx, http.MethodPost, "/auth/login", "", input, &session)
	if err == nil && (session.Token == "" || !strings.EqualFold(session.Username, auth.Username)) {
		err = errors.New("invalid Navidrome login response")
	}
	return session, err
}

// NativeRequest is used for administrative operations unavailable in OpenSubsonic.
// The API is private to the configured Navidrome service.
func (c *Client) NativeRequest(ctx context.Context, method, path, token string, input, output any) error {
	relative, err := url.ParseRequestURI(path)
	if err != nil {
		return err
	}
	endpoint := c.base.JoinPath(relative.Path)
	endpoint.RawQuery = relative.RawQuery
	var data io.Reader
	if input != nil {
		payload, err := json.Marshal(input)
		if err != nil {
			return err
		}
		data = bytes.NewReader(payload)
	}
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), data)
	if err != nil {
		return err
	}
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("X-ND-Authorization", "Bearer "+token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if token != "" && response.StatusCode == http.StatusUnauthorized {
		c.nativeSessions.clear()
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &nativeError{status: response.StatusCode}
	}
	limited := io.LimitReader(response.Body, 16<<20)
	if output != nil {
		return json.NewDecoder(limited).Decode(output)
	}
	_, err = io.Copy(io.Discard, limited)
	return err
}

type EngineUser struct {
	Username string `json:"userName"`
}

func (c *Client) HasUser(ctx context.Context, session NativeSession, username string) (bool, error) {
	path := "/api/user?" + url.Values{"user_name": {username}}.Encode()
	var users []EngineUser
	if err := c.NativeRequest(ctx, http.MethodGet, path, session.Token, nil, &users); err != nil {
		return false, err
	}
	return slices.ContainsFunc(users, func(account EngineUser) bool {
		return strings.EqualFold(account.Username, username)
	}), nil
}

func (c *Client) CreateUser(ctx context.Context, session NativeSession, username, password string) error {
	input := map[string]any{"userName": username, "name": username, "password": password, "isAdmin": false}
	return c.NativeRequest(ctx, http.MethodPost, "/api/user", session.Token, input, nil)
}

// NeedsOwner reads the same first-boot flag Navidrome's native login page uses.
func (c *Client) NeedsOwner(ctx context.Context) (bool, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.JoinPath("app", "/").String(), nil)
	if err != nil {
		return false, err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false, &nativeError{status: response.StatusCode}
	}
	page, err := io.ReadAll(io.LimitReader(response.Body, 128<<10))
	if err != nil {
		return false, err
	}
	_, tail, ok := strings.Cut(string(page), "window.__APP_CONFIG__ = ")
	if ok {
		var config string
		if err := json.NewDecoder(strings.NewReader(tail)).Decode(&config); err != nil {
			return false, err
		}
		var setup struct {
			FirstTime *bool `json:"firstTime"`
		}
		if err := json.Unmarshal([]byte(config), &setup); err != nil {
			return false, err
		}
		if setup.FirstTime != nil {
			return *setup.FirstTime, nil
		}
	}
	return false, errors.New("music service first-run status was unavailable")
}
