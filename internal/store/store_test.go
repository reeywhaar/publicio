package store

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"publicio/internal/app"
)

func init() { SetBcryptCost(4) }

// clock is a time a test moves on by hand.
type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock               { return &clock{t: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)} }

// must is a result a test cannot go on without: a failure is a panic, which fails the test.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func openStore(t *testing.T) (*Store, *clock) {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c := newClock()
	st.SetClock(c.now)
	return st, c
}

func TestAnInvitationMakesAUserOnceAndTheServersOwnReplacesItsLast(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	if must(st.CanSignIn(ctx)) {
		t.Fatal("somebody can sign in to a new database")
	}
	first, _, err := st.Invite(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := st.Invite(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.LinkFor(ctx, first); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the server's earlier invitation still works: %v", err)
	}
	if _, err := st.UseLink(ctx, second, "ada", "short"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a short password: %v", err)
	}
	u, err := st.UseLink(ctx, second, "ada", "first password")
	if err != nil {
		t.Fatalf("a typo spent the link: %v", err)
	}
	if u.Username != "ada" || u.Email != "" || !must(st.CanSignIn(ctx)) {
		t.Fatalf("made %+v", u)
	}
	if _, err := st.UseLink(ctx, second, "bob", "a password"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an invitation worked twice: %v", err)
	}
}

func TestAnInvitationForAUsernameTakenIsLeftUnspent(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	ada := must(st.MakeUser(ctx, "ada", "first password"))
	token, _, err := st.Invite(ctx, ada.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UseLink(ctx, token, "ADA", "a password"); !errors.Is(err, ErrConflict) {
		t.Fatalf("a username taken in another case: %v", err)
	}
	if _, err := st.UseLink(ctx, token, "bob", "a password"); err != nil {
		t.Fatalf("the link was spent on the refusal: %v", err)
	}
}

func TestAResetSetsAPasswordOnceAndEndsEverySessionOfItsUser(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	u := must(st.MakeUser(ctx, "ada", "first password"))
	must(st.CreateSession(ctx, u.ID, "cookie", "agent", "10.0.0.1"))
	token, link, err := st.ResetLink(ctx, u.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if link.ExpiresAt != c.t.Add(LinkLifetime) || link.User.ID != u.ID {
		t.Fatalf("the link: %+v", link)
	}
	if _, err := st.UseLink(ctx, token, "", "a new password"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SessionByToken(ctx, "cookie"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the session made with the old password lives on: %v", err)
	}
	if _, err := st.UseLink(ctx, token, "", "yet another one"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a link worked twice: %v", err)
	}
	if _, err := st.Authenticate(ctx, "ADA", "a new password"); err != nil {
		t.Fatalf("the new password does not sign in: %v", err)
	}
}

func TestALinkStopsWorkingAfterADay(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	token, _, err := st.Invite(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	c.add(LinkLifetime)
	if _, err := st.LinkFor(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a day-old link still works: %v", err)
	}
}

func TestAnAddressIsAUsersOnlyOnceItsCodeComesBack(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	ada := must(st.MakeUser(ctx, "ada", "first password"))
	code := must(st.StartEmail(ctx, ada.ID, "ada@example.com"))
	if got := must(st.User(ctx, ada.ID)); got.Email != "" {
		t.Fatalf("an address is the user's before its code came back: %q", got.Email)
	}
	if _, err := st.ConfirmEmail(ctx, ada.ID, "wrong"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a wrong code: %v", err)
	}
	// Read off a mail: spaced, and in capitals.
	got, err := st.ConfirmEmail(ctx, ada.ID, strings.ToUpper(code[:4]+" "+code[4:]))
	if err != nil || got.Email != "ada@example.com" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if u := must(st.UserByEmail(ctx, "ADA@example.com")); u.ID != ada.ID {
		t.Fatalf("found %+v by the address", u)
	}

	// Whoever proves it last holds it.
	bob := must(st.MakeUser(ctx, "bob", "bob's password"))
	code = must(st.StartEmail(ctx, bob.ID, "ada@example.com"))
	must(st.ConfirmEmail(ctx, bob.ID, code))
	if got := must(st.User(ctx, ada.ID)); got.Email != "" {
		t.Fatalf("two users hold one address: %q", got.Email)
	}

	code = must(st.StartEmail(ctx, bob.ID, "bob@example.com"))
	c.add(CodeLifetime)
	if _, err := st.ConfirmEmail(ctx, bob.ID, code); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an expired code: %v", err)
	}
}

func TestACodeGuessedAtFiveTimesIsThrownAway(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	ada := must(st.MakeUser(ctx, "ada", "first password"))
	code := must(st.StartEmail(ctx, ada.ID, "ada@example.com"))
	for range CodeAttempts {
		if _, err := st.ConfirmEmail(ctx, ada.ID, "zzzzzzzz"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("a wrong code: %v", err)
		}
	}
	if _, err := st.ConfirmEmail(ctx, ada.ID, code); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the right code after five wrong ones: %v", err)
	}
}

func TestChangingAPasswordKeepsOnlyTheSessionThatChangedIt(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	u := must(st.MakeUser(ctx, "ada", "first password"))
	must(st.CreateSession(ctx, u.ID, "here", "", ""))
	must(st.CreateSession(ctx, u.ID, "there", "", ""))
	if err := st.SetPassword(ctx, u.ID, "second password", "here"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SessionByToken(ctx, "here"); err != nil {
		t.Fatalf("the session that changed it was signed out: %v", err)
	}
	if _, err := st.SessionByToken(ctx, "there"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another session lives on: %v", err)
	}
}

func TestTheLastUserIsKept(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	ada := must(st.MakeUser(ctx, "ada", "first password"))
	if _, err := st.DeleteUser(ctx, ada.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("the only user was removed: %v", err)
	}
	bob := must(st.MakeUser(ctx, "bob", "bob's password"))
	if _, err := st.DeleteUser(ctx, bob.ID); err != nil {
		t.Fatal(err)
	}
}

func TestATokenWorksUntilItHasGoneUnusedTooLong(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	u := must(st.MakeUser(ctx, "ada", "first password"))
	tok, text, err := st.IssueToken(ctx, u.ID, "laptop", app.ScopeRead, "90d", "1w")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.IssueToken(ctx, u.ID, "LAPTOP", app.ScopeRead, "90d", "1w"); !errors.Is(err, ErrConflict) {
		t.Fatalf("a second token with the same name: %v", err)
	}
	c.add(6 * 24 * time.Hour)
	got, ok, err := st.VerifyToken(ctx, text)
	if err != nil || !ok || got.ID != tok.ID {
		t.Fatalf("a token used within its week is refused: %v %v", ok, err)
	}
	c.add(6 * 24 * time.Hour)
	if _, ok, _ := st.VerifyToken(ctx, text); !ok {
		t.Fatal("a token used six days ago is refused, though its week starts again with each use")
	}
	c.add(7 * 24 * time.Hour)
	if _, ok, _ := st.VerifyToken(ctx, text); ok {
		t.Fatal("a token unused for a week still works")
	}
	if _, ok, _ := st.VerifyToken(ctx, text[:len(text)-1]+"x"); ok {
		t.Fatal("a token with a wrong secret works")
	}
}

func TestAnAgentsTokenIsExtendedFromWhenItWouldStopAndNoFurtherThanADay(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	u := must(st.MakeUser(ctx, "ada", "first password"))
	tok, _, err := st.IssueTemporary(ctx, u.ID, app.ScopeWrite, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	got := must(st.ExtendToken(ctx, u.ID, tok.ID, 30*time.Minute))
	if !got.ExpiresAt.Equal(c.t.Add(time.Hour)) {
		t.Fatalf("extended to %v", got.ExpiresAt)
	}
	for range 60 {
		got = must(st.ExtendToken(ctx, u.ID, tok.ID, 30*time.Minute))
	}
	if !got.ExpiresAt.Equal(c.t.Add(ExtendMax)) {
		t.Fatalf("extended past a day, to %v", got.ExpiresAt)
	}
	kept, _, err := st.IssueToken(ctx, u.ID, "laptop", app.ScopeRead, "30d", "never")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ExtendToken(ctx, u.ID, kept.ID, time.Hour); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a token that is not an agent's was extended: %v", err)
	}
}

func TestAnAgentsTokenIsGoneOnceItHasRunOut(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	u := must(st.MakeUser(ctx, "ada", "first password"))
	tok, _, err := st.IssueTemporary(ctx, u.ID, app.ScopeWrite, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if list := must(st.Tokens(ctx, u.ID)); len(list) != 1 || list[0].Name != tok.Name {
		t.Fatalf("the agent's token is not listed while it works: %+v", list)
	}
	c.add(30 * time.Minute)
	if list := must(st.Tokens(ctx, u.ID)); len(list) != 0 {
		t.Fatalf("a token that ran out is listed: %+v", list)
	}
	if n := must(st.SweepTokens(ctx)); n != 1 {
		t.Fatalf("swept %d", n)
	}
}

// account connects an account and gives it a picture to post.
func account(t *testing.T, st *Store) (User, Account, Media) {
	t.Helper()
	ctx := context.Background()
	u := must(st.MakeUser(ctx, "ada", "first password"))
	a := must(st.Connect(ctx, Account{
		Platform: PlatformInstagram, ExternalID: "1789", Username: "studio", AccessToken: "token",
		TokenExpiresAt: st.Now().Add(60 * 24 * time.Hour), UserID: u.ID,
	}))
	m := must(st.AddMedia(ctx, Media{ID: "picture", UserID: u.ID, Width: 1080, Height: 1080, Bytes: 1000}))
	return u, a, m
}

func TestThePostDueSoonestIsClaimedAndNothingElseTakesIt(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	u, a, m := account(t, st)
	in := func(at time.Duration) PostInput {
		return PostInput{AccountID: a.ID, Kind: "post", Status: StatusQueued, PublishAt: st.Now().Add(at),
			Media: []MediaRef{{ID: m.ID}}}
	}
	later := must(st.CreatePost(ctx, u.ID, in(2*time.Hour)))
	sooner := must(st.CreatePost(ctx, u.ID, in(time.Hour)))
	if p := must(st.ClaimDue(ctx)); p != nil {
		t.Fatalf("a post was claimed before it was due: %s", p.ID)
	}
	c.add(3 * time.Hour)
	p := must(st.ClaimDue(ctx))
	if p == nil || p.ID != sooner.ID || p.Status != StatusPublishing || p.Attempts != 1 {
		t.Fatalf("claimed %+v, want the sooner post, publishing", p)
	}
	if _, err := st.UpdatePost(ctx, u.ID, p.ID, in(0)); !errors.Is(err, ErrConflict) {
		t.Fatalf("a post being published was changed: %v", err)
	}
	if _, err := st.DeletePost(ctx, u.ID, p.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("a post being published was deleted: %v", err)
	}
	if next := must(st.ClaimDue(ctx)); next == nil || next.ID != later.ID {
		t.Fatalf("the next claim is %+v, want the later post", next)
	}
	if n := must(st.Recover(ctx)); n != 2 {
		t.Fatalf("recovered %d", n)
	}
	got := must(st.Post(ctx, sooner.ID))
	if got.Status != StatusQueued {
		t.Fatalf("a post left publishing is %s", got.Status)
	}
}

func TestARetriedPostWaitsForItsTime(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	u, a, m := account(t, st)
	p := must(st.CreatePost(ctx, u.ID, PostInput{AccountID: a.ID, Kind: "post", Status: StatusQueued, Media: []MediaRef{{ID: m.ID}}}))
	must(st.ClaimDue(ctx))
	if err := st.Retry(ctx, p.ID, st.Now().Add(time.Minute), "busy"); err != nil {
		t.Fatal(err)
	}
	if got := must(st.ClaimDue(ctx)); got != nil {
		t.Fatal("a post held back was claimed at once")
	}
	c.add(time.Minute)
	if got := must(st.ClaimDue(ctx)); got == nil || got.Attempts != 2 {
		t.Fatalf("claimed %+v, want the second attempt", got)
	}
}

func TestRewritingAFailedPostForgetsWhatTheLastAttemptLeft(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	u, a, m := account(t, st)
	in := PostInput{AccountID: a.ID, Kind: "post", Caption: "hello", Status: StatusQueued, Media: []MediaRef{{ID: m.ID, AltText: " a cat "}}}
	p := must(st.CreatePost(ctx, u.ID, in))
	must(st.ClaimDue(ctx))
	if err := st.SetContainer(ctx, p.ID, "container"); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkFailed(ctx, p.ID, "Instagram said no."); err != nil {
		t.Fatal(err)
	}
	got := must(st.UpdatePost(ctx, u.ID, p.ID, in))
	if got.Status != StatusQueued || got.Error != "" || got.ContainerID != "" || got.Attempts != 0 {
		t.Fatalf("rewritten: %+v", got)
	}
	if len(got.Media) != 1 || got.Media[0].AltText != "a cat" || got.Media[0].Width != 1080 {
		t.Fatalf("pictures: %+v", got.Media)
	}
}

func TestAPublishedPostIsNotRewritten(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	u, a, m := account(t, st)
	in := PostInput{AccountID: a.ID, Kind: "post", Status: StatusQueued, Media: []MediaRef{{ID: m.ID}}}
	p := must(st.CreatePost(ctx, u.ID, in))
	must(st.ClaimDue(ctx))
	if err := st.MarkPublished(ctx, p.ID, "media", "https://instagram.com/p/x"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdatePost(ctx, u.ID, p.ID, in); !errors.Is(err, ErrConflict) {
		t.Fatalf("a published post was rewritten: %v", err)
	}
}

func TestAPostNamesOnlyPicturesThatWereUploaded(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	u, a, _ := account(t, st)
	_, err := st.CreatePost(ctx, u.ID, PostInput{AccountID: a.ID, Kind: "post", Status: StatusDraft, Media: []MediaRef{{ID: "nope"}}})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v", err)
	}
}

func TestAPictureNoPostHasIsSweptAndOneAPostHasIsKept(t *testing.T) {
	st, c := openStore(t)
	ctx := context.Background()
	u, a, m := account(t, st)
	must(st.AddMedia(ctx, Media{ID: "spare", Width: 1, Height: 1}))
	must(st.CreatePost(ctx, u.ID, PostInput{AccountID: a.ID, Kind: "post", Status: StatusDraft, Media: []MediaRef{{ID: m.ID}}}))
	c.add(time.Hour)
	ids := must(st.UnusedMedia(ctx, st.Now()))
	if len(ids) != 1 || ids[0] != "spare" {
		t.Fatalf("unused: %v", ids)
	}
}

func TestConnectingAnAccountAgainTakesUpWhereItWas(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	u, a, m := account(t, st)
	p := must(st.CreatePost(ctx, u.ID, PostInput{AccountID: a.ID, Kind: "post", Status: StatusDraft, Media: []MediaRef{{ID: m.ID}}}))
	if err := st.SetProblem(ctx, a.ID, "Error validating access token"); err != nil {
		t.Fatal(err)
	}
	if got := must(st.Account(ctx, a.ID)); got.State(st.Now()) != AccountBroken {
		t.Fatalf("an account whose token is dead is %s", got.State(st.Now()))
	}
	again := must(st.Connect(ctx, Account{UserID: u.ID, Platform: PlatformInstagram, ExternalID: "1789", Username: "studio.new", AccessToken: "new"}))
	if again.ID != a.ID || again.Username != "studio.new" || again.State(st.Now()) != AccountConnected {
		t.Fatalf("connected again as %+v", again)
	}
	if got := must(st.Post(ctx, p.ID)); got.AccountID != a.ID {
		t.Fatal("the post lost its account")
	}
}

func TestTagsTiePostsTogetherAndAPublishedPostTakesThem(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	u, a, m := account(t, st)
	in := func(status string, tags ...string) PostInput {
		return PostInput{AccountID: a.ID, Kind: "post", Status: status, Media: []MediaRef{{ID: m.ID}}, Tags: tags}
	}
	ig := must(st.CreatePost(ctx, u.ID, in(StatusQueued, "Spring Sale", " spring   sale ", "", "launch")))
	if !slices.Equal(ig.Tags, []string{"spring sale", "launch"}) {
		t.Fatalf("tags as kept: %q", ig.Tags)
	}
	twin := must(st.CreatePost(ctx, u.ID, in(StatusDraft, "LAUNCH")))
	must(st.CreatePost(ctx, u.ID, in(StatusDraft)))

	tagged := func(tag string) []string {
		list, total := mustList(t, st, PostQuery{Tag: tag, Limit: 50})
		if total != len(list) {
			t.Fatalf("%q: a total of %d for %d", tag, total, len(list))
		}
		out := []string{}
		for _, p := range list {
			out = append(out, p.ID)
		}
		slices.Sort(out)
		return out
	}
	both := []string{ig.ID, twin.ID}
	slices.Sort(both)
	if got := tagged("Launch"); !slices.Equal(got, both) {
		t.Fatalf("tagged launch: %v, want %v", got, both)
	}
	if got := tagged("spring  sale"); !slices.Equal(got, []string{ig.ID}) {
		t.Fatalf("tagged spring sale: %v", got)
	}
	totals := must(st.PostTotals(ctx, PostQuery{Tag: "launch"}))
	if totals[StatusDraft] != 1 || totals[StatusQueued] != 1 {
		t.Fatalf("totals within a tag: %v", totals)
	}

	many := []string{}
	for i := range tagsMax + 1 {
		many = append(many, "t"+strconv.Itoa(i))
	}
	for what, tags := range map[string][]string{
		"a comma":       {"spring, sale"},
		"a long tag":    {strings.Repeat("x", tagMax+1)},
		"too many tags": many,
	} {
		if _, err := st.CreatePost(ctx, u.ID, in(StatusDraft, tags...)); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: %v", what, err)
		}
	}

	must(st.ClaimDue(ctx))
	if err := st.MarkPublished(ctx, ig.ID, "media", "https://instagram.com/p/x"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdatePost(ctx, u.ID, ig.ID, in(StatusQueued, "x")); !errors.Is(err, ErrConflict) {
		t.Fatalf("a published post was rewritten: %v", err)
	}
	out := must(st.SetTags(ctx, u.ID, ig.ID, []string{"launch", "X Twin"}))
	if out.Status != StatusPublished || !slices.Equal(out.Tags, []string{"launch", "x twin"}) {
		t.Fatalf("tagged once out: %s %q", out.Status, out.Tags)
	}
	if _, err := st.SetTags(ctx, u.ID, "zzzzzzzz", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("tags for no post: %v", err)
	}

	must(st.DeletePost(ctx, u.ID, twin.ID))
	var left int
	if err := st.reader.QueryRowContext(ctx, `SELECT count(*) FROM post_tags WHERE post_id = ?`, twin.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("a deleted post's tags stayed: %d %v", left, err)
	}
}

func mustList(t *testing.T, st *Store, q PostQuery) ([]Post, int) {
	t.Helper()
	list, total, err := st.Posts(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return list, total
}

func TestAPostWrittenOverAChangeMadeSinceItWasReadIsRefusedUnlessForced(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	u, a, m := account(t, st)
	in := PostInput{AccountID: a.ID, Kind: "post", Status: StatusDraft, Media: []MediaRef{{ID: m.ID}}, Caption: "First"}
	p := must(st.CreatePost(ctx, u.ID, in))
	if p.Version != 1 {
		t.Fatalf("a new post's version: %d", p.Version)
	}
	// Somebody else changes it: its tags, which count.
	if got := must(st.SetTags(ctx, u.ID, p.ID, []string{"x"})); got.Version != 2 {
		t.Fatalf("version after tags: %d", got.Version)
	}
	in.Caption, in.Version = "Mine, from the first version", p.Version
	if _, err := st.UpdatePost(ctx, u.ID, p.ID, in); !errors.Is(err, ErrChanged) || !errors.Is(err, ErrConflict) {
		t.Fatalf("written over a change: %v", err)
	}
	if got := must(st.Post(ctx, p.ID)); got.Caption != "First" {
		t.Fatalf("the refused write was kept: %q", got.Caption)
	}
	in.Version = 0
	got := must(st.UpdatePost(ctx, u.ID, p.ID, in))
	if got.Caption != "Mine, from the first version" || got.Version != 3 {
		t.Fatalf("forced: %q, version %d", got.Caption, got.Version)
	}
	in.Version = got.Version
	if got := must(st.UpdatePost(ctx, u.ID, p.ID, in)); got.Version != 4 {
		t.Fatalf("written over its own version: %d", got.Version)
	}
}

func TestEachUserHasTheirOwnAccountsAndPostsAndTheSameAccountTwice(t *testing.T) {
	st, _ := openStore(t)
	ctx := context.Background()
	ada, a, m := account(t, st)
	bob := must(st.MakeUser(ctx, "bob", "bob's password"))
	// The same Instagram account, connected by Bob too: a connection of his own.
	b := must(st.Connect(ctx, Account{UserID: bob.ID, Platform: PlatformInstagram, ExternalID: a.ExternalID, Username: "studio", AccessToken: "bob's"}))
	if b.ID == a.ID || b.UserID != bob.ID {
		t.Fatalf("Bob's connection: %+v, Ada's: %+v", b, a)
	}
	if got := must(st.Account(ctx, a.ID)); got.AccessToken != "token" {
		t.Fatalf("Bob connecting changed Ada's: %+v", got)
	}
	if list := must(st.AccountsOf(ctx, bob.ID)); len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("Bob's accounts: %+v", list)
	}
	if _, err := st.AccountOf(ctx, bob.ID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Ada's account, to Bob: %v", err)
	}

	in := PostInput{AccountID: a.ID, Kind: "post", Status: StatusDraft, Media: []MediaRef{{ID: m.ID}}}
	p := must(st.CreatePost(ctx, ada.ID, in))
	if _, err := st.CreatePost(ctx, bob.ID, in); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Bob posting to Ada's account, with her picture: %v", err)
	}
	for what, err := range map[string]error{
		"read":   func() error { _, err := st.PostOf(ctx, bob.ID, p.ID); return err }(),
		"write":  func() error { _, err := st.UpdatePost(ctx, bob.ID, p.ID, in); return err }(),
		"tag":    func() error { _, err := st.SetTags(ctx, bob.ID, p.ID, []string{"x"}); return err }(),
		"delete": func() error { _, err := st.DeletePost(ctx, bob.ID, p.ID); return err }(),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("Bob's %s of Ada's post: %v", what, err)
		}
	}
	if _, total := mustList(t, st, PostQuery{UserID: bob.ID, Limit: 50}); total != 0 {
		t.Fatalf("Bob lists %d posts", total)
	}
	if _, total := mustList(t, st, PostQuery{UserID: ada.ID, Limit: 50}); total != 1 {
		t.Fatalf("Ada lists %d posts", total)
	}

	// Ada goes, and her accounts and posts with her; Bob's connection stays.
	must(st.DeleteUser(ctx, ada.ID))
	if _, err := st.Account(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted user's account: %v", err)
	}
	if _, err := st.Post(ctx, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted user's post: %v", err)
	}
	if _, err := st.Account(ctx, b.ID); err != nil {
		t.Fatalf("Bob's connection: %v", err)
	}
}
