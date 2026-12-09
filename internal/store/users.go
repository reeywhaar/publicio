package store

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

// PasswordMin and PasswordMax bound a password: bcrypt reads 72 bytes and ignores the rest, and a
// password whose end is ignored is not the password somebody thinks it is.
const (
	PasswordMin = 8
	PasswordMax = 72
)

// usernameMax keeps a username to what fits a line of the list and a letter's greeting.
const usernameMax = 64

// User is somebody who signs in, known by their username. Every user may do everything: accounts
// and posts are the instance's, and a post remembers who wrote it.
type User struct {
	ID       int64
	Username string
	// Email is an address the user proved they read, or "": where a link to get back in goes,
	// and what they are told.
	Email     string
	Notify    Notify
	CreatedAt time.Time
}

// Notify is what a user is mailed about, to their email when they have one.
type Notify struct {
	// Published and Failed are their own posts' outcomes.
	Published bool
	Failed    bool
	// Tokens is an account they connected needing to be connected again.
	Tokens bool
}

// bcryptCost is a variable so a test suite need not spend a second on every password it sets.
var bcryptCost = 12

// SetBcryptCost is for tests.
func SetBcryptCost(cost int) { bcryptCost = cost }

// dummyHash is compared against when there is no such user, so a refusal takes as long whether
// or not the username is somebody's.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("publicio: nobody has this password"), bcrypt.MinCost)

const userColumns = `id, username, coalesce(email, ''), notify_published, notify_failed, notify_tokens, created_at`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var (
		u       User
		created int64
	)
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.Notify.Published, &u.Notify.Failed, &u.Notify.Tokens, &created)
	u.CreatedAt = fromUnix(created)
	return u, err
}

// cleanUsername is a username as kept: trimmed, one line, and short.
func cleanUsername(username string) (string, error) {
	username = strings.TrimSpace(username)
	switch {
	case username == "":
		return "", Invalid("A username is required.")
	case len([]rune(username)) > usernameMax:
		return "", Invalid("A username is at most %d characters.", usernameMax)
	case strings.ContainsFunc(username, unicode.IsControl):
		return "", Invalid("A username is one line.")
	}
	return username, nil
}

// CleanEmail is an address as kept: trimmed, and checked to be one address and nothing else.
func CleanEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || a.Name != "" || len(email) > 254 {
		return "", Invalid("%q is not an email address.", email)
	}
	return email, nil
}

func checkPassword(password string) error {
	switch {
	case len(password) < PasswordMin:
		return Invalid("A password is at least %d characters.", PasswordMin)
	case len(password) > PasswordMax:
		return Invalid("A password is at most %d bytes.", PasswordMax)
	}
	return nil
}

func hashPassword(password string) (string, error) {
	if err := checkPassword(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// MakeUser makes a user who signs in with this username and password.
func (s *Store) MakeUser(ctx context.Context, username, password string) (User, error) {
	username, err := cleanUsername(username)
	if err != nil {
		return User{}, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	res, err := s.writer.ExecContext(ctx,
		`INSERT INTO users (username, password, created_at) VALUES (?, ?, ?)`,
		username, hash, unix(s.Now()))
	if isUnique(err) {
		return User{}, Conflict("The username %s is taken. Choose another.", username)
	}
	if err != nil {
		return User{}, fmt.Errorf("make a user: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.User(ctx, id)
}

// CanSignIn reports whether anybody can. Nothing else decides whether the server logs an
// invitation at startup.
func (s *Store) CanSignIn(ctx context.Context) (bool, error) {
	var n int
	err := s.reader.QueryRowContext(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n > 0, err
}

// User is one user, or ErrNotFound.
func (s *Store) User(ctx context.Context, id int64) (User, error) {
	u, err := scanUser(s.reader.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, NotFound("There is no such user.")
	}
	if err != nil {
		return User{}, fmt.Errorf("user: %w", err)
	}
	return u, nil
}

// UserNamed is the user with that username, whatever its case, or ErrNotFound.
func (s *Store) UserNamed(ctx context.Context, username string) (User, error) {
	username = strings.TrimSpace(username)
	u, err := scanUser(s.reader.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE username = ?`, username))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, NotFound("There is no user %s.", username)
	}
	if err != nil {
		return User{}, fmt.Errorf("user: %w", err)
	}
	return u, nil
}

// UserByEmail is the user who proved they read that address, or ErrNotFound.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	u, err := scanUser(s.reader.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE email = ?`, strings.TrimSpace(email)))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, NotFound("Nobody has that address.")
	}
	if err != nil {
		return User{}, fmt.Errorf("user: %w", err)
	}
	return u, nil
}

// Users is every user, by username.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY username`)
	if err != nil {
		return nil, fmt.Errorf("users: %w", err)
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("users: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ErrRefused is a username and a password that do not match a user.
var ErrRefused = errors.New("refused")

// Authenticate is the user a username and a password are, or ErrRefused, in the same time
// whether or not the username is somebody's.
func (s *Store) Authenticate(ctx context.Context, username, password string) (User, error) {
	var (
		id   int64
		hash string
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT id, password FROM users WHERE username = ?`, strings.TrimSpace(username)).Scan(&id, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return User{}, fmt.Errorf("authenticate: %w", err)
	}
	if hash == "" {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return User{}, ErrRefused
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, ErrRefused
	}
	return s.User(ctx, id)
}

// SetPassword gives a user a new password, and signs out every session of theirs but the one
// presenting keep, which is "" to sign out all of them: a password changed because it leaked has
// to end the sessions made with it. Their reset links go too: one sent before is not wanted now.
func (s *Store) SetPassword(ctx context.Context, userID int64, password, keep string) error {
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE users SET password = ? WHERE id = ?`, hash, userID)
		if err != nil {
			return fmt.Errorf("set a password: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return NotFound("There is no such user.")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id_hash <> ?`, userID, hashToken(keep)); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM links WHERE user_id = ?`, userID)
		return err
	})
}

// SetNotify changes what a user is mailed about.
func (s *Store) SetNotify(ctx context.Context, userID int64, notify Notify) (User, error) {
	_, err := s.writer.ExecContext(ctx,
		`UPDATE users SET notify_published = ?, notify_failed = ?, notify_tokens = ? WHERE id = ?`,
		notify.Published, notify.Failed, notify.Tokens, userID)
	if err != nil {
		return User{}, fmt.Errorf("set what is mailed: %w", err)
	}
	return s.User(ctx, userID)
}

// DeleteUser removes a user, their sessions, links and tokens. Their posts and the accounts they
// connected stay, without them. The last user cannot be removed: nobody could sign in to put
// another back.
func (s *Store) DeleteUser(ctx context.Context, id int64) (User, error) {
	u, err := s.User(ctx, id)
	if err != nil {
		return User{}, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		var others int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE id <> ?`, id).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			return Conflict("%s is the only user, and is kept so somebody can sign in.", u.Username)
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
		return err
	})
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// Link kinds.
const (
	// LinkInvitation makes a user, under a username its holder chooses.
	LinkInvitation = "invitation"
	// LinkReset sets one user's password.
	LinkReset = "reset"
)

// LinkLifetime is how long a link works: a day, to pass it on and use it, and short enough that
// one forwarded or left in an inbox is dead before it is anybody's.
const LinkLifetime = 24 * time.Hour

// Link is what a link is for.
type Link struct {
	Kind string
	// User is a reset's user, and zero for an invitation.
	User      User
	ExpiresAt time.Time
}

// Invite makes an invitation and returns its token, readable this once. by is the user who made
// it, 0 for the server, whose own invitation replaces the one it made before.
func (s *Store) Invite(ctx context.Context, by int64) (string, Link, error) {
	token, err := Secret()
	if err != nil {
		return "", Link{}, err
	}
	now := s.Now()
	link := Link{Kind: LinkInvitation, ExpiresAt: now.Add(LinkLifetime)}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if by == 0 {
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM links WHERE kind = ? AND created_by IS NULL`, LinkInvitation); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO links (id_hash, kind, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
			hashToken(token), LinkInvitation, nullID(by), unix(now), unix(link.ExpiresAt))
		return err
	})
	if err != nil {
		return "", Link{}, fmt.Errorf("make an invitation: %w", err)
	}
	return token, link, nil
}

// ResetLink makes a link for a user to set a new password from, in place of any they had, and
// returns its token, readable this once. by is who made it, 0 for the server or the user's own
// asking.
func (s *Store) ResetLink(ctx context.Context, userID, by int64) (string, Link, error) {
	u, err := s.User(ctx, userID)
	if err != nil {
		return "", Link{}, err
	}
	token, err := Secret()
	if err != nil {
		return "", Link{}, err
	}
	now := s.Now()
	link := Link{Kind: LinkReset, User: u, ExpiresAt: now.Add(LinkLifetime)}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM links WHERE user_id = ?`, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO links (id_hash, kind, user_id, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
			hashToken(token), LinkReset, userID, nullID(by), unix(now), unix(link.ExpiresAt))
		return err
	})
	if err != nil {
		return "", Link{}, fmt.Errorf("make a link: %w", err)
	}
	return token, link, nil
}

// VoidLink throws a link away: one that was never sent.
func (s *Store) VoidLink(ctx context.Context, token string) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM links WHERE id_hash = ?`, hashToken(token))
	return err
}

// ErrLinkDead is a link used, replaced, expired, or never one.
var ErrLinkDead = NotFound("That link has been used, replaced or has expired. Ask for a new one.")

// LinkFor is what a link's token is for, while it works.
func (s *Store) LinkFor(ctx context.Context, token string) (Link, error) {
	var (
		l       Link
		userID  sql.NullInt64
		expires int64
	)
	err := s.reader.QueryRowContext(ctx,
		`SELECT kind, user_id, expires_at FROM links WHERE id_hash = ? AND expires_at > ?`,
		hashToken(token), unix(s.Now())).Scan(&l.Kind, &userID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return Link{}, ErrLinkDead
	}
	if err != nil {
		return Link{}, fmt.Errorf("link: %w", err)
	}
	l.ExpiresAt = fromUnix(expires)
	if userID.Valid {
		if l.User, err = s.User(ctx, userID.Int64); err != nil {
			return Link{}, err
		}
	}
	return l, nil
}

// UseLink spends a link: an invitation makes a user with the username and password given,
// and a reset sets its user's password, ending every session of theirs.
//
// What is given is checked before the link is touched, so a typo or a username taken leaves it
// unspent; then it is spent first, so of two requests racing on one link, one goes on.
func (s *Store) UseLink(ctx context.Context, token, username, password string) (User, error) {
	l, err := s.LinkFor(ctx, token)
	if err != nil {
		return User{}, err
	}
	if err := checkPassword(password); err != nil {
		return User{}, err
	}
	if l.Kind == LinkInvitation {
		if username, err = cleanUsername(username); err != nil {
			return User{}, err
		}
		if _, err := s.UserNamed(ctx, username); err == nil {
			return User{}, Conflict("The username %s is taken. Choose another.", username)
		}
	}
	res, err := s.writer.ExecContext(ctx,
		`DELETE FROM links WHERE id_hash = ? AND expires_at > ?`, hashToken(token), unix(s.Now()))
	if err != nil {
		return User{}, fmt.Errorf("spend a link: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return User{}, ErrLinkDead
	}
	if l.Kind == LinkInvitation {
		return s.MakeUser(ctx, username, password)
	}
	if err := s.SetPassword(ctx, l.User.ID, password, ""); err != nil {
		return User{}, err
	}
	return s.User(ctx, l.User.ID)
}

// SweepLinks deletes lapsed links and codes, which are already unusable.
func (s *Store) SweepLinks(ctx context.Context) (int64, error) {
	now := unix(s.Now())
	res, err := s.writer.ExecContext(ctx, `DELETE FROM links WHERE expires_at <= ?`, now)
	if err != nil {
		return 0, err
	}
	if _, err := s.writer.ExecContext(ctx, `DELETE FROM email_pending WHERE expires_at <= ?`, now); err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// A code is eight characters of Crockford's base32, read off a mail and typed into a form.
//
// Forty bits is not a key and need not be: it is bounded to five tries, expires in fifteen
// minutes, and proves nothing but that its reader reads that address.
const (
	CodeLen      = 8
	CodeLifetime = 15 * time.Minute
	CodeAttempts = 5
)

// StartEmail mints a code for an address and returns it, to be sent. Until it comes back the
// address is not the user's, so a flow abandoned anywhere leaves what was there.
//
// An attempt replaces the one before: starting again is what somebody does when the mail did not
// come, and two live codes are two chances at one guess.
func (s *Store) StartEmail(ctx context.Context, userID int64, email string) (string, error) {
	email, err := CleanEmail(email)
	if err != nil {
		return "", err
	}
	code := newCode()
	now := s.Now()
	_, err = s.writer.ExecContext(ctx,
		`INSERT INTO email_pending (user_id, email, code_hash, created_at, expires_at, attempts)
		 VALUES (?, ?, ?, ?, ?, 0)
		 ON CONFLICT (user_id) DO UPDATE SET
		   email = excluded.email, code_hash = excluded.code_hash,
		   created_at = excluded.created_at, expires_at = excluded.expires_at, attempts = 0`,
		userID, email, hashToken(code), unix(now), unix(now.Add(CodeLifetime)))
	if err != nil {
		return "", fmt.Errorf("start proving an address: %w", err)
	}
	return code, nil
}

// DropEmail throws an attempt away, leaving the address that was proved before.
func (s *Store) DropEmail(ctx context.Context, userID int64) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM email_pending WHERE user_id = ?`, userID)
	return err
}

// ConfirmEmail proves an address with its code and makes it the user's. A wrong code counts
// against the attempt, which is thrown away at the fifth: a lockout is a state somebody waits
// out, and starting again is faster and no weaker.
//
// One address, one user, held by whoever proved it last: whoever reads that inbox today is who a
// link sent to it would reach.
func (s *Store) ConfirmEmail(ctx context.Context, userID int64, code string) (User, error) {
	var (
		email    string
		hash     []byte
		expires  int64
		attempts int
	)
	err := s.writer.QueryRowContext(ctx,
		`SELECT email, code_hash, expires_at, attempts FROM email_pending WHERE user_id = ?`,
		userID).Scan(&email, &hash, &expires, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, NotFound("There is no code waiting. Ask for another.")
	}
	if err != nil {
		return User{}, fmt.Errorf("prove an address: %w", err)
	}
	if !s.Now().Before(fromUnix(expires)) {
		return User{}, NotFound("That code has expired. Ask for another.")
	}
	if subtle.ConstantTimeCompare(hash, hashToken(NormalizeCode(code))) != 1 {
		if attempts+1 >= CodeAttempts {
			if err := s.DropEmail(ctx, userID); err != nil {
				return User{}, err
			}
			return User{}, Invalid("That code is wrong, and there have been too many tries. Ask for another.")
		}
		if _, err := s.writer.ExecContext(ctx,
			`UPDATE email_pending SET attempts = attempts + 1 WHERE user_id = ?`, userID); err != nil {
			return User{}, err
		}
		return User{}, Invalid("That code is wrong.")
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET email = NULL WHERE email = ? AND id <> ?`, email, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET email = ? WHERE id = ?`, email, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM email_pending WHERE user_id = ?`, userID)
		return err
	})
	if err != nil {
		return User{}, fmt.Errorf("prove an address: %w", err)
	}
	return s.User(ctx, userID)
}

// ForgetEmail takes a user's address away: nothing is mailed to them from then on.
func (s *Store) ForgetEmail(ctx context.Context, userID int64) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE users SET email = NULL WHERE id = ?`, userID)
	return err
}

// NormalizeCode is forgiving about case, spaces, and the letters the alphabet leaves out.
func NormalizeCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(code) {
		switch r {
		case ' ', '-', '\t':
		case 'i', 'l':
			b.WriteByte('1')
		case 'o':
			b.WriteByte('0')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func newCode() string {
	const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
	b := make([]byte, CodeLen)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}
