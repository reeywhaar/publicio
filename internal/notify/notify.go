// Package notify is the mail publicio sends, to an address a user proved they read: a code that
// proves it, a link to get back in, a post published or not, and an account to connect again.
//
// What a letter says is written here; internal/mail hands it to the relay.
package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"publicio/internal/mail"
	"publicio/internal/store"
)

// Mailer writes letters and sends them through the relay set up in Settings.
type Mailer struct {
	store *store.Store
	log   *slog.Logger
	// base is the address a letter links to.
	base string
	// send hands a message to a relay; a field so a test can stand in for one.
	send func(mail.Relay, mail.Message) error
	// sending is the letters on their way, which a stopping process and a test wait for.
	sending sync.WaitGroup
}

func New(st *store.Store, log *slog.Logger, base string) *Mailer {
	return &Mailer{store: st, log: log, base: base, send: mail.Send}
}

// SetSender replaces what hands a message to the relay, for a test.
func (m *Mailer) SetSender(send func(mail.Relay, mail.Message) error) { m.send = send }

// Wait waits for every letter on its way.
func (m *Mailer) Wait() { m.sending.Wait() }

// ErrNoRelay is a letter with nowhere to go.
var ErrNoRelay = store.Invalid("There is no mail relay set up in Settings, so nothing can be mailed.")

// Relay is the relay as the sender takes it, or ErrNoRelay.
func (m *Mailer) Relay(ctx context.Context) (mail.Relay, error) {
	r, err := m.store.Relay(ctx)
	if err != nil {
		return mail.Relay{}, err
	}
	if !r.Configured() {
		return mail.Relay{}, ErrNoRelay
	}
	return mail.Relay{
		Host: r.Host, Port: r.Port, Implicit: r.Security == store.SecurityImplicit,
		Username: r.Username, Password: r.Password, FromAddress: r.FromAddress, FromName: r.FromName,
	}, nil
}

// Send sends one letter now, and says what the relay said when it refused it.
func (m *Mailer) Send(ctx context.Context, msg mail.Message) error {
	relay, err := m.Relay(ctx)
	if err != nil {
		return err
	}
	return m.send(relay, msg)
}

// later sends a letter in the background: what it is about has happened whether or not the
// letter goes, and a relay that is slow should not hold the publisher up.
func (m *Mailer) later(about string, msg mail.Message) {
	m.sending.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), mail.Timeout)
		defer cancel()
		err := m.Send(ctx, msg)
		switch {
		case errors.Is(err, ErrNoRelay):
			m.log.Debug("not mailed: there is no relay", "about", about)
		case err != nil:
			m.log.Warn("a letter could not be sent", "about", about, "error", err.Error())
		default:
			m.log.Info("mailed", "about", about)
		}
	})
}

// Reset mails a user the link to set a new password from, to the address they proved. Now, so a
// link that could not be sent is thrown away rather than left waiting.
func (m *Mailer) Reset(ctx context.Context, u store.User, link string, expires time.Time) error {
	body := fmt.Sprintf("Somebody asked for a way back into the publicio account %s at %s.\n\n%s\n\n"+
		"Open it to set a new password. It works once, until %s. Until it is used nothing has changed: "+
		"your password still works, and you are still signed in wherever you were. If you did not ask "+
		"for this, do nothing.\n", u.Username, m.base, link, stamp(expires))
	return m.Send(ctx, mail.Message{To: u.Email, Subject: "Getting back into publicio", Body: body})
}

// Code mails the code that proves somebody reads an address.
func (m *Mailer) Code(ctx context.Context, u store.User, email, code string) error {
	body := fmt.Sprintf("Your code is %s\n\nType it into publicio at %s to make %s the address of the "+
		"account %s. It works for fifteen minutes. If you did not ask for it, do nothing.\n",
		code, m.base, email, u.Username)
	return m.Send(ctx, mail.Message{To: email, Subject: "Your publicio code", Body: body})
}

// Published tells a post's author it went out, when they want to know and have an address.
func (m *Mailer) Published(author store.User, a store.Account, p store.Post) {
	if !author.Notify.Published || author.Email == "" {
		return
	}
	body := fmt.Sprintf("Your post to @%s is published.\n\n%s\n\n%s\n", a.Username, excerpt(p.Caption), p.Permalink)
	m.later("published", mail.Message{To: author.Email, Subject: "Published to @" + a.Username, Body: body})
}

// Failed tells a post's author it did not go out, and why, when they want to know and have an
// address.
func (m *Mailer) Failed(author store.User, a store.Account, p store.Post) {
	if !author.Notify.Failed || author.Email == "" {
		return
	}
	body := fmt.Sprintf("Your post to @%s, due %s, was not published:\n\n%s\n\n%s\n\nOpen it to change it or try "+
		"again: %s\n", a.Username, stamp(p.PublishAt), p.Error, excerpt(p.Caption), m.base+"/posts/"+fmt.Sprint(p.ID))
	m.later("failed", mail.Message{To: author.Email, Subject: "Not published to @" + a.Username, Body: body})
}

// Reconnect tells whoever connected an account to connect it again: its token is running out,
// or Meta has stopped taking it.
func (m *Mailer) Reconnect(u store.User, a store.Account, why string) {
	if !u.Notify.Tokens || u.Email == "" {
		return
	}
	body := fmt.Sprintf("@%s needs connecting to publicio again, or nothing more is published to it.\n\n%s\n\n"+
		"Connect it under Accounts: %s/accounts\n", a.Username, why, m.base)
	m.later("reconnect", mail.Message{To: u.Email, Subject: "Connect @" + a.Username + " again", Body: body})
}

// stamp is a moment in a letter, in UTC, which is all a server knows of where its reader is.
func stamp(t time.Time) string { return t.UTC().Format("2 January 2006, 15:04 UTC") }

// excerpt is the start of a caption, to say which post a letter is about.
func excerpt(caption string) string {
	caption = strings.TrimSpace(caption)
	if caption == "" {
		return "(no caption)"
	}
	if r := []rune(caption); len(r) > 280 {
		caption = string(r[:280]) + "…"
	}
	return caption
}
