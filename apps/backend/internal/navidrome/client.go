// Package navidrome translates the public OpenSubsonic protocol into Roomtone models.
package navidrome

import (
	"context"
	"crypto/md5" // OpenSubsonic has a fixed token algorithm. TLS or a private network is still required.
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"roomtone/internal/model"
)

type Credentials struct {
	Username string
	Password string
}

type Error struct {
	Code int
}

func (e *Error) Error() string { return fmt.Sprintf("OpenSubsonic error %d", e.Code) }

func IsCode(err error, codes ...int) bool {
	var protocol *Error
	if errors.As(err, &protocol) {
		for _, code := range codes {
			if protocol.Code == code {
				return true
			}
		}
	}
	return false
}

type Client struct {
	nativeSessions accountCache[NativeSession]
	base           *url.URL
	http           *http.Client
	artistsIndex   accountCache[[]model.Artist]
	tracksIndex    accountCache[[]model.Track]
}

func New(base *url.URL) *Client {
	return &Client{
		base: base,
		http: &http.Client{
			Transport: &http.Transport{
				DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          24,
				MaxIdleConnsPerHost:   12,
				MaxConnsPerHost:       32,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   5 * time.Second,
				ResponseHeaderTimeout: 20 * time.Second,
				DisableCompression:    true,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) do(ctx context.Context, auth Credentials, method string, args url.Values, headers http.Header) (*http.Response, error) {
	if args == nil {
		args = make(url.Values)
	}
	if auth.Username != "" {
		var nonce [12]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return nil, err
		}
		salt := hex.EncodeToString(nonce[:])
		token := md5.Sum([]byte(auth.Password + salt))
		args.Set("u", auth.Username)
		args.Set("s", salt)
		args.Set("t", hex.EncodeToString(token[:]))
	}
	args.Set("f", "json")
	args.Set("v", "1.16.1")
	args.Set("c", "Roomtone")
	endpoint := c.base.JoinPath("rest", method+".view")
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), strings.NewReader(args.Encode()))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for key, values := range headers {
		r.Header[key] = values
	}
	return c.http.Do(r)
}

func decode(r io.Reader) (map[string]json.RawMessage, error) {
	var envelope struct {
		Response map[string]json.RawMessage `json:"subsonic-response"`
	}
	err := json.NewDecoder(io.LimitReader(r, 16<<20)).Decode(&envelope)
	if err != nil {
		return nil, fmt.Errorf("decode OpenSubsonic response: %w", err)
	}
	var status string
	if err := json.Unmarshal(envelope.Response["status"], &status); err != nil || (status != "ok" && status != "failed") {
		return nil, errors.New("unexpected OpenSubsonic response")
	}
	if status == "failed" {
		var problem struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(envelope.Response["error"], &problem)
		return nil, &Error{Code: problem.Code}
	}
	return envelope.Response, nil
}

func fetch[T any](ctx context.Context, c *Client, auth Credentials, method, field string, args url.Values) (T, error) {
	var value T
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	resp, err := c.do(ctx, auth, method, args, nil)
	if err != nil {
		return value, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return value, fmt.Errorf("OpenSubsonic HTTP status %d", resp.StatusCode)
	}
	data, err := decode(resp.Body)
	if err != nil {
		return value, err
	}
	if field != "" {
		body, ok := data[field]
		if !ok {
			return value, fmt.Errorf("OpenSubsonic response missing %s", field)
		}
		if err := json.Unmarshal(body, &value); err != nil {
			return value, fmt.Errorf("invalid OpenSubsonic %s: %w", field, err)
		}
	}
	return value, nil
}

func (c *Client) Ping(ctx context.Context, auth Credentials) error {
	_, err := fetch[struct{}](ctx, c, auth, "ping", "", nil)
	return err
}

func (c *Client) Health(ctx context.Context) error {
	err := c.Ping(ctx, Credentials{})
	// A healthy, private Navidrome rejects an unauthenticated ping with code 10.
	if IsCode(err, 10) {
		return nil
	}
	return err
}

func idArgs(id string) url.Values { return url.Values{"id": {id}} }

func (c *Client) Media(ctx context.Context, auth Credentials, id, format, bitrate, byteRange string) (*http.Response, error) {
	args := idArgs(id)
	args.Set("format", format)
	if format == "mp3" {
		args.Set("maxBitRate", bitrate)
	}
	headers := http.Header{}
	if byteRange != "" {
		headers.Set("Range", byteRange)
	}
	return c.do(ctx, auth, "stream", args, headers)
}

func (c *Client) Artwork(ctx context.Context, auth Credentials, id, size string, etags []string) (*http.Response, error) {
	args := idArgs(id)
	args.Set("size", size)
	headers := make(http.Header)
	if len(etags) > 0 {
		headers.Set("If-None-Match", strings.Join(etags, ", "))
	}
	return c.do(ctx, auth, "getCoverArt", args, headers)
}

func BinaryError(r io.Reader) error {
	_, err := decode(r)
	return err
}
