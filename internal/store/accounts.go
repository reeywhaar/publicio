package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

// Platforms a post can go to.
const PlatformInstagram = "instagram"

// Account is one user's connection to an account on a platform, which their posts are published
// to. Two users connecting the same account have one each.
type Account struct {
	ID int64
	// UserID is whose it is: who connected it, and the only one who sees it and its posts.
	UserID     int64
	Platform   string
	ExternalID string
	Username   string
	Name       string
	// PictureURL is where Instagram last said its picture was: an address it signs to stop
	// working within days, so only ever fetched from, at once. PictureKey is the picture as kept
	// here, served at /pictures/<key>; "" when none is.
	PictureURL string
	PictureKey string
	// AccessToken never leaves this process; "" only in an account disconnected when that was
	// still something to do, which needs connecting again. One token
	// may be several accounts', shared in one sign-in.
	AccessToken string
	// TokenExpiresAt is zero for a token that does not run out.
	TokenExpiresAt time.Time
	// TokenCheckedAt is when the token was last seen to reach the account.
	TokenCheckedAt time.Time
	ConnectedAt    time.Time
	// Problem is why it cannot be posted to, as the platform said, "" when nothing did.
	Problem string
	// WarnedAt is when its user was last mailed that it needs connecting again.
	WarnedAt time.Time
}

// Account states, worked out rather than kept.
const (
	AccountConnected = "connected"
	AccountExpired   = "expired"
	AccountBroken    = "broken"
)

// State is whether it can be posted to now, and if not, why not.
func (a Account) State(now time.Time) string {
	switch {
	case a.AccessToken == "", a.Problem != "":
		return AccountBroken
	case !a.TokenExpiresAt.IsZero() && !now.Before(a.TokenExpiresAt):
		return AccountExpired
	}
	return AccountConnected
}

const accountColumns = `id, user_id, platform, external_id, username, name, picture_url,
	coalesce((SELECT key FROM account_pictures WHERE account_id = accounts.id), ''), access_token,
	token_expires_at, token_checked_at, connected_at, problem, warned_at`

func scanAccount(row interface{ Scan(...any) error }) (Account, error) {
	var (
		a                                 Account
		expires, checked, connected, warn int64
	)
	err := row.Scan(&a.ID, &a.UserID, &a.Platform, &a.ExternalID, &a.Username, &a.Name, &a.PictureURL, &a.PictureKey, &a.AccessToken,
		&expires, &checked, &connected, &a.Problem, &warn)
	a.TokenExpiresAt, a.TokenCheckedAt = fromUnix(expires), fromUnix(checked)
	a.ConnectedAt, a.WarnedAt = fromUnix(connected), fromUnix(warn)
	return a, err
}

// Accounts is every user's every account, by platform and then name: for the queue, which looks
// after them all.
func (s *Store) Accounts(ctx context.Context) ([]Account, error) {
	return s.accounts(ctx, `SELECT `+accountColumns+` FROM accounts ORDER BY platform, username COLLATE NOCASE, id`)
}

// AccountsOf is one user's accounts, by platform and then name.
func (s *Store) AccountsOf(ctx context.Context, userID int64) ([]Account, error) {
	return s.accounts(ctx, `SELECT `+accountColumns+` FROM accounts WHERE user_id = ?
		ORDER BY platform, username COLLATE NOCASE, id`, userID)
}

func (s *Store) accounts(ctx context.Context, query string, args ...any) ([]Account, error) {
	rows, err := s.reader.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("accounts: %w", err)
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, fmt.Errorf("accounts: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AccountOf is one of a user's accounts, or ErrNotFound for one that is not, or is somebody
// else's.
func (s *Store) AccountOf(ctx context.Context, userID, id int64) (Account, error) {
	a, err := s.Account(ctx, id)
	if err == nil && a.UserID != userID {
		return Account{}, NotFound("There is no account %d.", id)
	}
	return a, err
}

// Account is one account, whoever's, or ErrNotFound: for the queue, and for what has checked whose
// it is already.
func (s *Store) Account(ctx context.Context, id int64) (Account, error) {
	a, err := scanAccount(s.reader.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, NotFound("There is no account %d.", id)
	}
	if err != nil {
		return Account{}, fmt.Errorf("account: %w", err)
	}
	return a, nil
}

// Connect keeps an account as a platform has just let its user connect it: a new one, or one of
// theirs known already, by the platform's id for it, with its new token, and nothing wrong with
// it any more. Somebody else's connection to the same account is theirs, and left alone.
func (s *Store) Connect(ctx context.Context, a Account) (Account, error) {
	now := s.Now()
	var id int64
	err := s.writer.QueryRowContext(ctx,
		`INSERT INTO accounts (user_id, platform, external_id, username, name, picture_url, access_token,
		   token_expires_at, token_checked_at, connected_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (user_id, platform, external_id) DO UPDATE SET
		   username = excluded.username, name = excluded.name, picture_url = excluded.picture_url,
		   access_token = excluded.access_token, token_expires_at = excluded.token_expires_at,
		   token_checked_at = excluded.token_checked_at, connected_at = excluded.connected_at,
		   problem = '', warned_at = 0
		 RETURNING id`,
		a.UserID, a.Platform, a.ExternalID, a.Username, a.Name, a.PictureURL, a.AccessToken,
		unix(a.TokenExpiresAt), unix(now), unix(now)).Scan(&id)
	if err != nil {
		return Account{}, fmt.Errorf("connect an account: %w", err)
	}
	return s.Account(ctx, id)
}

// nullID is a user's id for a column that may hold none.
func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// Checked notes that an account's token still reaches it, and keeps the account as it is now: a
// username changed on Instagram is changed here.
func (s *Store) Checked(ctx context.Context, id int64, username, name, picture string) error {
	_, err := s.writer.ExecContext(ctx,
		`UPDATE accounts SET username = coalesce(nullif(?, ''), username), name = ?, picture_url = ?,
		   token_checked_at = ?
		 WHERE id = ? AND access_token <> ''`, username, name, picture, unix(s.Now()), id)
	return err
}

// SetProblem says why an account cannot be posted to, until it is connected again.
func (s *Store) SetProblem(ctx context.Context, id int64, problem string) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE accounts SET problem = ? WHERE id = ?`, truncate(problem, 1000), id)
	return err
}

// Warned notes that an account's user has been mailed about it.
func (s *Store) Warned(ctx context.Context, id int64) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE accounts SET warned_at = ? WHERE id = ?`, unix(s.Now()), id)
	return err
}

// RemoveAccount deletes one of a user's accounts and every post of it. Not while one is being
// published.
func (s *Store) RemoveAccount(ctx context.Context, userID, id int64) (Account, error) {
	a, err := s.AccountOf(ctx, userID, id)
	if err != nil {
		return Account{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		var busy int
		if err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM posts WHERE account_id = ? AND status = ?`, id, StatusPublishing).Scan(&busy); err != nil {
			return err
		}
		if busy > 0 {
			return Conflict("A post of this account is being published. Remove it once that is done.")
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, id)
		return err
	})
	if err != nil {
		return Account{}, err
	}
	return a, nil
}

// PostCounts is how many posts an account has, by status.
func (s *Store) PostCounts(ctx context.Context, accountID int64) (map[string]int, error) {
	rows, err := s.reader.QueryContext(ctx,
		`SELECT status, count(*) FROM posts WHERE account_id = ? GROUP BY status`, accountID)
	if err != nil {
		return nil, fmt.Errorf("count posts: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var (
			status string
			n      int
		)
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// Picture is an account's picture as kept: its type and its bytes.
type Picture struct {
	Type string
	Data []byte
}

// KeepPicture keeps an account's picture, fetched from Instagram. The same picture as kept already
// keeps its key, so what browsers have cached of it stays good; a new one gets a new key.
func (s *Store) KeepPicture(ctx context.Context, accountID int64, p Picture) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var was []byte
		err := tx.QueryRowContext(ctx, `SELECT data FROM account_pictures WHERE account_id = ?`, accountID).Scan(&was)
		switch {
		case err == nil && bytes.Equal(was, p.Data):
			_, err = tx.ExecContext(ctx, `UPDATE account_pictures SET kept_at = ? WHERE account_id = ?`,
				unix(s.Now()), accountID)
			return err
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO account_pictures (account_id, key, type, data, kept_at) VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT (account_id) DO UPDATE SET
			   key = excluded.key, type = excluded.type, data = excluded.data, kept_at = excluded.kept_at`,
			accountID, pictureKey(), p.Type, p.Data, unix(s.Now()))
		return err
	})
}

// PictureByKey is the picture kept under a key, for anybody who has the key.
func (s *Store) PictureByKey(ctx context.Context, key string) (Picture, error) {
	var p Picture
	err := s.reader.QueryRowContext(ctx, `SELECT type, data FROM account_pictures WHERE key = ?`, key).
		Scan(&p.Type, &p.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return Picture{}, NotFound("There is no such picture.")
	}
	return p, err
}

// pictureKey is 32 random bytes, as a media id is: an address nobody guesses.
func pictureKey() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
