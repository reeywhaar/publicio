package publish

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"time"

	"publicio/internal/instagram"
	"publicio/internal/store"
)

// checkFor bounds how long a check waits on Instagram to make the test picture's post: somebody
// is looking at the dialog that asked.
const checkFor = 30 * time.Second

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
		step("Token", fmt.Errorf("the account is disconnected: connect it again"), "")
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
	}
	if !step("Token", err, "Reaches @"+me.Username+".") {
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
	if !step("Picture", err, "Instagram fetched a test picture from here and made a post of it. "+
		"It was not published, and Instagram forgets it in a day.") {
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
	container, err := p.ig.CreateImage(ctx, token, user, instagram.Image{URL: MediaURL(p.base, m.ID)}, "", false)
	if err != nil {
		return err
	}
	return p.readyWithin(ctx, token, container, checkFor)
}
