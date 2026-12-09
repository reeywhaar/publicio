package publish

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"publicio/internal/instagram"
	"publicio/internal/instagram/standin"
	"publicio/internal/mail"
	"publicio/internal/media"
	"publicio/internal/media/mediatest"
	"publicio/internal/notify"
	"publicio/internal/store"
)

func init() { store.SetBcryptCost(4) }

// world is a publisher with everything it speaks to: a store, pictures served at a public
// address, Instagram's stand-in, and a relay that keeps what it is handed.
type world struct {
	t      *testing.T
	st     *store.Store
	lib    *media.Library
	ig     *standin.Server
	p      *Publisher
	mailer *notify.Mailer
	now    time.Time
	user   store.User

	mu      sync.Mutex
	letters []mail.Message
}

func newWorld(t *testing.T) *world {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	w := &world{t: t, st: st, now: time.Now().UTC().Truncate(time.Second)}
	st.SetClock(func() time.Time { return w.now })
	if w.lib, err = media.Open(dir, st); err != nil {
		t.Fatal(err)
	}
	pictures := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.lib.ServeFile(rw, r, strings.TrimPrefix(r.URL.Path, "/media/"))
	}))
	t.Cleanup(pictures.Close)
	w.ig = standin.New()
	t.Cleanup(w.ig.Close)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	w.mailer = notify.New(st, log, "https://publicio.example.com")
	w.mailer.SetSender(func(_ mail.Relay, m mail.Message) error {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.letters = append(w.letters, m)
		return nil
	})
	ctx := context.Background()
	if err := st.SetRelay(ctx, store.Relay{Host: "relay", Port: 587, Security: store.SecurityStartTLS, FromAddress: "publicio@example.com"}); err != nil {
		t.Fatal(err)
	}
	if w.user, err = st.MakeUser(ctx, "ada", "a password"); err != nil {
		t.Fatal(err)
	}
	// Letters go to an address proved, and only to one.
	code, err := st.StartEmail(ctx, w.user.ID, "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if w.user, err = st.ConfirmEmail(ctx, w.user.ID, code); err != nil {
		t.Fatal(err)
	}
	w.p = New(st, instagram.New(w.ig.Config(), ""), w.lib, w.mailer, pictures.URL, log)
	w.p.SetReadyEvery(time.Millisecond)
	return w
}

// account connects the stand-in's account, with a token it takes.
func (w *world) account() store.Account {
	tok, err := instagram.New(w.ig.Config(), "https://publicio.example.com/oauth/instagram/callback").
		Exchange(context.Background(), standin.Username)
	if err != nil {
		w.t.Fatal(err)
	}
	a, err := w.st.Connect(context.Background(), store.Account{
		Platform: store.PlatformInstagram, ExternalID: standin.UserID, Username: standin.Username,
		AccessToken: tok.AccessToken, TokenExpiresAt: tok.ExpiresAt, UserID: w.user.ID,
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func (w *world) picture(width, height int) store.MediaRef {
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height)), nil)
	m, err := w.lib.Add(context.Background(), w.user.ID, &buf)
	if err != nil {
		w.t.Fatal(err)
	}
	return store.MediaRef{ID: m.ID, AltText: "a picture"}
}

// video is a video of width by height and seconds long, uploaded.
func (w *world) video(width, height int, seconds uint32) store.MediaRef {
	m, err := w.lib.AddVideo(context.Background(), w.user.ID, bytes.NewReader(mediatest.Movie("isom", width, height, false, 1000, seconds*1000)))
	if err != nil {
		w.t.Fatal(err)
	}
	return store.MediaRef{ID: m.ID}
}

// queueKind is queue, of a kind.
func (w *world) queueKind(a store.Account, kind, caption string, pics ...store.MediaRef) store.Post {
	p, err := w.st.CreatePost(context.Background(), w.user.ID, store.PostInput{
		AccountID: a.ID, Kind: kind, Caption: caption, Status: store.StatusQueued, Media: pics,
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) queue(a store.Account, caption string, pics ...store.MediaRef) store.Post {
	p, err := w.st.CreatePost(context.Background(), w.user.ID, store.PostInput{
		AccountID: a.ID, Kind: instagram.KindPost, Caption: caption, Status: store.StatusQueued, Media: pics,
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) post(id string) store.Post {
	p, err := w.st.Post(context.Background(), id)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) subjects() []string {
	w.mailer.Wait()
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for _, l := range w.letters {
		out = append(out, l.Subject)
	}
	return out
}

func TestAPostOfOnePictureIsPublishedFromItsPublicAddressAndItsAuthorTold(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	p := w.queue(a, "Morning light", w.picture(1080, 1350))
	w.p.Drain(context.Background())

	got := w.post(p.ID)
	if got.Status != store.StatusPublished || got.Permalink == "" || got.ExternalID == "" {
		t.Fatalf("post: %+v", got)
	}
	c := w.ig.Container(got.ContainerID)
	if c.Caption != "Morning light" || c.AltText != "a picture" || c.Item {
		t.Fatalf("container: %+v", c)
	}
	if len(w.ig.FetchErrors) > 0 {
		t.Fatalf("Instagram could not fetch %v", w.ig.FetchErrors)
	}
	if s := w.subjects(); len(s) != 1 || s[0] != "Post published on @"+standin.Username {
		t.Fatalf("letters: %v", s)
	}
}

func TestAPostOfSeveralPicturesIsACarouselWithTheCaptionOnTheWhole(t *testing.T) {
	w := newWorld(t)
	w.ig.Pending = 2
	a := w.account()
	p := w.queue(a, "Three of them", w.picture(1080, 1080), w.picture(1080, 1080), w.picture(1080, 1080))
	w.p.Drain(context.Background())

	got := w.post(p.ID)
	if got.Status != store.StatusPublished {
		t.Fatalf("post: %+v", got)
	}
	c := w.ig.Container(got.ContainerID)
	if len(c.Children) != 3 || c.Caption != "Three of them" {
		t.Fatalf("carousel: %+v", c)
	}
	for _, id := range c.Children {
		if child := w.ig.Container(id); !child.Item || child.Caption != "" {
			t.Fatalf("item: %+v", child)
		}
	}
}

func TestAPictureInstagramWouldRefuseTheShapeOfIsPublishedCutToOneItTakes(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	p := w.queue(a, "Tall", w.picture(1000, 2000), w.picture(1080, 1080))
	w.p.Drain(context.Background())

	got := w.post(p.ID)
	if got.Status != store.StatusPublished {
		t.Fatalf("post: %+v", got)
	}
	for _, id := range w.ig.Container(got.ContainerID).Children {
		if c := w.ig.Container(id); c.Width*5 != c.Height*4 {
			t.Fatalf("an item reached Instagram %d by %d, not 4:5", c.Width, c.Height)
		}
	}
	if stored := w.post(p.ID).Media[0]; stored.Width != 1000 || stored.Height != 2000 {
		t.Fatalf("the picture itself was changed: %+v", stored)
	}
}

func TestInstagramBusyQueuesThePostAgainAndThenGivesUp(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	p := w.queue(a, "", w.picture(1080, 1080))
	for range Attempts {
		w.ig.Fail("media", 2)
	}

	w.p.Drain(context.Background())
	got := w.post(p.ID)
	if got.Status != store.StatusQueued || !got.RetryAt.Equal(w.now.Add(time.Minute)) || got.Error == "" {
		t.Fatalf("after the first attempt: %+v", got)
	}
	w.now = w.now.Add(time.Minute)
	w.p.Drain(context.Background())
	if got := w.post(p.ID); got.Status != store.StatusQueued || !got.RetryAt.Equal(w.now.Add(5*time.Minute)) {
		t.Fatalf("after the second attempt: %+v", got)
	}
	w.now = w.now.Add(5 * time.Minute)
	w.p.Drain(context.Background())
	if got := w.post(p.ID); got.Status != store.StatusFailed || got.Attempts != Attempts {
		t.Fatalf("after the last attempt: %+v", got)
	}
	if s := w.subjects(); len(s) != 1 || !strings.HasPrefix(s[0], "Post failed to publish") {
		t.Fatalf("letters: %v", s)
	}
}

func TestARevokedTokenFailsThePostAndAsksForTheAccountToBeConnectedAgain(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	w.ig.Kill(a.AccessToken)
	p := w.queue(a, "", w.picture(1080, 1080))
	second := w.queue(a, "", w.picture(1080, 1080))
	w.p.Drain(context.Background())

	if got := w.post(p.ID); got.Status != store.StatusFailed {
		t.Fatalf("post: %+v", got)
	}
	acc, _ := w.st.Account(context.Background(), a.ID)
	if acc.State(w.now) != store.AccountBroken {
		t.Fatalf("the account is %s", acc.State(w.now))
	}
	if got := w.post(second.ID); got.Status != store.StatusFailed || !strings.Contains(got.Error, "connect it again") {
		t.Fatalf("the next post: %+v", got)
	}
	subjects := w.subjects()
	reconnect := 0
	for _, s := range subjects {
		if strings.HasPrefix(s, "Reconnect @") {
			reconnect++
		}
	}
	if reconnect != 1 {
		t.Fatalf("letters: %v", subjects)
	}
}

func TestAnAttemptCutShortAfterInstagramPublishedIsNotPublishedTwice(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	p := w.queue(a, "Once", w.picture(1080, 1080))
	w.p.Drain(context.Background())
	first := w.post(p.ID)

	// As if the process had stopped after media_publish and before it said so.
	ctx := context.Background()
	if _, err := w.st.UpdatePost(ctx, w.user.ID, p.ID, store.PostInput{}); err == nil {
		t.Fatal("a published post was rewritten")
	}
	again := w.queue(a, "Once", w.picture(1080, 1080))
	w.st.SetContainer(ctx, again.ID, first.ContainerID)
	w.p.Drain(ctx)

	if n := w.ig.PublishedCount(); n != 1 {
		t.Fatalf("published %d times", n)
	}
	if got := w.post(again.ID); got.Status != store.StatusPublished || got.Permalink == "" {
		t.Fatalf("post: %+v", got)
	}
}

func TestAPictureInstagramCannotFetchFailsThePostWithItsWords(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	p := w.queue(a, "", w.picture(1080, 1080))
	w.p.base = "http://127.0.0.1:1"
	w.p.Drain(context.Background())
	got := w.post(p.ID)
	if got.Status != store.StatusFailed || !strings.Contains(got.Error, "Media download has failed") {
		t.Fatalf("post: %+v", got)
	}
}

func TestATokenAWeekOldIsTriedAndItsAccountKeptAsItIsNow(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	ctx := context.Background()
	// Renamed on Instagram since: the stand-in says the name it has now.
	if _, err := w.st.Connect(ctx, store.Account{
		Platform: a.Platform, ExternalID: a.ExternalID, Username: "old.name", AccessToken: a.AccessToken, UserID: w.user.ID,
	}); err != nil {
		t.Fatal(err)
	}
	w.now = w.now.Add(checkEvery - time.Minute)
	w.p.KeepTokens(ctx)
	if got, _ := w.st.Account(ctx, a.ID); got.Username != "old.name" {
		t.Fatalf("tried before a week was out: %+v", got)
	}
	w.now = w.now.Add(time.Minute)
	w.p.KeepTokens(ctx)
	got, _ := w.st.Account(ctx, a.ID)
	if got.AccessToken != a.AccessToken || !got.TokenCheckedAt.Equal(w.now) || got.Username != standin.Username ||
		got.State(w.now) != store.AccountConnected {
		t.Fatalf("not tried: %+v", got)
	}
	if s := w.subjects(); len(s) != 0 {
		t.Fatalf("letters for a token that works: %v", s)
	}
}

func TestAnAccountsPictureIsKeptHereAndFetchedAgainWhenItIsNot(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	ctx := context.Background()
	// Connected before pictures were kept: an address Instagram has stopped taking, and no picture.
	if _, err := w.st.Connect(ctx, store.Account{
		Platform: a.Platform, ExternalID: a.ExternalID, Username: a.Username, AccessToken: a.AccessToken,
		PictureURL: "https://scontent.example/expired.jpg", UserID: w.user.ID,
	}); err != nil {
		t.Fatal(err)
	}
	// Checked a moment ago, and checked again all the same, for a fresh address to fetch it from.
	w.p.KeepTokens(ctx)
	got, _ := w.st.Account(ctx, a.ID)
	if got.PictureKey == "" {
		t.Fatalf("no picture kept: %+v", got)
	}
	pic, err := w.st.PictureByKey(ctx, got.PictureKey)
	if err != nil || pic.Type != "image/jpeg" || len(pic.Data) == 0 {
		t.Fatalf("the picture: %q, %d bytes, %v", pic.Type, len(pic.Data), err)
	}

	// The same picture a week on keeps its key, so a browser's copy stays good.
	w.now = w.now.Add(checkEvery)
	w.p.KeepTokens(ctx)
	if again, _ := w.st.Account(ctx, a.ID); again.PictureKey != got.PictureKey {
		t.Fatalf("the same picture under a new key: %s, was %s", again.PictureKey, got.PictureKey)
	}
	// One that cannot be fetched leaves the one kept.
	w.ig.Fail("picture", 403)
	w.now = w.now.Add(checkEvery)
	w.p.KeepTokens(ctx)
	if again, _ := w.st.Account(ctx, a.ID); again.PictureKey != got.PictureKey {
		t.Fatalf("a failed fetch lost the picture: %+v", again)
	}

	// Gone with its account.
	if _, err := w.st.RemoveAccount(ctx, w.user.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.PictureByKey(ctx, got.PictureKey); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the picture outlived its account: %v", err)
	}
}

func TestATokenThatRunsOutIsMailedAboutAWeekAhead(t *testing.T) {
	w := newWorld(t)
	w.ig.ExpiresIn = int64((10 * 24 * time.Hour).Seconds())
	a := w.account()
	if a.TokenExpiresAt.IsZero() {
		t.Fatal("a token given for ten days runs out never")
	}
	w.p.KeepTokens(context.Background())
	if s := w.subjects(); len(s) != 0 {
		t.Fatalf("letters ten days ahead: %v", s)
	}
	w.now = a.TokenExpiresAt.Add(-warnWithin + time.Hour)
	w.p.KeepTokens(context.Background())
	if s := w.subjects(); len(s) != 1 || s[0] != "Reconnect @"+standin.Username {
		t.Fatalf("letters: %v", s)
	}
}

func TestATokenInstagramStoppedTakingIsMailedAboutOnceInAWhile(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	w.ig.Kill(a.AccessToken)
	w.now = w.now.Add(checkEvery)
	w.p.KeepTokens(context.Background())
	w.p.KeepTokens(context.Background())
	if s := w.subjects(); len(s) != 1 || s[0] != "Reconnect @"+standin.Username {
		t.Fatalf("letters: %v", s)
	}
	w.now = w.now.Add(warnEvery)
	w.p.KeepTokens(context.Background())
	if s := w.subjects(); len(s) != 2 {
		t.Fatalf("letters: %v", s)
	}
}

func TestACheckMakesAPostOfATestPictureAndPublishesNothing(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	c := w.p.Check(context.Background(), a, w.user.ID)
	if !c.OK || len(c.Steps) != 3 {
		t.Fatalf("check: %+v", c)
	}
	if w.ig.PublishedCount() != 0 || len(w.ig.Containers) != 1 || len(w.ig.FetchErrors) != 0 {
		t.Fatalf("published %d, containers %d, fetches failed %v", w.ig.PublishedCount(), len(w.ig.Containers), w.ig.FetchErrors)
	}
	for _, ct := range w.ig.Containers {
		if ct.Status != "FINISHED" || ct.Width != 1080 {
			t.Fatalf("container: %+v", ct)
		}
	}
	got, _ := w.st.Account(context.Background(), a.ID)
	if !got.TokenCheckedAt.Equal(w.now) {
		t.Fatalf("the token's check was not kept: %+v", got)
	}
}

func TestACheckStopsAtWhatFailsAndSaysWhy(t *testing.T) {
	cases := map[string]struct {
		set   func(w *world, a store.Account)
		step  string
		says  string
		steps int
	}{
		"a dead token":             {func(w *world, a store.Account) { w.ig.Kill(a.AccessToken) }, "Token", "session has been invalidated", 1},
		"no permission to publish": {func(w *world, _ store.Account) { w.ig.Fail("limit", 10) }, "Publishing", "permission", 2},
		"a picture Instagram cannot fetch": {func(w *world, _ store.Account) { w.p.base = "http://127.0.0.1:1" }, "Picture",
			"Media download has failed", 3},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			a := w.account()
			tc.set(w, a)
			c := w.p.Check(context.Background(), a, w.user.ID)
			last := c.Steps[len(c.Steps)-1]
			if c.OK || len(c.Steps) != tc.steps || last.OK || last.Name != tc.step || !strings.Contains(last.Said, tc.says) {
				t.Fatalf("check: %+v", c)
			}
			if w.ig.PublishedCount() != 0 {
				t.Fatal("a check published")
			}
		})
	}
	w := newWorld(t)
	a := w.account()
	w.ig.Kill(a.AccessToken)
	w.p.Check(context.Background(), a, w.user.ID)
	if got, _ := w.st.Account(context.Background(), a.ID); got.State(w.now) != store.AccountBroken {
		t.Fatalf("a dead token found by a check left the account %s", got.State(w.now))
	}
}

// extraPost is a post with everything beside its pictures and caption: people tagged on its
// pictures, collaborators, a location and the AI label.
func (w *world) extraPost(a store.Account, pics ...store.MediaRef) store.Post {
	p, err := w.st.CreatePost(context.Background(), w.user.ID, store.PostInput{
		AccountID: a.ID, Kind: instagram.KindPost, Caption: "With friends", Status: store.StatusQueued, Media: pics,
		Collaborators: []string{"@Friend.Studio"}, Location: "123456789", AIGenerated: true,
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) published() standin.Container {
	for _, id := range w.ig.Published {
		return w.ig.Container(id)
	}
	w.t.Fatal("nothing published")
	return standin.Container{}
}

func TestAPictureOfItsOwnCarriesEverythingTheTagsWhereTheyAreInItsCut(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	tall := w.picture(1440, 2793)
	// At the middle across, and at the top of what is left once it is cut to 4:5.
	tall.People = []store.UserTag{{Username: "ada", X: 0.5, Y: 0.5}, {Username: "bob", X: 0.5, Y: 496.5 / 2793}}
	p := w.extraPost(a, tall)
	w.p.Drain(context.Background())
	if got := w.post(p.ID); got.Status != store.StatusPublished {
		t.Fatalf("post: %+v", got)
	}
	c := w.published()
	if c.Location != "123456789" || len(c.Collaborators) != 1 || c.Collaborators[0] != "friend.studio" || !c.AIGenerated || c.Caption != "With friends" {
		t.Fatalf("container: %+v", c)
	}
	if len(c.People) != 2 || c.People[0] != (standin.Tag{Username: "ada", X: 0.5, Y: 0.5}) ||
		c.People[1].Username != "bob" || c.People[1].Y > 0.001 {
		t.Fatalf("people: %+v", c.People)
	}
}

func TestACarouselTagsEachItemAndCarriesTheRestItself(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	first, second := w.picture(1080, 1080), w.picture(1080, 1080)
	second.People = []store.UserTag{{Username: "ada", X: 0.2, Y: 0.8}}
	w.extraPost(a, first, second)
	w.p.Drain(context.Background())
	c := w.published()
	if len(c.Children) != 2 || c.Location != "123456789" || !c.AIGenerated || len(c.Collaborators) != 1 || len(c.People) != 0 {
		t.Fatalf("carousel: %+v", c)
	}
	one, two := w.ig.Container(c.Children[0]), w.ig.Container(c.Children[1])
	if len(one.People) != 0 || len(two.People) != 1 || two.People[0].Username != "ada" ||
		two.Location != "" || len(two.Collaborators) != 0 || two.AIGenerated {
		t.Fatalf("items: %+v, %+v", one, two)
	}
}

func TestAPostsCheckMakesItAsPublishingWouldAndPublishesNothing(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	pic := w.picture(1080, 1080)
	pic.People = []store.UserTag{{Username: "ada", X: 0.5, Y: 0.5}}
	p := w.extraPost(a, pic, w.picture(1080, 1080))
	c := w.p.CheckPost(context.Background(), a, p, w.user.ID)
	if !c.OK || len(c.Steps) != 2 || !strings.Contains(c.Steps[1].Said, "2 pictures, 1 person tagged, the caption, the location, 1 collaborator and the AI label") {
		t.Fatalf("check: %+v", c)
	}
	if w.ig.PublishedCount() != 0 || len(w.ig.Containers) != 3 {
		t.Fatalf("published %d, containers %d", w.ig.PublishedCount(), len(w.ig.Containers))
	}
	if got := w.post(p.ID); got.ContainerID != "" || got.Status != store.StatusQueued {
		t.Fatalf("a check changed the post: %+v", got)
	}

	p.Location = "Lisbon"
	if c := w.p.CheckPost(context.Background(), a, p, w.user.ID); c.OK || len(c.Steps) != 1 || !strings.Contains(c.Steps[0].Said, "Facebook Page") {
		t.Fatalf("a location that is no id: %+v", c)
	}
	p.Location = "1"
	w.ig.Fail("media", 100)
	if c := w.p.CheckPost(context.Background(), a, p, w.user.ID); c.OK || len(c.Steps) != 2 || c.Steps[1].OK {
		t.Fatalf("Instagram refusing: %+v", c)
	}
}

func TestAStoryIsAPictureOrAVideoAsItIsAndAReelAVideoWithItsCaption(t *testing.T) {
	w := newWorld(t)
	a := w.account()
	// A picture a story takes in any shape, uncut; a video as it was uploaded.
	tall := w.picture(1080, 2400)
	tall.AltText = ""
	pictureStory := w.queueKind(a, instagram.KindStory, "", tall)
	videoStory := w.queueKind(a, instagram.KindStory, "", w.video(1080, 1920, 10))
	reel := w.queueKind(a, instagram.KindReel, "Spring #sale", w.video(1080, 1920, 30))
	w.p.Drain(context.Background())
	for _, id := range []string{pictureStory.ID, videoStory.ID, reel.ID} {
		if got := w.post(id); got.Status != store.StatusPublished {
			t.Fatalf("%s: %+v", id, got)
		}
	}
	if len(w.ig.FetchErrors) != 0 || w.ig.PublishedCount() != 3 {
		t.Fatalf("fetches failed %v, published %d", w.ig.FetchErrors, w.ig.PublishedCount())
	}
	got := map[string]standin.Container{}
	for _, id := range w.ig.Published {
		c := w.ig.Container(id)
		got[c.MediaType+" "+map[bool]string{true: "video", false: "picture"}[c.VideoURL != ""]] = c
	}
	// Uncut: its own address, not a crop's, which ends in the size it is cut to.
	if c := got["STORIES picture"]; c.Width != 1080 || c.Height != 2400 || !strings.HasSuffix(c.ImageURL, "/"+tall.ID+".jpg") || c.Caption != "" {
		t.Fatalf("a picture story: %+v", c)
	}
	if c := got["STORIES video"]; !strings.HasSuffix(c.VideoURL, ".mp4") {
		t.Fatalf("a video story: %+v", c)
	}
	if c := got["REELS video"]; c.Caption != "Spring #sale" || !c.ShareToFeed || !strings.HasSuffix(c.VideoURL, ".mp4") {
		t.Fatalf("a reel: %+v", c)
	}

	// A reel's check says what it is made of.
	if c := w.p.CheckPost(context.Background(), a, w.post(reel.ID), w.user.ID); !c.OK || !strings.Contains(c.Steps[1].Said, "accepted the post: 1 video and the caption.") {
		t.Fatalf("a reel's check: %+v", c)
	}

	// A reel of a picture is refused before Instagram is asked.
	wrong := w.queueKind(a, instagram.KindReel, "", w.picture(1080, 1080))
	w.p.Drain(context.Background())
	if got := w.post(wrong.ID); got.Status != store.StatusFailed || !strings.Contains(got.Error, "A reel is a video") {
		t.Fatalf("a reel of a picture: %+v", got)
	}
}
