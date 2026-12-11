package publish

import (
	"context"
	"fmt"
	"time"

	"publicio/internal/instagram"
	"publicio/internal/store"
)

// checkEvery is how often a token is tried, to find one Meta stopped taking before a post does.
// A token from Unified Login is not renewed: it lasts for ever unless its configuration says
// otherwise, and stops when the app is taken out of the account's business portfolio, or the
// account is moved to another.
const checkEvery = 7 * 24 * time.Hour

// warnWithin is how close to running out a token is before whoever connected it is mailed.
const warnWithin = 7 * 24 * time.Hour

// warnEvery is how often the same account is mailed about while nothing changes.
const warnEvery = 3 * 24 * time.Hour

// KeepTokens tries every token due a try, and mails whoever connected an account that needs
// connecting again: one whose token is running out, has run out, or is one Meta has stopped
// taking.
func (p *Publisher) KeepTokens(ctx context.Context) {
	accounts, err := p.store.Accounts(ctx)
	if err != nil {
		p.log.Error("the accounts could not be read to check their tokens", "error", err.Error())
		return
	}
	for _, a := range accounts {
		if ctx.Err() != nil {
			return
		}
		p.keep(ctx, a)
	}
}

func (p *Publisher) keep(ctx context.Context, a store.Account) {
	now := p.store.Now()
	log := p.log.With("account", a.ID)
	// One disconnected when that was still something to do: its user chose it, and is not mailed.
	if a.AccessToken == "" {
		return
	}
	switch a.State(now) {
	case store.AccountBroken:
		p.warn(ctx, a, a.Problem)
		return
	case store.AccountExpired:
		p.warn(ctx, a, fmt.Sprintf("Its token ran out on %s.", a.TokenExpiresAt.Format("2 January 2006")))
		return
	}
	if !a.TokenExpiresAt.IsZero() && a.TokenExpiresAt.Sub(now) < warnWithin {
		p.warn(ctx, a, fmt.Sprintf("Its token runs out on %s.", a.TokenExpiresAt.Format("2 January 2006")))
	}
	if now.Sub(a.TokenCheckedAt) < checkEvery || a.Platform != store.PlatformInstagram {
		return
	}
	me, err := p.ig.Profile(ctx, a.AccessToken, a.ExternalID)
	switch {
	case err == nil:
		if err := p.store.Checked(ctx, a.ID, me.Username, me.Name, me.PictureURL); err != nil {
			log.Error("a token's check could not be kept", "error", err.Error())
			return
		}
		log.Info("token checked")
	case instagram.TokenDead(err):
		log.Warn("Meta no longer takes the token", "error", err.Error())
		p.broken(ctx, a, err.Error())
	default:
		log.Warn("the token could not be checked, and is tried again in an hour", "error", err.Error())
	}
}

// broken says an account's token is dead, and mails whoever connected it.
func (p *Publisher) broken(ctx context.Context, a store.Account, why string) {
	if err := p.store.SetProblem(ctx, a.ID, why); err != nil {
		p.log.Error("an account's problem could not be kept", "account", a.ID, "error", err.Error())
	}
	a.Problem = why
	p.warn(ctx, a, why)
}

// warn mails whoever connected an account to connect it again, at most every warnEvery.
func (p *Publisher) warn(ctx context.Context, a store.Account, why string) {
	if a.UserID == 0 || (!a.WarnedAt.IsZero() && p.store.Now().Sub(a.WarnedAt) < warnEvery) {
		return
	}
	u, err := p.store.User(ctx, a.UserID)
	if err != nil {
		return
	}
	if err := p.store.Warned(ctx, a.ID); err != nil {
		p.log.Error("a warning could not be noted", "account", a.ID, "error", err.Error())
		return
	}
	p.mail.Reconnect(u, a, why)
}
