package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"roomtone/internal/model"
)

type Identity struct {
	BrowserLogin bool
	User         model.User
	Session      model.Session
	Password     string
}

type SessionEnd string

func (e SessionEnd) Error() string { return string(e) }

const (
	SessionExpired  SessionEnd = "session_expired"
	SessionRevoked  SessionEnd = "session_revoked"
	AccountDisabled SessionEnd = "account_disabled"
	SignedOut       SessionEnd = "signed_out"
)

func retireSessions(ctx context.Context, tx *sql.Tx, where string, reason SessionEnd, args ...any) error {
	retainedUntil := time.Now().AddDate(0, 3, 0).UnixMilli()
	if _, err := tx.ExecContext(ctx, `INSERT INTO session_endings
		SELECT hash, ?, max(?, expires_at) FROM sessions WHERE `+where,
		append([]any{reason, retainedUntil}, args...)...); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE "+where, args...)
	return err
}

func (s *Store) User(ctx context.Context, username string) (model.User, error) {
	var user model.User
	err := s.db.QueryRowContext(ctx, "SELECT name, role, enabled FROM users WHERE name=?", username).
		Scan(&user.Name, &user.Role, &user.Enabled)
	return user, err
}

func (s *Store) Users(ctx context.Context) ([]model.User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name, role, enabled FROM users ORDER BY name COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []model.User{}
	for rows.Next() {
		var user model.User
		if err := rows.Scan(&user.Name, &user.Role, &user.Enabled); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (s *Store) AddUser(ctx context.Context, user model.User) error {
	result, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO users VALUES (?, ?, ?)", user.Name, user.Role, user.Enabled)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrConflict
	}
	return nil
}

func (s *Store) UpdateUser(ctx context.Context, name string, role *string, enabled *bool) (model.User, error) {
	var user model.User
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT name, role, enabled FROM users WHERE name=?", name).
			Scan(&user.Name, &user.Role, &user.Enabled); err != nil {
			return err
		}
		wasAdmin := user.Role == "admin" && user.Enabled
		if role != nil {
			user.Role = *role
		}
		if enabled != nil {
			user.Enabled = *enabled
		}
		if wasAdmin && (user.Role != "admin" || !user.Enabled) {
			var admins int
			if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE role='admin' AND enabled=1").
				Scan(&admins); err != nil {
				return err
			}
			if admins < 2 {
				return ErrLastAdmin
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE users SET role=?, enabled=? WHERE name=?", user.Role, user.Enabled, user.Name); err != nil {
			return err
		}
		if !user.Enabled {
			return retireSessions(ctx, tx, "username=?", AccountDisabled, user.Name)
		}
		return nil
	})
	return user, err
}

func (s *Store) CreateSession(ctx context.Context, username, password, device string, ttl time.Duration) (string, error) {
	return s.createSession(ctx, username, password, device, ttl, "", false)
}

func (s *Store) CreateBrowserSession(ctx context.Context, username, password, device string, ttl time.Duration) (string, error) {
	return s.createSession(ctx, username, password, device, ttl, "", true)
}

// CreatePairedSession checks the granting session in the same transaction that issues the device session.
func (s *Store) CreatePairedSession(ctx context.Context, parentID, device string, ttl time.Duration) (string, error) {
	if parentID == "" {
		return "", sql.ErrNoRows
	}
	return s.createSession(ctx, "", "", device, ttl, parentID, false)
}

func (s *Store) createSession(ctx context.Context, username, password, device string, ttl time.Duration, parentID string, browserLogin bool) (string, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	hash := sha256.Sum256(secret)
	id := hex.EncodeToString(hash[:16])
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		now := time.Now()
		expires := now.Add(ttl).UnixMilli()
		if parentID != "" {
			var parentHash, ciphertext []byte
			var deadline int64
			err := tx.QueryRowContext(ctx, `SELECT s.username,s.hash,s.secret,s.expires_at FROM sessions s
				JOIN users u ON u.name=s.username WHERE s.id=? AND s.browser_login=1 AND s.expires_at>? AND u.enabled=1`, parentID, now.UnixMilli()).
				Scan(&username, &parentHash, &ciphertext, &deadline)
			if err != nil {
				return err
			}
			plain, err := s.box.Open(nil, nil, ciphertext, parentHash)
			if err != nil {
				return err
			}
			password = string(plain)
			expires = min(expires, deadline)
		}
		encrypted := s.box.Seal(nil, nil, []byte(password), hash[:])
		if _, err := tx.ExecContext(ctx, "DELETE FROM session_endings WHERE retained_until <= ?", now.UnixMilli()); err != nil {
			return err
		}
		if err := retireSessions(ctx, tx, "expires_at <= ?", SessionExpired, now.UnixMilli()); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO sessions (hash,id,username,secret,device,created_at,last_seen,expires_at,browser_login)
			SELECT ?, ?, name, ?, ?, ?, ?, ?, ? FROM users WHERE name=? AND enabled=1`,
			hash[:], id, encrypted, device, now.UnixMilli(), now.UnixMilli(), expires, browserLogin, username)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrDisabled
		}
		return retireSessions(ctx, tx, `id IN (
			SELECT id FROM sessions WHERE username=? AND id<>? ORDER BY created_at DESC, id DESC LIMIT -1 OFFSET 11
		)`, SessionRevoked, username, id)
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) Authenticate(ctx context.Context, token string) (Identity, error) {
	var i Identity
	if len(token) != 43 {
		return i, sql.ErrNoRows
	}
	secret, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil {
		return i, sql.ErrNoRows
	}
	hash := sha256.Sum256(secret)
	now := time.Now().UnixMilli()

	var encrypted []byte
	err = s.db.QueryRowContext(ctx, `SELECT u.name, u.role, u.enabled, s.id, s.device,
		s.created_at, s.last_seen, s.expires_at, s.secret, s.browser_login
		FROM sessions s JOIN users u ON u.name=s.username WHERE s.hash=?`, hash[:]).
		Scan(&i.User.Name, &i.User.Role, &i.User.Enabled, &i.Session.ID, &i.Session.Device,
			&i.Session.CreatedAt, &i.Session.LastSeen, &i.Session.ExpiresAt, &encrypted, &i.BrowserLogin)
	if errors.Is(err, sql.ErrNoRows) {
		var reason SessionEnd
		if err := s.db.QueryRowContext(ctx, "SELECT reason FROM session_endings WHERE hash=?", hash[:]).Scan(&reason); err != nil {
			return Identity{}, err
		}
		return Identity{}, reason
	}
	if err != nil {
		return i, err
	}
	if !i.User.Enabled {
		return Identity{}, AccountDisabled
	}
	if i.Session.ExpiresAt <= now {
		return Identity{}, SessionExpired
	}
	password, err := s.box.Open(nil, nil, encrypted, hash[:])
	if err != nil {
		return Identity{}, err
	}
	i.Session.Current = true
	i.Password = string(password)
	if i.Session.LastSeen < now-(5*time.Minute).Milliseconds() {
		if _, err := s.db.ExecContext(ctx, "UPDATE sessions SET last_seen=? WHERE id=? AND last_seen<?", now, i.Session.ID, now); err != nil {
			return Identity{}, err
		}
		i.Session.LastSeen = now
	}
	return i, nil
}

func (s *Store) Sessions(ctx context.Context, identity Identity) ([]model.Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, device, created_at, last_seen, expires_at FROM sessions
		WHERE username=? AND expires_at>? ORDER BY last_seen DESC, created_at DESC`, identity.User.Name, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sessions := []model.Session{}
	for rows.Next() {
		var session model.Session
		if err := rows.Scan(&session.ID, &session.Device, &session.CreatedAt, &session.LastSeen, &session.ExpiresAt); err != nil {
			return nil, err
		}
		session.Current = session.ID == identity.Session.ID
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (s *Store) Revoke(ctx context.Context, username, id string) error {
	return s.EndSession(ctx, username, id, SessionRevoked)
}

func (s *Store) EndSession(ctx context.Context, username, id string, reason SessionEnd) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return retireSessions(ctx, tx, "username=? AND id=?", reason, username, id)
	})
}

func defaultSettings() model.Settings {
	return model.Settings{StreamQuality: "original", WiFiQuality: "original",
		MobileQuality: "original", DownloadQuality: "original", Scrobble: true}
}

func readSettings(row *sql.Row) (model.Settings, error) {
	settings := defaultSettings()
	err := row.Scan(&settings.StreamQuality, &settings.WiFiQuality, &settings.MobileQuality,
		&settings.DownloadQuality, &settings.Scrobble, &settings.Crossfade)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	return settings, err
}

const settingsQuery = `SELECT
	CASE coalesce(wifi_quality,stream_quality) WHEN 'economy' THEN 'compatible' ELSE coalesce(wifi_quality,stream_quality) END,
	coalesce(wifi_quality,stream_quality), coalesce(mobile_quality,stream_quality), download_quality, scrobble, crossfade
	FROM settings WHERE username=?`

func (s *Store) Settings(ctx context.Context, username string) (model.Settings, error) {
	return readSettings(s.db.QueryRowContext(ctx, settingsQuery, username))
}

func (s *Store) UpdateSettings(ctx context.Context, username string, change model.SettingsChange) (model.Settings, error) {
	var settings model.Settings
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO settings (username,stream_quality,wifi_quality,mobile_quality,download_quality,scrobble,crossfade)
			VALUES (:username,coalesce(:legacy,'original'),:wifi,:mobile,coalesce(:download,'original'),coalesce(:scrobble,1),coalesce(:crossfade,0))
			ON CONFLICT(username) DO UPDATE SET
				stream_quality=coalesce(:legacy,settings.stream_quality),
				wifi_quality=CASE WHEN :wifi IS NOT NULL OR :legacy IS NOT NULL THEN :wifi ELSE settings.wifi_quality END,
				mobile_quality=coalesce(excluded.mobile_quality,settings.mobile_quality),
				download_quality=coalesce(:download,settings.download_quality),
				scrobble=coalesce(:scrobble,settings.scrobble),
				crossfade=coalesce(:crossfade,settings.crossfade)`,
			sql.Named("username", username), sql.Named("legacy", change.StreamQuality), sql.Named("wifi", change.WiFiQuality),
			sql.Named("mobile", change.MobileQuality), sql.Named("download", change.DownloadQuality),
			sql.Named("scrobble", change.Scrobble), sql.Named("crossfade", change.Crossfade))
		if err != nil {
			return err
		}
		settings, err = readSettings(tx.QueryRowContext(ctx, settingsQuery, username))
		return err
	})
	return settings, err
}
