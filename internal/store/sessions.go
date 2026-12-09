package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// How long a session lasts and how often its window is pushed forward.
//
// The throttle is not an optimization: without it every request rewrites the row and emits a
// Set-Cookie, for a window measured in days.
const (
	SessionLifetime = 30 * 24 * time.Hour
	SessionRefresh  = time.Hour
)

// userAgentMax is how much of the browser's description of itself is kept.
const userAgentMax = 400

// ipMax bounds an address kept: the longest IPv6 one, with room to spare.
const ipMax = 64

// Session is one live sign-in.
//
// There is no field holding the cookie value and no way to get one from this package. The
// table is keyed by sha256 of it, so nothing readable ever contains something replayable.
type Session struct {
	// ID names the session in public, derived from what the table is keyed by, so it can be
	// shown and revoked without the cookie value ever leaving the browser that holds it.
	ID     string
	UserID int64
	// UserAgent and IP are where it was last seen from: on signing in, and each time its window
	// slides.
	UserAgent  string
	IP         string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// Secret is 32 random bytes, for a cookie value or a link's token.
func Secret() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// SessionID names in public the session presenting this token, without a lookup.
func SessionID(token string) string { return sessionID(hashToken(token)) }

// sessionID is 48 bits of a hash of the stored hash: enough to tell a person's few sessions
// apart, and nothing that leads back to a cookie.
func sessionID(idHash []byte) string {
	sum := sha256.Sum256(idHash)
	return "s_" + hex.EncodeToString(sum[:])[:12]
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// CreateSession signs a user in. token is the cookie value; only its hash is stored.
func (s *Store) CreateSession(ctx context.Context, userID int64, token, userAgent, ip string) (*Session, error) {
	now := s.Now()
	expires := now.Add(SessionLifetime)
	userAgent = truncate(userAgent, userAgentMax)
	ip = truncate(ip, ipMax)
	_, err := s.writer.ExecContext(ctx,
		`INSERT INTO sessions (id_hash, user_id, user_agent, ip, created_at, last_seen_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		hashToken(token), userID, userAgent, ip, unix(now), unix(now), unix(expires))
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	return &Session{
		ID: SessionID(token), UserID: userID, UserAgent: userAgent, IP: ip,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: expires,
	}, nil
}

const sessionColumns = `id_hash, user_id, user_agent, ip, created_at, last_seen_at, expires_at`

func scanSession(row interface{ Scan(...any) error }) (Session, error) {
	var (
		sess                       Session
		idHash                     []byte
		created, lastSeen, expires int64
	)
	err := row.Scan(&idHash, &sess.UserID, &sess.UserAgent, &sess.IP, &created, &lastSeen, &expires)
	sess.ID = sessionID(idHash)
	sess.CreatedAt = fromUnix(created)
	sess.LastSeenAt = fromUnix(lastSeen)
	sess.ExpiresAt = fromUnix(expires)
	return sess, err
}

// SessionByToken returns a live session, or ErrNotFound. Expiry is applied in the query.
func (s *Store) SessionByToken(ctx context.Context, token string) (*Session, error) {
	sess, err := scanSession(s.reader.QueryRowContext(ctx,
		`SELECT `+sessionColumns+` FROM sessions WHERE id_hash = ? AND expires_at > ?`,
		hashToken(token), unix(s.Now())))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("session: %w", err)
	}
	return &sess, nil
}

// TouchSession slides the window forward, with where it was seen from, and reports whether it
// moved.
func (s *Store) TouchSession(ctx context.Context, token, userAgent, ip string) (time.Time, bool, error) {
	now := s.Now()
	expires := now.Add(SessionLifetime)
	res, err := s.writer.ExecContext(ctx,
		`UPDATE sessions SET last_seen_at = ?, expires_at = ?, user_agent = ?, ip = ?
		   WHERE id_hash = ? AND last_seen_at <= ?`,
		unix(now), unix(expires), truncate(userAgent, userAgentMax), truncate(ip, ipMax),
		hashToken(token), unix(now.Add(-SessionRefresh)))
	if err != nil {
		return time.Time{}, false, fmt.Errorf("touch session: %w", err)
	}
	n, _ := res.RowsAffected()
	return expires, n > 0, nil
}

// DeleteSession signs one session out. One already gone is not an error: a sign-out is a
// statement about the future.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = ?`, hashToken(token))
	return err
}

// SweepSessions collects lapsed rows, which are already unusable.
func (s *Store) SweepSessions(ctx context.Context) (int64, error) {
	res, err := s.writer.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, unix(s.Now()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Sessions is every live sign-in of a user, the most recently used first.
func (s *Store) Sessions(ctx context.Context, userID int64) ([]Session, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT `+sessionColumns+` FROM sessions WHERE user_id = ? AND expires_at > ?
		  ORDER BY last_seen_at DESC`, userID, unix(s.Now()))
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("list sessions: %w", err)
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

// RevokeSession signs one of a user's sessions out by its public id, or answers ErrNotFound.
func (s *Store) RevokeSession(ctx context.Context, userID int64, id string) error {
	rows, err := s.reader.QueryContext(ctx, `SELECT id_hash FROM sessions WHERE user_id = ?`, userID)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	var target []byte
	for rows.Next() {
		var idHash []byte
		if err := rows.Scan(&idHash); err != nil {
			rows.Close()
			return fmt.Errorf("revoke session: %w", err)
		}
		if sessionID(idHash) == id {
			target = idHash
			break
		}
	}
	rows.Close()
	if target == nil {
		return NotFound("There is no such session; it may have been signed out already.")
	}
	_, err = s.writer.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = ?`, target)
	return err
}

// RevokeOtherSessions signs out every session of a user's but the one presenting token, and
// says how many.
func (s *Store) RevokeOtherSessions(ctx context.Context, userID int64, token string) (int64, error) {
	res, err := s.writer.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = ? AND id_hash <> ?`, userID, hashToken(token))
	if err != nil {
		return 0, fmt.Errorf("revoke sessions: %w", err)
	}
	return res.RowsAffected()
}
