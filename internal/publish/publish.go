// Package publish is the queue: every post that is due goes out, one at a time, and every
// account's token is tried now and then, to find one that stopped working before a post does.
//
// What a platform takes is its own package's to say; this decides when, and what happens after.
// See docs/publishing.md.
package publish

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"publicio/internal/instagram"
	"publicio/internal/media"
	"publicio/internal/notify"
	"publicio/internal/store"
)

// Attempts is how many times a post is tried when what went wrong may come right by itself:
// Instagram busy, or not answering. Anything else fails it at once.
const Attempts = 3

// backoff is how long a post waits after each attempt that may come right, before the next.
var backoff = []time.Duration{time.Minute, 5 * time.Minute}

// poll is how often the queue is looked at without being woken: the most a post goes out late.
const poll = 15 * time.Second

// readyFor is how long a container is waited on to be ready: Instagram makes a picture's in a
// moment, and says to give up after five minutes.
const readyFor = 5 * time.Minute

// Publisher publishes what is due.
type Publisher struct {
	store *store.Store
	ig    *instagram.Client
	lib   *media.Library
	mail  *notify.Mailer
	log   *slog.Logger
	// base is the address pictures are fetched from, the public one.
	base string
	wake chan struct{}
	// every is how often a container that is not ready is asked again; a field for tests.
	every time.Duration
}

func New(st *store.Store, ig *instagram.Client, lib *media.Library, mail *notify.Mailer, base string, log *slog.Logger) *Publisher {
	return &Publisher{
		store: st, ig: ig, lib: lib, mail: mail, base: base, log: log,
		wake: make(chan struct{}, 1), every: 3 * time.Second,
	}
}

// SetReadyEvery is for tests, which do not wait seconds for a stand-in.
func (p *Publisher) SetReadyEvery(d time.Duration) { p.every = d }

// Wake looks at the queue now: a post queued to go at once goes at once.
func (p *Publisher) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Run publishes what is due until ctx ends, and keeps an eye on tokens. Posts a stopped process
// left halfway are taken up again first.
func (p *Publisher) Run(ctx context.Context) {
	if n, err := p.store.Recover(ctx); err != nil {
		p.log.Error("posts left publishing could not be queued again", "error", err.Error())
	} else if n > 0 {
		p.log.Info("posts left publishing are queued again", "count", n)
	}
	tick := time.NewTicker(poll)
	defer tick.Stop()
	tokens := time.NewTicker(time.Hour)
	defer tokens.Stop()
	p.KeepTokens(ctx)
	for {
		p.Drain(ctx)
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		case <-tick.C:
		case <-tokens.C:
			p.KeepTokens(ctx)
		}
	}
}

// Drain publishes every post that is due, one at a time.
func (p *Publisher) Drain(ctx context.Context) {
	for ctx.Err() == nil {
		post, err := p.store.ClaimDue(ctx)
		if err != nil {
			if ctx.Err() == nil {
				p.log.Error("the queue could not be read", "error", err.Error())
			}
			return
		}
		if post == nil {
			return
		}
		p.publish(ctx, *post)
	}
}

// publish sends one post, and says how it went: published, back in the queue for later, or
// failed, and its author mailed either way it ends.
func (p *Publisher) publish(ctx context.Context, post store.Post) {
	log := p.log.With("post", post.ID, "attempt", post.Attempts)
	a, err := p.store.Account(ctx, post.AccountID)
	if err != nil {
		p.fail(ctx, log, post, store.Account{}, err)
		return
	}
	log = log.With("account", a.ID)

	var id, link string
	switch {
	case a.State(p.store.Now()) != store.AccountConnected:
		err = fmt.Errorf("@%s is %s: connect it again under Accounts, then try the post again", a.Username, stateWords(a, p.store.Now()))
	case a.Platform != store.PlatformInstagram:
		err = fmt.Errorf("publicio does not publish to %s", a.Platform)
	default:
		if problems := instagram.Check(post.Kind, pictures(post), extras(post)); len(problems) > 0 {
			err = errors.New(strings.Join(problems, " "))
			break
		}
		id, link, err = p.toInstagram(ctx, log, a, post)
	}

	switch {
	case ctx.Err() != nil:
		// Stopping: the post is queued again on the next start, its container kept.
		return
	case err == nil:
		if err := p.store.MarkPublished(ctx, post.ID, id, link); err != nil {
			log.Error("a published post could not be marked so", "error", err.Error())
			return
		}
		log.Info("published", "media", id)
		post.Permalink = link
		if author, ok := p.author(ctx, post); ok {
			p.mail.Published(author, a, post)
		}
	case instagram.TokenDead(err):
		p.broken(ctx, a, err.Error())
		p.fail(ctx, log, post, a, err)
	case instagram.Retryable(err) && post.Attempts < Attempts:
		at := p.store.Now().Add(backoff[min(post.Attempts, len(backoff))-1])
		log.Warn("not published, and tried again later", "at", at, "error", err.Error())
		if err := p.store.Retry(ctx, post.ID, at, err.Error()); err != nil {
			log.Error("a post could not be queued again", "error", err.Error())
		}
	default:
		p.fail(ctx, log, post, a, err)
	}
}

func (p *Publisher) fail(ctx context.Context, log *slog.Logger, post store.Post, a store.Account, why error) {
	log.Warn("not published", "error", why.Error())
	post.Error = sentence(why)
	if err := p.store.MarkFailed(ctx, post.ID, post.Error); err != nil {
		log.Error("a failed post could not be marked so", "error", err.Error())
		return
	}
	if author, ok := p.author(ctx, post); ok {
		p.mail.Failed(author, a, post)
	}
}

func (p *Publisher) author(ctx context.Context, post store.Post) (store.User, bool) {
	if post.AuthorID == 0 {
		return store.User{}, false
	}
	u, err := p.store.User(ctx, post.AuthorID)
	return u, err == nil
}

// toInstagram publishes a post to Instagram, from its container if an earlier attempt made one,
// and says the post's id and address.
//
// The container is kept before it is published, so an attempt cut short after Instagram took
// it is found published by the next rather than published twice.
func (p *Publisher) toInstagram(ctx context.Context, log *slog.Logger, a store.Account, post store.Post) (string, string, error) {
	token, user := a.AccessToken, a.ExternalID
	container := post.ContainerID
	if container != "" {
		status, _, err := p.ig.ContainerStatus(ctx, token, container)
		switch {
		case err != nil && (instagram.TokenDead(err) || instagram.Retryable(err)):
			return "", "", err
		case err != nil:
			container = ""
		case status == instagram.ContainerPublished:
			log.Info("found published by an earlier attempt", "container", container)
			id, link, err := p.ig.Latest(ctx, token, user)
			if err != nil {
				log.Warn("the published post could not be found", "error", err.Error())
			}
			return id, link, nil
		case status != instagram.ContainerFinished && status != instagram.ContainerInProgress:
			container = ""
		}
	}
	if container == "" {
		var err error
		if container, err = p.container(ctx, token, user, post); err != nil {
			return "", "", err
		}
		if err := p.store.SetContainer(ctx, post.ID, container); err != nil {
			return "", "", fmt.Errorf("keep the container: %w", err)
		}
	}
	if err := p.ready(ctx, token, container); err != nil {
		return "", "", err
	}
	id, err := p.ig.Publish(ctx, token, user, container)
	if err != nil {
		return "", "", err
	}
	link, err := p.ig.Permalink(ctx, token, id)
	if err != nil {
		log.Warn("published, and its address could not be read", "error", err.Error())
	}
	return id, link, nil
}

// container makes what Instagram publishes: a story's picture or video, a reel's video, or a
// post's picture, or a carousel of each picture's.
func (p *Publisher) container(ctx context.Context, token, user string, post store.Post) (string, error) {
	switch post.Kind {
	case instagram.KindStory:
		// Taken in any shape, and not cut: Instagram shows a story's picture on a background.
		m := post.Media[0]
		media := instagram.Image{URL: MediaURL(p.base, m.File()), Video: m.IsVideo()}
		for _, t := range m.People {
			media.People = append(media.People, instagram.UserTag{Username: t.Username, X: t.X, Y: t.Y})
		}
		return p.ig.CreateStory(ctx, token, user, media)
	case instagram.KindReel:
		return p.ig.CreateReel(ctx, token, user, MediaURL(p.base, post.Media[0].File()), extras(post))
	}
	shape := instagram.Shape(post.Media[0].Width, post.Media[0].Height)
	if len(post.Media) == 1 {
		img, err := p.image(post.Media[0], shape)
		if err != nil {
			return "", err
		}
		post := extras(post)
		return p.ig.CreateImage(ctx, token, user, img, &post)
	}
	children := make([]string, 0, len(post.Media))
	for _, m := range post.Media {
		img, err := p.image(m, shape)
		if err != nil {
			return "", err
		}
		child, err := p.ig.CreateImage(ctx, token, user, img, nil)
		if err != nil {
			return "", err
		}
		if err := p.ready(ctx, token, child); err != nil {
			return "", err
		}
		children = append(children, child)
	}
	return p.ig.CreateCarousel(ctx, token, user, children, extras(post))
}

// extras are what a post carries beside its pictures, as Instagram is given them.
func extras(post store.Post) instagram.Extras {
	return instagram.Extras{
		Caption: post.Caption, Location: post.Location, Collaborators: post.Collaborators, AIGenerated: post.AIGenerated,
	}
}

// image is a picture as Instagram is given it: cut to the post's shape about its middle, when it
// is not in it already, with the people tagged on it where they are in what is left.
func (p *Publisher) image(m store.PostMedia, shape float64) (instagram.Image, error) {
	name := m.ID
	if w, h := instagram.CropTo(m.Width, m.Height, shape); w != m.Width || h != m.Height {
		var err error
		if name, err = p.lib.Crop(m.ID, w, h); err != nil {
			return instagram.Image{}, err
		}
	}
	img := instagram.Image{URL: MediaURL(p.base, name+".jpg"), AltText: m.AltText}
	for _, t := range m.People {
		x, y := instagram.TagAt(t.X, t.Y, m.Width, m.Height, shape)
		img.People = append(img.People, instagram.UserTag{Username: t.Username, X: x, Y: y})
	}
	return img, nil
}

// MediaURL is where a picture, a crop of one or a video is fetched from, by a platform and the
// interface alike, by its file's name.
func MediaURL(base, file string) string { return base + "/media/" + file }

// ready waits for a container to be ready to publish.
func (p *Publisher) ready(ctx context.Context, token, container string) error {
	return p.readyWithin(ctx, token, container, readyFor)
}

// readyWithin is ready, giving up after a while of its own.
func (p *Publisher) readyWithin(ctx context.Context, token, container string, within time.Duration) error {
	deadline := time.Now().Add(within)
	for {
		status, detail, err := p.ig.ContainerStatus(ctx, token, container)
		if err != nil {
			return err
		}
		switch status {
		case instagram.ContainerFinished:
			return nil
		case instagram.ContainerError, instagram.ContainerExpired:
			if detail == "" {
				detail = status
			}
			return fmt.Errorf("Instagram could not make the post: %s", detail)
		}
		if time.Now().After(deadline) {
			// Transient: a container not ready yet may be by the next attempt, which takes it up.
			return &instagram.Error{Transient: true, Message: fmt.Sprintf("the post was not ready after %s (%s)", within, status)}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(p.every):
		}
	}
}

func pictures(post store.Post) []instagram.Picture {
	out := make([]instagram.Picture, len(post.Media))
	for i, m := range post.Media {
		out[i] = instagram.Picture{
			Width: m.Width, Height: m.Height, AltText: m.AltText, Video: m.IsVideo(), DurationMs: m.DurationMs, Bytes: m.Bytes,
		}
		for _, t := range m.People {
			out[i].People = append(out[i].People, t.Username)
		}
	}
	return out
}

func stateWords(a store.Account, now time.Time) string {
	switch a.State(now) {
	case store.AccountExpired:
		return "connected with a token that has expired"
	case store.AccountBroken:
		return "connected with a token Instagram no longer takes"
	}
	return "connected"
}

// sentence is an error as a post says why it failed: capitalized, and ended.
func sentence(err error) string {
	s := err.Error()
	if s == "" {
		return s
	}
	if r := []rune(s); r[0] >= 'a' && r[0] <= 'z' {
		s = string(r[0]-'a'+'A') + string(r[1:])
	}
	if last := s[len(s)-1]; last != '.' && last != ')' && last != '!' && last != '?' {
		s += "."
	}
	return s
}
