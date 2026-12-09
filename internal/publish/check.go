package publish

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"time"

	"publicio/internal/instagram"
	"publicio/internal/store"
)

// checkFor bounds how long a check waits on Instagram to make the test picture's post, and
// checkPostFor how long a post's check waits on all of its: somebody is looking at the dialog
// that asked.
const (
	checkFor     = 30 * time.Second
	checkPostFor = time.Minute
	// checkVideoFor is a post with a video's: Instagram takes longer to make one.
	checkVideoFor = 3 * time.Minute
)

// Check is how trying an account went: each step taken, in order, up to the first that failed.
type Check struct {
	OK    bool
	Steps []Step
}

// Step is one thing tried, and what came of it.
type Step struct {
	Name string
	OK   bool
	Said string
}

// Check tries everything publishing to an account takes but publishing: that its token reaches
// it, that it may publish, and that Instagram fetches a picture from here and makes a post of it.
// That post is left unpublished, and Instagram forgets it in a day. by is who asked, whose the
// test picture is.
func (p *Publisher) Check(ctx context.Context, a store.Account, by int64) Check {
	var c Check
	step := func(name string, err error, said string) bool {
		if err != nil {
			said = sentence(err)
		}
		c.Steps = append(c.Steps, Step{Name: name, OK: err == nil, Said: said})
		return err == nil
	}
	defer func() {
		failed := ""
		if n := len(c.Steps); n > 0 && !c.Steps[n-1].OK {
			failed = c.Steps[n-1].Name
		}
		p.log.Info("account checked", "account", a.ID, "ok", c.OK, "failed", failed, "user", by)
	}()

	if a.AccessToken == "" {
		step("Token", fmt.Errorf("the account is not connected: connect it again"), "")
		return c
	}
	token, user := a.AccessToken, a.ExternalID
	me, err := p.ig.Profile(ctx, token, user)
	if instagram.TokenDead(err) {
		if err := p.store.SetProblem(ctx, a.ID, err.Error()); err != nil {
			p.log.Error("an account's problem could not be kept", "account", a.ID, "error", err.Error())
		}
	}
	if err == nil {
		if err := p.store.Checked(ctx, a.ID, me.Username, me.Name, me.PictureURL); err != nil {
			p.log.Error("a token's check could not be kept", "account", a.ID, "error", err.Error())
		}
		KeepPicture(ctx, p.ig, p.store, p.log, a.ID, me.PictureURL)
	}
	if !step("Token", err, "Works for @"+me.Username+".") {
		return c
	}

	used, total, err := p.ig.PublishingLimit(ctx, token, user)
	said := "Allowed."
	if total > 0 {
		said = fmt.Sprintf("Allowed: %d of %d posts in the last 24 hours.", used, total)
	}
	if !step("Publishing", err, said) {
		return c
	}

	err = p.tryPicture(ctx, token, user, by)
	if !step("Picture", err, "Instagram downloaded a test picture from publicio and accepted it. Nothing was published.") {
		return c
	}
	c.OK = true
	return c
}

// tryPicture has Instagram fetch a picture made for the purpose and make a post of it, which is
// waited on to be ready and then left. The picture has no post here, and is swept in a day.
func (p *Publisher) tryPicture(ctx context.Context, token, user string, by int64) error {
	img := image.NewRGBA(image.Rect(0, 0, 1080, 1080))
	for y := range 1080 {
		for x := range 1080 {
			img.Set(x, y, color.RGBA{uint8(40 + x*160/1080), uint8(60 + y*120/1080), 200, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return fmt.Errorf("make the test picture: %w", err)
	}
	m, err := p.lib.Add(ctx, by, &buf)
	if err != nil {
		return fmt.Errorf("keep the test picture: %w", err)
	}
	container, err := p.ig.CreateImage(ctx, token, user, instagram.Image{URL: MediaURL(p.base, m.File())}, &instagram.Extras{})
	if err != nil {
		return err
	}
	return p.readyWithin(ctx, token, container, checkFor)
}

// CheckPost makes everything Instagram publishes a post from, as publishing it would: each
// picture, cut to shape, with its description and the people tagged on it, and the post with its
// caption, location, collaborators and label. Instagram says whether it takes them, and they are
// left unpublished, to be forgotten in a day. What the post is, here, is not changed: it may be one
// not saved yet. by is who asked.
func (p *Publisher) CheckPost(ctx context.Context, a store.Account, post store.Post, by int64) Check {
	var c Check
	defer func() {
		failed := ""
		if n := len(c.Steps); n > 0 && !c.Steps[n-1].OK {
			failed = c.Steps[n-1].Name
		}
		p.log.Info("post checked", "post", post.ID, "account", a.ID, "ok", c.OK, "failed", failed, "user", by)
	}()
	step := func(name string, err error, said string) bool {
		if errors.Is(err, context.DeadlineExceeded) {
			err = fmt.Errorf("Instagram didn't finish in time. Publishing waits longer, so it may still work")
		}
		if err != nil {
			said = sentence(err)
		}
		c.Steps = append(c.Steps, Step{Name: name, OK: err == nil, Said: said})
		return err == nil
	}

	var err error
	switch {
	case a.State(p.store.Now()) != store.AccountConnected:
		err = fmt.Errorf("@%s is %s: connect it again under Accounts", a.Username, stateWords(a, p.store.Now()))
	case a.Platform != store.PlatformInstagram:
		err = fmt.Errorf("publicio does not publish to %s", a.Platform)
	default:
		if problems := instagram.Check(post.Kind, pictures(post), extras(post)); len(problems) > 0 {
			err = errors.New(strings.Join(problems, " "))
		}
	}
	if !step("Rules", err, "No problems found.") {
		return c
	}

	within := checkPostFor
	for _, m := range post.Media {
		if m.IsVideo() {
			within = checkVideoFor
		}
	}
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	container, err := p.container(ctx, a.AccessToken, a.ExternalID, post)
	if err == nil {
		err = p.ready(ctx, a.AccessToken, container)
	}
	if !step("Instagram", err, fmt.Sprintf("Instagram accepted the post: %s. Nothing was published.", carries(post))) {
		return c
	}
	c.OK = true
	return c
}

// carries is what a post Instagram took was made of, in words.
func carries(post store.Post) string {
	var parts []string
	people, videos := 0, 0
	for _, m := range post.Media {
		people += len(m.People)
		if m.IsVideo() {
			videos++
		}
	}
	if n := len(post.Media) - videos; n > 0 || videos == 0 {
		parts = append(parts, counted(n, "picture", "pictures"))
	}
	if videos > 0 {
		parts = append(parts, counted(videos, "video", "videos"))
	}
	if people > 0 {
		parts = append(parts, counted(people, "person tagged", "people tagged"))
	}
	if post.Caption != "" {
		parts = append(parts, "the caption")
	}
	if post.Location != "" {
		parts = append(parts, "the location")
	}
	if n := len(post.Collaborators); n > 0 {
		parts = append(parts, counted(n, "collaborator", "collaborators"))
	}
	if post.AIGenerated {
		parts = append(parts, "the AI label")
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
