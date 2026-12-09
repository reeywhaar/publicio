package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"publicio/internal/app"
)

// An API token is pio_, an id, _, and a secret. The id finds it; the secret is checked against a
// digest, the only form it is kept in, so the database leaked is no token leaked.
const tokenPrefix = "pio_"

// tokenNameMax keeps a name to what fits in a row of the list and a line of the log.
const tokenNameMax = 60

// usedEvery is how stale a token's last use may be on disk, so an agent polling every second is
// not a write every second.
const usedEvery = time.Minute

// Lifetimes are what a token's two expiries are chosen from; "never" turns one off.
var Lifetimes = map[string]time.Duration{
	"1d": 24 * time.Hour, "1w": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour,
	"90d": 90 * 24 * time.Hour, "180d": 180 * 24 * time.Hour, "1y": 365 * 24 * time.Hour,
	"never": 0,
}

// Token is one API token. It acts as the user who issued it: the posts it makes are theirs.
type Token struct {
	ID        string
	UserID    int64
	Name      string
	Scope     string
	CreatedAt time.Time
	// LastUsedAt is zero until it is used.
	LastUsedAt time.Time
	// ExpiresAt is when it ends however it is used, zero for never.
	ExpiresAt time.Time
	// Idle is how long it lasts unused, 0 for as long as it likes.
	Idle time.Duration
	// Temporary is an agent access link's: listed while it works, and deleted once it does not.
	Temporary bool
}

// Ends is when it stops working: the sooner of its expiry and its time unused, zero for never.
func (t Token) Ends() time.Time {
	end := t.ExpiresAt
	if t.Idle > 0 {
		from := t.CreatedAt
		if t.LastUsedAt.After(from) {
			from = t.LastUsedAt
		}
		if idle := from.Add(t.Idle); end.IsZero() || idle.Before(end) {
			end = idle
		}
	}
	return end
}

// Expired is whether it has stopped working by now.
func (t Token) Expired(now time.Time) bool {
	end := t.Ends()
	return !end.IsZero() && !now.Before(end)
}

const tokenColumns = `id, user_id, name, scope, created_at, last_used_at, expires_at, idle, temporary`

func scanToken(row interface{ Scan(...any) error }) (Token, error) {
	var (
		t                        Token
		created, used, exp, idle int64
	)
	err := row.Scan(&t.ID, &t.UserID, &t.Name, &t.Scope, &created, &used, &exp, &idle, &t.Temporary)
	t.CreatedAt, t.LastUsedAt, t.ExpiresAt = fromUnix(created), fromUnix(used), fromUnix(exp)
	t.Idle = time.Duration(idle) * time.Second
	return t, err
}

// Tokens is a user's tokens, newest first: an agent's while it works, and never once it does
// not, which the sweep deletes within the hour and this does not wait for.
func (s *Store) Tokens(ctx context.Context, userID int64) ([]Token, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT `+tokenColumns+` FROM tokens WHERE user_id = ? ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("tokens: %w", err)
	}
	defer rows.Close()
	now := s.Now()
	out := []Token{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, fmt.Errorf("tokens: %w", err)
		}
		if t.Temporary && t.Expired(now) {
			continue
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// IssueToken makes a token, and returns it with its whole text, which is never available again.
func (s *Store) IssueToken(ctx context.Context, userID int64, name, scope, expiresIn, idleFor string) (Token, string, error) {
	name = strings.TrimSpace(name)
	life, okLife := Lifetimes[expiresIn]
	idle, okIdle := Lifetimes[idleFor]
	switch {
	case name == "" || len([]rune(name)) > tokenNameMax:
		return Token{}, "", Invalid("A token's name is 1 to %d characters.", tokenNameMax)
	case strings.ContainsFunc(name, unicode.IsControl):
		return Token{}, "", Invalid("A token's name is one line.")
	case scope != app.ScopeRead && scope != app.ScopeWrite:
		return Token{}, "", Invalid("A token reads, or reads and writes: scope is %q or %q.", app.ScopeRead, app.ScopeWrite)
	case !okLife || !okIdle:
		return Token{}, "", Invalid("A token expires after 1d, 1w, 30d, 90d, 180d, 1y or never.")
	}
	now := s.Now()
	t := Token{UserID: userID, Name: name, Scope: scope, CreatedAt: now, Idle: idle}
	if life > 0 {
		t.ExpiresAt = now.Add(life)
	}
	text, err := s.insertToken(ctx, &t)
	if isUnique(err) {
		return Token{}, "", Conflict("You have a token named %s already; the log names a token's requests by its name.", name)
	}
	return t, text, err
}

// IssueTemporary makes an agent access link's token, which works for life and is then deleted.
// It is named by its id, which the log names its requests by: one agent's from the next.
func (s *Store) IssueTemporary(ctx context.Context, userID int64, scope string, life time.Duration) (Token, string, error) {
	if scope != app.ScopeRead && scope != app.ScopeWrite {
		return Token{}, "", Invalid("An agent reads, or reads and writes: scope is %q or %q.", app.ScopeRead, app.ScopeWrite)
	}
	now := s.Now()
	t := Token{UserID: userID, Scope: scope, CreatedAt: now, ExpiresAt: now.Add(life), Temporary: true}
	text, err := s.insertToken(ctx, &t)
	return t, text, err
}

// insertToken mints t's id and secret, writes it down, and returns its whole text.
func (s *Store) insertToken(ctx context.Context, t *Token) (string, error) {
	id := make([]byte, 8)
	secret := make([]byte, 32)
	rand.Read(id)
	rand.Read(secret)
	t.ID = hex.EncodeToString(id)
	if t.Temporary {
		t.Name = "Agent access " + t.ID[:6]
	}
	text := base64.RawURLEncoding.EncodeToString(secret)
	sum := sha256.Sum256([]byte(text))
	_, err := s.writer.ExecContext(ctx,
		`INSERT INTO tokens (id, user_id, name, scope, hash, created_at, expires_at, idle, temporary)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.UserID, t.Name, t.Scope, hex.EncodeToString(sum[:]), unix(t.CreatedAt),
		unix(t.ExpiresAt), int64(t.Idle/time.Second), t.Temporary)
	if err != nil {
		return "", fmt.Errorf("issue a token: %w", err)
	}
	return tokenPrefix + t.ID + "_" + text, nil
}

// Token is one of a user's tokens, or ErrNotFound.
func (s *Store) Token(ctx context.Context, userID int64, id string) (Token, error) {
	t, err := scanToken(s.reader.QueryRowContext(ctx,
		`SELECT `+tokenColumns+` FROM tokens WHERE id = ? AND user_id = ?`, id, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return Token{}, NotFound("There is no such token; it may have been revoked already.")
	}
	return t, err
}

// ExtendMax is the longest an agent's token is let run from now, however often it is extended: an
// agent working longer than a day has a token of its own.
const ExtendMax = 24 * time.Hour

// ExtendToken gives one of a user's agent tokens more time, by on from when it would stop, or
// from now when that is past, and never more than ExtendMax from now.
func (s *Store) ExtendToken(ctx context.Context, userID int64, id string, by time.Duration) (Token, error) {
	t, err := s.Token(ctx, userID, id)
	if err != nil {
		return Token{}, err
	}
	if !t.Temporary {
		return Token{}, Invalid("Only an agent's token is extended; another lasts as long as it was issued for.")
	}
	now := s.Now()
	from := t.ExpiresAt
	if from.Before(now) {
		from = now
	}
	until := from.Add(by)
	if limit := now.Add(ExtendMax); until.After(limit) {
		until = limit
	}
	if _, err := s.writer.ExecContext(ctx, `UPDATE tokens SET expires_at = ? WHERE id = ?`, unix(until), id); err != nil {
		return Token{}, fmt.Errorf("extend a token: %w", err)
	}
	t.ExpiresAt = until
	return t, nil
}

// RevokeToken ends one of a user's tokens at once.
func (s *Store) RevokeToken(ctx context.Context, userID int64, id string) (Token, error) {
	t, err := s.Token(ctx, userID, id)
	if err != nil {
		return Token{}, err
	}
	if _, err := s.writer.ExecContext(ctx, `DELETE FROM tokens WHERE id = ?`, id); err != nil {
		return Token{}, fmt.Errorf("revoke a token: %w", err)
	}
	return t, nil
}

// VerifyToken is the token a request's text is, if it is one that still works, and notes its use.
func (s *Store) VerifyToken(ctx context.Context, text string) (Token, bool, error) {
	rest, ok := strings.CutPrefix(text, tokenPrefix)
	if !ok {
		return Token{}, false, nil
	}
	// The id is hex and has no underscore; the secret, base64url, may.
	id, secret, ok := strings.Cut(rest, "_")
	if !ok {
		return Token{}, false, nil
	}
	var (
		t                        Token
		hash                     string
		created, used, exp, idle int64
	)
	err := s.reader.QueryRowContext(ctx, `SELECT `+tokenColumns+`, hash FROM tokens WHERE id = ?`, id).
		Scan(&t.ID, &t.UserID, &t.Name, &t.Scope, &created, &used, &exp, &idle, &t.Temporary, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return Token{}, false, nil
	}
	if err != nil {
		return Token{}, false, fmt.Errorf("verify a token: %w", err)
	}
	t.CreatedAt, t.LastUsedAt, t.ExpiresAt = fromUnix(created), fromUnix(used), fromUnix(exp)
	t.Idle = time.Duration(idle) * time.Second
	sum := sha256.Sum256([]byte(secret))
	if subtle.ConstantTimeCompare([]byte(hash), []byte(hex.EncodeToString(sum[:]))) != 1 {
		return Token{}, false, nil
	}
	now := s.Now()
	if t.Expired(now) {
		return Token{}, false, nil
	}
	if now.Sub(t.LastUsedAt) >= usedEvery {
		// A use not written down is a token that may expire unused a minute early; a token
		// refused because the disk is full would be worse.
		s.writer.ExecContext(ctx, `UPDATE tokens SET last_used_at = ? WHERE id = ?`, unix(now), id)
		t.LastUsedAt = now
	}
	return t, true, nil
}

// SweepTokens deletes agent access tokens past working, rather than keeping one in the list for
// every time somebody let an agent in, and says how many went.
func (s *Store) SweepTokens(ctx context.Context) (int64, error) {
	res, err := s.writer.ExecContext(ctx,
		`DELETE FROM tokens WHERE temporary = 1 AND expires_at <= ?`, unix(s.Now()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
