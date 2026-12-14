package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"roomtone/internal/model"
)

var Username = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]{0,63}$`)

type Metadata struct {
	URL          *url.URL
	ID           string
	ImageOrigins []string
	Discovery    bool
}

var metadataID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
var httpsOrigin = regexp.MustCompile(`^https://[a-zA-Z0-9.-]+(:[0-9]{1,5})?$`)

func metadataConfig() (Metadata, error) {
	var cfg Metadata
	if raw := env("ROOMTONE_METADATA_URL", ""); raw != "" {
		address, err := url.Parse(raw)
		if err != nil || address.Hostname() == "" || (address.Scheme != "http" && address.Scheme != "https") ||
			address.User != nil || address.ForceQuery || address.RawQuery != "" || address.Fragment != "" {
			return cfg, errors.New("ROOMTONE_METADATA_URL must be an HTTP(S) base URL")
		}
		cfg.URL = address
		cfg.ID = env("ROOMTONE_METADATA_ID", "")
		if !metadataID.MatchString(cfg.ID) {
			return cfg, errors.New("ROOMTONE_METADATA_ID must be a lowercase provider identifier")
		}
		cfg.ImageOrigins = strings.Fields(env("ROOMTONE_METADATA_IMAGE_ORIGINS", ""))
		for _, origin := range cfg.ImageOrigins {
			if !httpsOrigin.MatchString(origin) {
				return cfg, errors.New("ROOMTONE_METADATA_IMAGE_ORIGINS must contain only HTTPS origins")
			}
		}
		cfg.Discovery, err = strconv.ParseBool(env("ROOMTONE_METADATA_DISCOVERY", "false"))
		if err != nil {
			return cfg, errors.New("ROOMTONE_METADATA_DISCOVERY must be a boolean")
		}
	}
	return cfg, nil
}

type Config struct {
	Build            model.Build
	Metadata         Metadata
	ImportDir        string
	ExternalMusicDir string
	ListenAddr       string
	WebDir           string
	DBPath           string
	Engine           *url.URL
	Admin            string
	Key              []byte
	Secure           bool
	TrustProxy       bool
	ProxyIPHeader    string
	SessionTTL       time.Duration
}

func env(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return fallback
}

func Load() (Config, error) {
	engine, err := url.Parse(env("ROOMTONE_NAVIDROME_URL", "http://navidrome:4533"))
	if err != nil || engine.Host == "" || (engine.Scheme != "http" && engine.Scheme != "https") ||
		engine.User != nil || engine.RawQuery != "" || engine.Fragment != "" {
		return Config{}, errors.New("ROOMTONE_NAVIDROME_URL must be an HTTP(S) base URL")
	}
	admin := env("ROOMTONE_ADMIN", "")
	if admin != "" && !Username.MatchString(admin) {
		return Config{}, errors.New("ROOMTONE_ADMIN contains unsupported characters")
	}
	secure, err := strconv.ParseBool(env("ROOMTONE_SECURE_COOKIE", "true"))
	if err != nil {
		return Config{}, errors.New("ROOMTONE_SECURE_COOKIE must be a boolean")
	}
	trustProxy, err := strconv.ParseBool(env("ROOMTONE_TRUST_PROXY", "false"))
	if err != nil {
		return Config{}, errors.New("ROOMTONE_TRUST_PROXY must be a boolean")
	}
	proxyIPHeader := env("ROOMTONE_PROXY_IP_HEADER", "X-Roomtone-Client-IP")
	if proxyIPHeader != "X-Roomtone-Client-IP" && proxyIPHeader != "X-Real-IP" {
		return Config{}, errors.New("ROOMTONE_PROXY_IP_HEADER must be X-Roomtone-Client-IP or X-Real-IP")
	}
	days, err := strconv.Atoi(env("ROOMTONE_SESSION_DAYS", "30"))
	if err != nil || days < 1 || days > 90 {
		return Config{}, errors.New("ROOMTONE_SESSION_DAYS must be between 1 and 90")
	}
	keyPath := env("ROOMTONE_KEY_PATH", "/run/secrets/roomtone_key")
	content, err := os.ReadFile(keyPath)
	if err != nil {
		return Config{}, fmt.Errorf("read session encryption key: %w", err)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(content)))
	if err != nil || len(key) != 32 {
		return Config{}, errors.New("session encryption key must contain 32 hex-encoded bytes")
	}
	metadata, err := metadataConfig()
	if err != nil {
		return Config{}, err
	}
	return Config{
		Metadata:         metadata,
		ImportDir:        env("ROOMTONE_MANAGED_IMPORTS", ""),
		ExternalMusicDir: env("ROOMTONE_EXTERNAL_MUSIC_DIR", ""),
		ListenAddr:       env("ROOMTONE_LISTEN", ":8080"),
		WebDir:           env("ROOMTONE_WEB_DIR", "/srv/web"),
		DBPath:           env("ROOMTONE_DB", "/data/roomtone.sqlite"),
		Engine:           engine, Admin: admin, Key: key, Secure: secure, TrustProxy: trustProxy,
		ProxyIPHeader: proxyIPHeader, SessionTTL: time.Duration(days) * 24 * time.Hour,
	}, nil
}
