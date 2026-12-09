package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"publicio/internal/config"
	"publicio/internal/instagram"
	"publicio/internal/instagram/standin"
	"publicio/internal/mail"
	"publicio/internal/media"
	"publicio/internal/media/mediatest"
	"publicio/internal/notify"
	"publicio/internal/publish"
	"publicio/internal/store"
)

func init() { store.SetBcryptCost(4) }

const (
	adaUsername = "ada"
	adaPassword = "ada's password"
)

// site is the server as a browser finds it: at an address, with Instagram's stand-in to connect
// through and a relay that keeps what it is handed.
type site struct {
	t      *testing.T
	srv    *httptest.Server
	st     *store.Store
	ig     *standin.Server
	api    *Server
	pub    *publish.Publisher
	mailer *notify.Mailer
	now    time.Time
	woken  int

	mu      sync.Mutex
	letters []mail.Message
}

func (s *site) Wake() { s.woken++ }

func (s *site) Check(ctx context.Context, a store.Account, by int64) publish.Check {
	return s.pub.Check(ctx, a, by)
}

func (s *site) CheckPost(ctx context.Context, a store.Account, post store.Post, by int64) publish.Check {
	return s.pub.CheckPost(ctx, a, post, by)
}

func newSite(t *testing.T) *site {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := &site{t: t, st: st, now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
	st.SetClock(func() time.Time { return s.now })
	if _, err := st.MakeUser(context.Background(), adaUsername, adaPassword); err != nil {
		t.Fatal(err)
	}

	s.srv = httptest.NewUnstartedServer(nil)
	s.srv.Start()
	t.Cleanup(s.srv.Close)
	s.ig = standin.New()
	t.Cleanup(s.ig.Close)
	public, _ := url.Parse(s.srv.URL)
	cfg := &config.Config{PublicURL: public, DataDir: dir, Instagram: s.ig.Config()}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	spa, err := NewSPA(fstest.MapFS{
		"index.html": {Data: []byte(`<div id="root" data-island="app"></div>`)},
		"login.html": {Data: []byte(`<div id="root" data-island="login"></div>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	lib, err := media.Open(dir, st)
	if err != nil {
		t.Fatal(err)
	}
	s.mailer = notify.New(st, log, s.srv.URL)
	s.mailer.SetSender(func(_ mail.Relay, m mail.Message) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.letters = append(s.letters, m)
		return nil
	})
	ig := instagram.New(cfg.Instagram, s.srv.URL+"/oauth/instagram/callback")
	s.pub = publish.New(st, ig, lib, s.mailer, s.srv.URL, log)
	s.pub.SetReadyEvery(time.Millisecond)
	s.api = New(cfg, log, st, spa, lib, s.mailer, ig, s)
	s.srv.Config.Handler = s.api
	return s
}

// mp4 is a video, sent as itself.
type mp4 []byte

// browser is somebody with a cookie jar, who follows no redirect on their own.
type browser struct {
	s      *site
	client *http.Client
	token  string
}

func (s *site) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{s: s, client: &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// signedIn is a browser signed in as Ada.
func (s *site) signedIn() *browser { return s.signedInAs(adaUsername, adaPassword) }

func (s *site) signedInAs(username, password string) *browser {
	b := s.browser()
	if res := b.do("POST", "/api/auth/login", map[string]string{"username": username, "password": password}); res.status != 204 {
		s.t.Fatalf("sign-in: %d %s", res.status, res.body)
	}
	return b
}

type result struct {
	status int
	header http.Header
	body   string
}

func (r result) json(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(r.body), &out); err != nil {
		t.Fatalf("not JSON: %s", r.body)
	}
	return out
}

func (b *browser) do(method, path string, body any) result {
	b.s.t.Helper()
	var rd io.Reader
	ct := ""
	switch v := body.(type) {
	case nil:
	case []byte:
		rd, ct = bytes.NewReader(v), "image/png"
	case mp4:
		rd, ct = bytes.NewReader(v), "video/mp4"
	default:
		raw, _ := json.Marshal(v)
		rd, ct = bytes.NewReader(raw), "application/json"
	}
	target := path
	if !strings.HasPrefix(path, "http") {
		target = b.s.srv.URL + path
	}
	req, err := http.NewRequest(method, target, rd)
	if err != nil {
		b.s.t.Fatal(err)
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if b.token != "" {
		req.Header.Set("Authorization", "Bearer "+b.token)
	}
	res, err := b.client.Do(req)
	if err != nil {
		b.s.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return result{status: res.StatusCode, header: res.Header, body: string(raw)}
}

func TestASignedOutVisitorIsSentToTheSignInAndASignedInOneIsLetIn(t *testing.T) {
	s := newSite(t)
	b := s.browser()
	if res := b.do("GET", "/", nil); res.status != 302 || res.header.Get("Location") != "/login" {
		t.Fatalf("signed out: %d %s", res.status, res.header.Get("Location"))
	}
	if res := b.do("POST", "/api/auth/login", map[string]string{"username": adaUsername, "password": "wrong"}); res.status != 401 {
		t.Fatalf("a wrong password: %d", res.status)
	}
	b = s.signedIn()
	if res := b.do("GET", "/", nil); res.status != 200 || !strings.Contains(res.body, `data-island="app"`) {
		t.Fatalf("signed in: %d %s", res.status, res.body)
	}
	me := b.do("GET", "/api/auth/me", nil).json(t)
	if me["user"].(map[string]any)["username"] != adaUsername || me["instagram"] != true {
		t.Fatalf("me: %v", me)
	}
	if res := b.do("GET", "/password", nil); res.status != 200 || !strings.Contains(res.body, `data-island="login"`) {
		t.Fatalf("the link page: %d", res.status)
	}
}

func TestAWriteFromAnotherSiteOrInAnotherShapeIsRefused(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	req, _ := http.NewRequest("POST", s.srv.URL+"/api/posts", strings.NewReader("account=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, _ := b.client.Do(req)
	if res.StatusCode != 415 {
		t.Fatalf("a form: %d", res.StatusCode)
	}
	req, _ = http.NewRequest("POST", s.srv.URL+"/api/posts", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, _ = b.client.Do(req)
	if res.StatusCode != 403 {
		t.Fatalf("from another site: %d", res.StatusCode)
	}
}

// token issues an API token as Ada, and is somebody sending it.
func (s *site) token(scope string) *browser {
	s.t.Helper()
	res := s.signedIn().do("POST", "/api/auth/tokens", map[string]string{"name": "script " + scope, "scope": scope, "expiresIn": "30d", "idleFor": "never"})
	if res.status != 201 {
		s.t.Fatalf("issue: %d %s", res.status, res.body)
	}
	agent := s.browser()
	agent.token = res.json(s.t)["secret"].(string)
	return agent
}

func TestATokenThatReadsIsRefusedAWrite(t *testing.T) {
	s := newSite(t)
	agent := s.token("read")
	res := agent.do("GET", "/api/v1/accounts", nil)
	if res.status != 200 || res.header.Get("Content-Type") != MediaType {
		t.Fatalf("a read: %d %s %s", res.status, res.header.Get("Content-Type"), res.body)
	}
	if res := agent.doc("POST", "/api/v1/posts", map[string]any{"data": map[string]any{"type": "posts"}}); res.status != 403 || errorCode(t, res) != CodeForbidden {
		t.Fatalf("a write: %d %s", res.status, res.body)
	}
	if res := agent.do("GET", "/api/auth/tokens", nil); res.status != 401 {
		t.Fatalf("a token reached the tokens: %d", res.status)
	}
	if res := agent.do("GET", "/api/accounts", nil); res.status != 401 {
		t.Fatalf("a token reached the interface's own routes: %d", res.status)
	}
	agent.token = "pio_nothing_here"
	if res := agent.do("GET", "/api/v1/accounts", nil); res.status != 401 || errorCode(t, res) != CodeUnauthenticated {
		t.Fatalf("a made-up token: %d %s", res.status, res.body)
	}
}

// doc sends a JSON:API document.
func (b *browser) doc(method, path string, body any) result {
	b.s.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, b.s.srv.URL+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", MediaType)
	req.Header.Set("Accept", MediaType)
	if b.token != "" {
		req.Header.Set("Authorization", "Bearer "+b.token)
	}
	res, err := b.client.Do(req)
	if err != nil {
		b.s.t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return result{status: res.StatusCode, header: res.Header, body: string(out)}
}

// errorCode is the code of a JSON:API error document's first error.
func errorCode(t *testing.T, r result) string {
	t.Helper()
	errs, _ := r.json(t)["errors"].([]any)
	if len(errs) == 0 {
		t.Fatalf("not an error document: %s", r.body)
	}
	return errs[0].(map[string]any)["code"].(string)
}

func TestAnAgentWritesAndQueuesAPostInJSONAPI(t *testing.T) {
	s := newSite(t)
	s.signedIn().connect()
	agent := s.token("write")

	up := agent.do("POST", "/api/v1/media", picture(t, 1080, 1350))
	if up.status != 201 || up.header.Get("Location") == "" {
		t.Fatalf("upload: %d %s", up.status, up.body)
	}
	media := up.json(t)["data"].(map[string]any)
	if media["type"] != "media" || media["attributes"].(map[string]any)["width"] != 1080.0 {
		t.Fatalf("picture: %v", media)
	}

	account := map[string]any{"data": map[string]any{"type": "accounts", "id": "1"}}
	made := agent.doc("POST", "/api/v1/posts", map[string]any{"data": map[string]any{
		"type":          "posts",
		"attributes":    map[string]any{"caption": "From an agent", "media": []map[string]string{{"id": media["id"].(string), "alt": "A gradient"}}},
		"relationships": map[string]any{"account": account},
	}})
	if made.status != 201 {
		t.Fatalf("create: %d %s", made.status, made.body)
	}
	post := made.json(t)["data"].(map[string]any)
	attrs := post["attributes"].(map[string]any)
	if attrs["status"] != "draft" || attrs["author"].(map[string]any)["username"] != adaUsername {
		t.Fatalf("a post written with no status: %v", attrs)
	}
	if post["relationships"].(map[string]any)["account"].(map[string]any)["data"].(map[string]any)["id"] != "1" {
		t.Fatalf("relationships: %v", post["relationships"])
	}

	at := s.now.Add(2 * time.Hour).Unix()
	queued := agent.doc("PATCH", "/api/v1/posts/"+post["id"].(string), map[string]any{"data": map[string]any{
		"type": "posts", "id": post["id"], "attributes": map[string]any{"status": "queued", "publishAt": at},
	}})
	if queued.status != 200 {
		t.Fatalf("queue: %d %s", queued.status, queued.body)
	}
	got := queued.json(t)["data"].(map[string]any)["attributes"].(map[string]any)
	if got["status"] != "queued" || got["publishAt"] != float64(at) || got["caption"] != "From an agent" {
		t.Fatalf("a PATCH changed what it did not name, or not what it did: %v", got)
	}

	typed := strings.ToUpper(post["id"].(string))
	if res := agent.do("GET", "/api/v1/posts/"+typed[:4]+"-"+typed[4:], nil); res.status != 200 {
		t.Fatalf("the id as typed, in capitals with a hyphen: %d %s", res.status, res.body)
	}

	list := agent.do("GET", "/api/v1/posts?filter[status]=queued&page[size]=1", nil).json(t)
	if len(list["data"].([]any)) != 1 || list["meta"].(map[string]any)["total"] != 1.0 {
		t.Fatalf("list: %v", list)
	}
}

func TestAQueuedPostInstagramWouldRefuseIsAnErrorForEachReason(t *testing.T) {
	s := newSite(t)
	s.signedIn().connect()
	agent := s.token("write")
	media := agent.do("POST", "/api/v1/media", picture(t, 500, 1000)).json(t)["data"].(map[string]any)
	res := agent.doc("POST", "/api/v1/posts", map[string]any{"data": map[string]any{
		"type": "posts",
		"attributes": map[string]any{
			"status": "queued", "caption": strings.Repeat("#tag ", 31) + strings.Repeat("x", 2200),
			"media": []map[string]string{{"id": media["id"].(string)}},
		},
		"relationships": map[string]any{"account": map[string]any{"data": map[string]any{"type": "accounts", "id": "1"}}},
	}})
	errs, _ := res.json(t)["errors"].([]any)
	if res.status != 422 || len(errs) != 2 || errorCode(t, res) != CodeNotPublishable {
		t.Fatalf("got %d %s", res.status, res.body)
	}
}

func TestJSONAPIIsHeldToItsMediaType(t *testing.T) {
	s := newSite(t)
	agent := s.token("write")
	if res := agent.do("POST", "/api/v1/posts", map[string]any{"data": map[string]any{"type": "posts"}}); res.status != 415 || errorCode(t, res) != CodeUnsupportedMediaType {
		t.Fatalf("plain JSON: %d %s", res.status, res.body)
	}
	req, _ := http.NewRequest("GET", s.srv.URL+"/api/v1/accounts", nil)
	req.Header.Set("Authorization", "Bearer "+agent.token)
	req.Header.Set("Accept", MediaType+"; charset=utf-8")
	res, _ := agent.client.Do(req)
	if res.StatusCode != 406 {
		t.Fatalf("an Accept with a parameter JSON:API does not allow: %d", res.StatusCode)
	}
	if res := agent.doc("PATCH", "/api/v1/posts/8qw4tz9k", map[string]any{"data": map[string]any{"type": "accounts", "id": "1"}}); res.status != 409 {
		t.Fatalf("the wrong type: %d %s", res.status, res.body)
	}
	if res := agent.do("GET", "/api/v1/posts/nope", nil); res.status != 400 || errorCode(t, res) != CodeInvalid {
		t.Fatalf("a post id that is not one: %d %s", res.status, res.body)
	}
	if res := agent.do("GET", "/api/v1/nope", nil); res.status != 404 || errorCode(t, res) != CodeNotFound {
		t.Fatalf("no such endpoint: %d %s", res.status, res.body)
	}
}

func TestAnAgentAccessLinkShowsItsTokenForFiveMinutes(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	made := b.do("POST", "/api/auth/agent-access", map[string]string{"scope": "write"}).json(t)
	link := made["url"].(string)
	page := s.browser().do("GET", link, nil)
	if page.status != 200 || !strings.Contains(page.body, "pio_") || page.header.Get("Cache-Control") != "no-store" ||
		!strings.Contains(page.body, "DO NOT REMOVE THE TOKEN, IT WILL EXPIRE ITSELF.") {
		t.Fatalf("the page: %d %s", page.status, page.body)
	}
	if first := strings.SplitN(page.body, "\n", 4); strings.Contains(strings.Join(first[:3], "\n"), "pio_") {
		t.Fatal("the token is in the lines a chat previews")
	}
	s.now = s.now.Add(AccessLinkFor)
	if res := s.browser().do("GET", link, nil); res.status != 404 {
		t.Fatalf("after five minutes: %d", res.status)
	}
}

// connect goes through connecting Instagram as a browser does, signing in as the stand-in's
// first account, and says where it ended up.
func (b *browser) connect() string { return b.connectAs(standin.Username) }

// connectAs is connect, signing in at Meta and sharing accounts, separated by commas.
func (b *browser) connectAs(accounts string) string {
	b.s.t.Helper()
	res := b.do("GET", "/oauth/instagram/start", nil)
	if res.status != 302 {
		b.s.t.Fatalf("start: %d %s", res.status, res.body)
	}
	if to := res.header.Get("Location"); !strings.Contains(to, "prompt=login") || !strings.Contains(to, "config_id=") {
		b.s.t.Fatalf("Meta is not asked to sign in afresh, under the configuration: %s", to)
	}
	at := b.do("GET", res.header.Get("Location")+"&account="+url.QueryEscape(accounts), nil)
	if at.status != 302 {
		b.s.t.Fatalf("Instagram: %d %s", at.status, at.body)
	}
	back := b.do("GET", at.header.Get("Location"), nil)
	if back.status != 302 {
		b.s.t.Fatalf("callback: %d %s", back.status, back.body)
	}
	return back.header.Get("Location")
}

func TestConnectingInstagramKeepsTheAccountItSignedInAs(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	if to := b.connect(); to != "/accounts?connected="+standin.Username {
		t.Fatalf("ended up at %s", to)
	}
	list := b.do("GET", "/api/accounts", nil).json(t)["accounts"].([]any)
	if len(list) != 1 {
		t.Fatalf("accounts: %v", list)
	}
	a := list[0].(map[string]any)
	if a["username"] != standin.Username || a["state"] != "connected" || a["connectedBy"] == nil {
		t.Fatalf("account: %v", a)
	}
	if strings.Contains(b.do("GET", "/api/accounts", nil).body, "stand-in-token") {
		t.Fatal("the token left the server")
	}
	// Its picture is fetched from Instagram and served from here, to anybody, cached for good.
	pic, _ := a["picture"].(string)
	at := strings.Index(pic, "/pictures/")
	if at < 0 {
		t.Fatalf("picture: %q", pic)
	}
	got := s.browser().do("GET", pic[at:], nil)
	if got.status != 200 || got.header.Get("Content-Type") != "image/jpeg" ||
		!strings.Contains(got.header.Get("Cache-Control"), "immutable") {
		t.Fatalf("the picture: %d %q %q", got.status, got.header.Get("Content-Type"), got.header.Get("Cache-Control"))
	}
	if res := s.browser().do("GET", "/pictures/nobodys", nil); res.status != 404 {
		t.Fatalf("a key nobody has: %d", res.status)
	}
}

func TestEachAccountSignedInAsIsConnectedBesideTheOthers(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	for _, account := range []string{"first.studio", "second.studio", "first.studio"} {
		if to := b.connectAs(account); to != "/accounts?connected="+account {
			t.Fatalf("connecting %s ended up at %s", account, to)
		}
	}
	list := b.do("GET", "/api/accounts", nil).json(t)["accounts"].([]any)
	if len(list) != 2 {
		t.Fatalf("accounts: %v", list)
	}
	for i, want := range []string{"first.studio", "second.studio"} {
		if got := list[i].(map[string]any)["username"]; got != want {
			t.Fatalf("account %d is %v, want %s", i, got, want)
		}
	}
}

func TestEveryAccountOneSignInSharesIsConnected(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	to, _ := url.Parse(b.connectAs("first.studio, second.studio"))
	if to.Path != "/accounts" || to.Query().Get("connected") != "first.studio,second.studio" {
		t.Fatalf("ended up at %s", to)
	}
	list := b.do("GET", "/api/accounts", nil).json(t)["accounts"].([]any)
	if len(list) != 2 {
		t.Fatalf("accounts: %v", list)
	}
	for _, a := range list {
		if a := a.(map[string]any); a["state"] != "connected" || a["tokenExpires"] != 0.0 {
			t.Fatalf("account: %v", a)
		}
	}
}

func TestASignInCancelledConnectsNothingAndSaysSo(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	res := b.do("GET", "/oauth/instagram/start", nil)
	at := b.do("GET", res.header.Get("Location")+"&cancel=1", nil)
	back := b.do("GET", at.header.Get("Location"), nil)
	to, _ := url.Parse(back.header.Get("Location"))
	if to.Path != "/accounts" || to.Query().Get("error") != "The accounts were not let to be connected." {
		t.Fatalf("ended up at %s", to)
	}
	if list := b.do("GET", "/api/accounts", nil).json(t)["accounts"].([]any); len(list) != 0 {
		t.Fatalf("an account was connected: %v", list)
	}
}

func TestCheckingAnAccountTriesEverythingButPublishing(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	b.connect()
	res := b.do("POST", "/api/accounts/1/check", nil)
	if res.status != 200 {
		t.Fatalf("check: %d %s", res.status, res.body)
	}
	out := res.json(t)
	steps := out["steps"].([]any)
	if out["ok"] != true || len(steps) != 3 {
		t.Fatalf("check: %v", out)
	}
	for _, st := range steps {
		if st := st.(map[string]any); st["ok"] != true || st["said"] == "" {
			t.Fatalf("step: %v", st)
		}
	}
	if n := s.ig.PublishedCount(); n != 0 {
		t.Fatalf("a check published %d posts", n)
	}
	if res := b.do("POST", "/api/accounts/9/check", nil); res.status != 404 {
		t.Fatalf("no such account: %d %s", res.status, res.body)
	}
}

func TestAConnectionCameBackToSomebodyWhoDidNotStartItIsRefused(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	res := b.do("GET", "/oauth/instagram/start", nil)
	at := b.do("GET", res.header.Get("Location")+"&account=x", nil)
	// Somebody else, signed in, sent the same link.
	ctx := context.Background()
	if _, err := s.st.MakeUser(ctx, "bob", "bob's password"); err != nil {
		t.Fatal(err)
	}
	other := s.signedInAs("bob", "bob's password")
	back := other.do("GET", at.header.Get("Location"), nil)
	if loc := back.header.Get("Location"); !strings.HasPrefix(loc, "/accounts?error=") {
		t.Fatalf("ended up at %s", loc)
	}
	if list := b.do("GET", "/api/accounts", nil).json(t)["accounts"].([]any); len(list) != 0 {
		t.Fatalf("an account was connected: %v", list)
	}
}

func picture(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h)))
	return buf.Bytes()
}

func TestAPostInstagramWouldRefuseIsKeptAsADraftAndRefusedInTheQueue(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	b.connect()
	tall := b.do("POST", "/api/media", picture(t, 500, 1000))
	if tall.status != 201 {
		t.Fatalf("upload: %d %s", tall.status, tall.body)
	}
	m := tall.json(t)["media"].(map[string]any)
	if pic := s.browser().do("GET", m["url"].(string), nil); pic.status != 200 || pic.header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("the picture's public address: %d", pic.status)
	}
	// Tall, which is cropped rather than refused; the hashtags are what Instagram would refuse.
	post := map[string]any{"account": 1, "caption": strings.Repeat("#tag ", 31), "status": "draft", "media": []map[string]string{{"id": m["id"].(string)}}}
	draft := b.do("POST", "/api/posts", post)
	if draft.status != 201 {
		t.Fatalf("a draft: %d %s", draft.status, draft.body)
	}
	if problems := draft.json(t)["post"].(map[string]any)["problems"].([]any); len(problems) != 1 {
		t.Fatalf("problems: %v", problems)
	}
	post["status"] = "queued"
	res := b.do("POST", "/api/posts", post)
	if res.status != 422 || res.json(t)["code"] != CodeNotPublishable {
		t.Fatalf("queued: %d %s", res.status, res.body)
	}
	if s.woken != 0 {
		t.Fatal("the queue was woken for nothing")
	}
}

func TestAPostQueuedForNowWakesTheQueueAndOneForLaterDoesNot(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	b.connect()
	m := b.do("POST", "/api/media", picture(t, 1080, 1080)).json(t)["media"].(map[string]any)
	pics := []map[string]string{{"id": m["id"].(string), "alt": "a square"}}
	later := b.do("POST", "/api/posts", map[string]any{"account": 1, "status": "queued", "publishAt": s.now.Add(time.Hour).Unix(), "media": pics})
	if later.status != 201 || s.woken != 0 {
		t.Fatalf("later: %d %s, woken %d", later.status, later.body, s.woken)
	}
	now := b.do("POST", "/api/posts", map[string]any{"account": 1, "status": "queued", "media": pics})
	if now.status != 201 || s.woken != 1 {
		t.Fatalf("now: %d %s, woken %d", now.status, now.body, s.woken)
	}
	list := b.do("GET", "/api/posts?status=queued", nil).json(t)
	if list["total"] != 2.0 || list["totals"].(map[string]any)["queued"] != 2.0 {
		t.Fatalf("list: %v", list)
	}
	first := list["posts"].([]any)[0].(map[string]any)
	if first["publishAt"] != float64(s.now.Unix()) || first["media"].([]any)[0].(map[string]any)["alt"] != "a square" {
		t.Fatalf("soonest first: %v", first)
	}
}

// relay sets one up, which keeps what it is handed.
func (s *site) relay() {
	s.t.Helper()
	if err := s.st.SetRelay(context.Background(), store.Relay{Host: "relay", Port: 587, Security: store.SecurityStartTLS, FromAddress: "p@example.com"}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *site) mailed() []mail.Message {
	s.mailer.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]mail.Message(nil), s.letters...)
}

// after is what follows marker in a letter, to the end of its line.
func after(body, marker string) string {
	rest := body[strings.Index(body, marker)+len(marker):]
	if i := strings.IndexAny(rest, "\n "); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func TestAnAddressIsAddedOnceItsCodeComesBack(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	if res := b.do("POST", "/api/auth/email", map[string]string{"email": "ada@example.com"}); res.status != 400 {
		t.Fatalf("with no relay: %d %s", res.status, res.body)
	}
	s.relay()
	if got := b.do("GET", "/api/auth/instance", nil).json(t); got["recovery"] != true {
		t.Fatalf("instance: %v", got)
	}
	if res := b.do("POST", "/api/auth/email", map[string]string{"email": "ada@example.com"}); res.status != 204 {
		t.Fatalf("start: %d %s", res.status, res.body)
	}
	letters := s.mailed()
	if len(letters) != 1 || letters[0].To != "ada@example.com" {
		t.Fatalf("letters: %+v", letters)
	}
	if me := b.do("GET", "/api/auth/me", nil).json(t); me["user"].(map[string]any)["email"] != "" {
		t.Fatalf("an address before its code came back: %v", me["user"])
	}
	code := after(letters[0].Body, "Your code is ")
	res := b.do("POST", "/api/auth/email/confirm", map[string]string{"code": code})
	if res.status != 200 || res.json(t)["user"].(map[string]any)["email"] != "ada@example.com" {
		t.Fatalf("confirm: %d %s", res.status, res.body)
	}
}

func TestForgettingAPasswordMailsALinkOnlyToAnAddressProvedAndSaysTheSameEitherWay(t *testing.T) {
	s := newSite(t)
	ada, _ := s.st.UserNamed(context.Background(), adaUsername)
	for _, email := range []string{"ada@example.com", "nobody@example.com"} {
		if res := s.browser().do("POST", "/api/auth/forgot", map[string]string{"email": email}); res.status != 204 {
			t.Fatalf("with no relay, %s: %d", email, res.status)
		}
	}
	s.relay()
	code, _ := s.st.StartEmail(context.Background(), ada.ID, "ada@example.com")
	if _, err := s.st.ConfirmEmail(context.Background(), ada.ID, code); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"nobody@example.com", "ADA@example.com"} {
		if res := s.browser().do("POST", "/api/auth/forgot", map[string]string{"email": email}); res.status != 204 {
			t.Fatalf("%s: %d", email, res.status)
		}
	}
	letters := s.mailed()
	if len(letters) != 1 || letters[0].To != "ada@example.com" {
		t.Fatalf("letters: %+v", letters)
	}
	token := after(letters[0].Body, "/password#")
	b := s.browser()
	if check := b.do("POST", "/api/auth/link/check", map[string]string{"token": token}).json(t); check["username"] != adaUsername {
		t.Fatalf("check: %v", check)
	}
	if res := b.do("POST", "/api/auth/link", map[string]string{"token": token, "password": "a new password"}); res.status != 204 {
		t.Fatalf("using it: %d %s", res.status, res.body)
	}
	if res := b.do("GET", "/api/auth/me", nil); res.status != 200 {
		t.Fatalf("not signed in by the link: %d", res.status)
	}
}

func TestSomebodyInvitedChoosesTheirUsernameAndIsSignedIn(t *testing.T) {
	s := newSite(t)
	res := s.signedIn().do("POST", "/api/users/invitations", nil)
	if res.status != 201 {
		t.Fatalf("invite: %d %s", res.status, res.body)
	}
	link := res.json(t)["link"].(string)
	token := link[strings.Index(link, "#")+1:]
	bob := s.browser()
	check := bob.do("POST", "/api/auth/link/check", map[string]string{"token": token}).json(t)
	if check["kind"] != store.LinkInvitation || check["username"] != "" {
		t.Fatalf("check: %v", check)
	}
	if res := bob.do("POST", "/api/auth/link", map[string]string{"token": token, "username": "Ada", "password": "bob's password"}); res.status != 409 {
		t.Fatalf("a username taken: %d %s", res.status, res.body)
	}
	if res := bob.do("POST", "/api/auth/link", map[string]string{"token": token, "username": "bob", "password": "bob's password"}); res.status != 204 {
		t.Fatalf("use: %d %s", res.status, res.body)
	}
	me := bob.do("GET", "/api/auth/me", nil).json(t)
	if u := me["user"].(map[string]any); u["username"] != "bob" || u["email"] != "" {
		t.Fatalf("me: %v", u)
	}
}

func TestTheOpenAPIDocumentNamesThisServer(t *testing.T) {
	s := newSite(t)
	res := s.browser().do("GET", "/api/v1/openapi.json", nil)
	doc := res.json(t)
	if doc["servers"].([]any)[0].(map[string]any)["url"] != s.srv.URL {
		t.Fatalf("servers: %v", doc["servers"])
	}
}

func TestAMistypedAPIPathIsAJSONRefusal(t *testing.T) {
	s := newSite(t)
	res := s.signedIn().do("GET", "/api/nope", nil)
	if res.status != 404 || res.json(t)["code"] != CodeNotFound {
		t.Fatalf("got %d %s", res.status, res.body)
	}
}

func TestTagsTieAPostToItsTwinAndAreChangedOnceItIsOut(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	b.connect()
	agent := s.token("write")
	up := b.do("POST", "/api/media", picture(t, 1080, 1080))
	pic := up.json(t)["media"].(map[string]any)["id"].(string)

	made := b.do("POST", "/api/posts", map[string]any{
		"account": 1, "caption": "Spring", "status": "queued", "tags": []string{"Spring Sale", "launch"},
		"media": []map[string]string{{"id": pic}},
	})
	if made.status != 201 {
		t.Fatalf("create: %d %s", made.status, made.body)
	}
	id := made.json(t)["post"].(map[string]any)["id"].(string)
	if res := b.do("POST", "/api/posts", map[string]any{
		"account": 1, "status": "draft", "media": []map[string]string{{"id": pic}}, "tags": []string{"a, b"},
	}); res.status != 400 {
		t.Fatalf("a tag with a comma: %d %s", res.status, res.body)
	}

	listed := agent.do("GET", "/api/v1/posts?filter[tag]=SPRING%20SALE", nil).json(t)
	data := listed["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("filter[tag]: %v", listed)
	}
	attrs := data[0].(map[string]any)["attributes"].(map[string]any)
	if tags := attrs["tags"].([]any); len(tags) != 2 || tags[0] != "spring sale" {
		t.Fatalf("tags: %v", tags)
	}
	if totals := listed["meta"].(map[string]any)["totals"].(map[string]any); totals["queued"] != 1.0 {
		t.Fatalf("totals within the tag: %v", totals)
	}

	if _, err := s.st.ClaimDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.st.MarkPublished(context.Background(), id, "media", "https://instagram.com/p/x"); err != nil {
		t.Fatal(err)
	}
	doc := func(attrs map[string]any) map[string]any {
		return map[string]any{"data": map[string]any{"type": "posts", "id": id, "attributes": attrs}}
	}
	if res := agent.doc("PATCH", "/api/v1/posts/"+id, doc(map[string]any{"caption": "Changed", "tags": []string{"x"}})); res.status != 409 {
		t.Fatalf("a published post's caption: %d %s", res.status, res.body)
	}
	res := agent.doc("PATCH", "/api/v1/posts/"+id, doc(map[string]any{"tags": []string{"launch", "x twin"}}))
	if res.status != 200 {
		t.Fatalf("a published post's tags: %d %s", res.status, res.body)
	}
	if tags := res.json(t)["data"].(map[string]any)["attributes"].(map[string]any)["tags"].([]any); len(tags) != 2 || tags[1] != "x twin" {
		t.Fatalf("tags after: %v", tags)
	}

	put := b.do("PUT", "/api/posts/"+id+"/tags", map[string]any{"tags": []string{}})
	if put.status != 200 || len(put.json(t)["post"].(map[string]any)["tags"].([]any)) != 0 {
		t.Fatalf("tags taken off: %d %s", put.status, put.body)
	}
	if list := b.do("GET", "/api/posts?tag=launch", nil).json(t); list["total"] != 0.0 {
		t.Fatalf("still tagged: %v", list)
	}
}

func TestAPostCarriesPeopleCollaboratorsALocationAndTheAILabelAndIsCheckedUnpublished(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	b.connect()
	agent := s.token("write")
	pic := b.do("POST", "/api/media", picture(t, 1080, 1080)).json(t)["media"].(map[string]any)["id"].(string)
	body := map[string]any{
		"account": 1, "caption": "Friends", "status": "draft",
		"media":         []map[string]any{{"id": pic, "alt": "", "people": []map[string]any{{"username": "@Ada", "x": 0.25, "y": 0.75}}}},
		"collaborators": []string{"Bob.Studio"},
		"location":      "https://www.facebook.com/profile.php?id=123456789",
		"aiGenerated":   true,
	}

	// The interface checks what it has, saved or not: nothing is kept, and nothing published.
	res := b.do("POST", "/api/posts/check", body)
	if res.status != 200 || res.json(t)["ok"] != true {
		t.Fatalf("check unsaved: %d %s", res.status, res.body)
	}
	if list := b.do("GET", "/api/posts", nil).json(t); list["total"] != 0.0 || s.ig.PublishedCount() != 0 {
		t.Fatalf("a check kept or published something: %v", list)
	}

	made := b.do("POST", "/api/posts", body)
	if made.status != 201 {
		t.Fatalf("create: %d %s", made.status, made.body)
	}
	post := made.json(t)["post"].(map[string]any)
	people := post["media"].([]any)[0].(map[string]any)["people"].([]any)
	if post["location"] != "123456789" || post["aiGenerated"] != true || post["collaborators"].([]any)[0] != "bob.studio" ||
		len(people) != 1 || people[0].(map[string]any)["username"] != "ada" || people[0].(map[string]any)["x"] != 0.25 {
		t.Fatalf("post: %v", post)
	}
	id := post["id"].(string)

	got := agent.do("GET", "/api/v1/posts/"+id, nil).json(t)["data"].(map[string]any)["attributes"].(map[string]any)
	if got["location"] != "123456789" || got["media"].([]any)[0].(map[string]any)["people"].([]any)[0].(map[string]any)["y"] != 0.75 {
		t.Fatalf("v1: %v", got)
	}
	// A PATCH of the caption leaves the rest as it was.
	patched := agent.doc("PATCH", "/api/v1/posts/"+id, map[string]any{"data": map[string]any{
		"type": "posts", "id": id, "attributes": map[string]any{"caption": "Changed"},
	}}).json(t)["data"].(map[string]any)["attributes"].(map[string]any)
	if patched["location"] != "123456789" || len(patched["media"].([]any)[0].(map[string]any)["people"].([]any)) != 1 {
		t.Fatalf("a PATCH changed what it did not name: %v", patched)
	}

	checked := agent.do("POST", "/api/v1/posts/"+id+"/check", nil)
	if checked.status != 200 || checked.json(t)["meta"].(map[string]any)["ok"] != true {
		t.Fatalf("v1 check: %d %s", checked.status, checked.body)
	}
	if s.ig.PublishedCount() != 0 {
		t.Fatal("a check published")
	}

	body["status"] = "queued"
	body["collaborators"] = []string{"not a name"}
	if res := b.do("POST", "/api/posts", body); res.status != 422 || !strings.Contains(res.body, "not an Instagram username") {
		t.Fatalf("a collaborator that is no username, queued: %d %s", res.status, res.body)
	}
	body["media"] = []map[string]any{{"id": pic, "people": []map[string]any{{"username": "ada", "x": 1.5, "y": 0}}}}
	if res := b.do("POST", "/api/posts", body); res.status != 400 {
		t.Fatalf("somebody off the picture: %d %s", res.status, res.body)
	}
}

func TestSavingOverAChangeMadeElsewhereIsRefusedAsChangedAndForcedWithoutAVersion(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	b.connect()
	agent := s.token("write")
	pic := b.do("POST", "/api/media", picture(t, 1080, 1080)).json(t)["media"].(map[string]any)["id"].(string)
	body := map[string]any{"account": 1, "caption": "Mine", "status": "draft", "media": []map[string]any{{"id": pic}}}
	post := b.do("POST", "/api/posts", body).json(t)["post"].(map[string]any)
	id := post["id"].(string)

	// An agent changes the caption while the interface has it open.
	if res := agent.doc("PATCH", "/api/v1/posts/"+id, map[string]any{"data": map[string]any{
		"type": "posts", "id": id, "attributes": map[string]any{"caption": "The agent's"},
	}}); res.status != 200 {
		t.Fatalf("agent: %d %s", res.status, res.body)
	}
	body["caption"], body["version"] = "Mine, edited", post["version"]
	res := b.do("PUT", "/api/posts/"+id, body)
	if res.status != 409 || res.json(t)["code"] != CodeChanged {
		t.Fatalf("over the agent's change: %d %s", res.status, res.body)
	}
	delete(body, "version")
	res = b.do("PUT", "/api/posts/"+id, body)
	if res.status != 200 || res.json(t)["post"].(map[string]any)["caption"] != "Mine, edited" {
		t.Fatalf("overwritten anyway: %d %s", res.status, res.body)
	}
}

func TestEachUserSeesOnlyTheirOwnAccountsAndPosts(t *testing.T) {
	s := newSite(t)
	ada := s.signedIn()
	ada.connect()
	pic := ada.do("POST", "/api/media", picture(t, 1080, 1080)).json(t)["media"].(map[string]any)["id"].(string)
	post := ada.do("POST", "/api/posts", map[string]any{"account": 1, "status": "draft", "media": []map[string]any{{"id": pic}}}).json(t)["post"].(map[string]any)
	id := post["id"].(string)

	if _, err := s.st.MakeUser(context.Background(), "bob", "bob's password"); err != nil {
		t.Fatal(err)
	}
	bob := s.signedInAs("bob", "bob's password")
	if list := bob.do("GET", "/api/accounts", nil).json(t)["accounts"].([]any); len(list) != 0 {
		t.Fatalf("Bob sees accounts: %v", list)
	}
	if list := bob.do("GET", "/api/posts", nil).json(t); list["total"] != 0.0 {
		t.Fatalf("Bob sees posts: %v", list)
	}
	for _, path := range []string{"/api/posts/" + id, "/api/accounts/1", "/api/media/" + pic} {
		if res := bob.do("GET", path, nil); res.status != 404 {
			t.Fatalf("Bob reading %s: %d %s", path, res.status, res.body)
		}
	}
	if res := bob.do("POST", "/api/posts", map[string]any{"account": 1, "status": "draft", "media": []map[string]any{{"id": pic}}}); res.status != 400 {
		t.Fatalf("Bob posting to Ada's account: %d %s", res.status, res.body)
	}

	// The same Instagram account, connected by Bob: his own, beside Ada's.
	if to := bob.connect(); !strings.HasPrefix(to, "/accounts?connected=") {
		t.Fatalf("Bob connecting: %s", to)
	}
	mine := bob.do("GET", "/api/accounts", nil).json(t)["accounts"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["id"] == 1.0 {
		t.Fatalf("Bob's accounts: %v", mine)
	}
	if list := ada.do("GET", "/api/accounts", nil).json(t)["accounts"].([]any); len(list) != 1 {
		t.Fatalf("Ada's accounts after Bob connected: %v", list)
	}
}

func TestAProxySetInSettingsCarriesEveryRequestToMeta(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	px := standin.NewProxio("px_secret")
	t.Cleanup(px.Close)

	if res := b.do("POST", "/api/settings/proxy/check", map[string]string{"url": px.URL, "token": "px_wrong"}); res.status != 502 || res.json(t)["code"] != CodeProxyFailed {
		t.Fatalf("a token proxio does not take: %d %s", res.status, res.body)
	}
	if res := b.do("POST", "/api/settings/proxy/check", map[string]string{"url": px.URL, "token": "px_secret"}); res.status != 204 {
		t.Fatalf("a proxy that works: %d %s", res.status, res.body)
	}
	if res := b.do("PUT", "/api/settings/proxy", map[string]string{"url": "not a url", "token": "px_secret"}); res.status != 400 {
		t.Fatalf("an address that is not one: %d %s", res.status, res.body)
	}
	saved := b.do("PUT", "/api/settings/proxy", map[string]string{"url": px.URL + "/", "token": "px_secret"})
	if saved.status != 200 || strings.Contains(saved.body, "px_secret") || saved.json(t)["tokenSet"] != true {
		t.Fatalf("saved: %d %s", saved.status, saved.body)
	}
	// Saved again with the token left empty: the saved one stays.
	if res := b.do("PUT", "/api/settings/proxy", map[string]string{"url": px.URL}); res.status != 200 {
		t.Fatalf("saved without the token: %d %s", res.status, res.body)
	}

	if to := b.connect(); !strings.HasPrefix(to, "/accounts?connected=") {
		t.Fatalf("connecting through the proxy: %s", to)
	}
	relayed := px.Relayed.Load()
	if relayed < 2 {
		t.Fatalf("%d requests went through the proxy", relayed)
	}

	if res := b.do("DELETE", "/api/settings/proxy", nil); res.status != 204 {
		t.Fatalf("removed: %d %s", res.status, res.body)
	}
	if res := b.do("POST", "/api/accounts/1/check", nil); res.status != 200 || res.json(t)["ok"] != true || px.Relayed.Load() != relayed {
		t.Fatalf("after removing it, checked through it: %d %s, %d more", res.status, res.body, px.Relayed.Load()-relayed)
	}
}

func TestAVideoIsUploadedAsItIsAndMakesAReel(t *testing.T) {
	s := newSite(t)
	b := s.signedIn()
	b.connect()
	up := b.do("POST", "/api/media", mp4(mediatest.Movie("isom", 1920, 1080, true, 1000, 12_000)))
	if up.status != 201 {
		t.Fatalf("upload: %d %s", up.status, up.body)
	}
	m := up.json(t)["media"].(map[string]any)
	if m["kind"] != "video" || m["width"] != 1080.0 || m["height"] != 1920.0 || m["durationMs"] != 12000.0 ||
		!strings.HasSuffix(m["url"].(string), ".mp4") {
		t.Fatalf("media: %v", m)
	}
	if got := s.browser().do("GET", m["url"].(string), nil); got.status != 200 || got.header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("its address: %d %q", got.status, got.header.Get("Content-Type"))
	}

	limits := b.do("GET", "/api/platforms", nil).json(t)["platforms"].([]any)[0].(map[string]any)["limits"].(map[string]any)
	if reel := limits["reel"].(map[string]any); reel["videos"] != true || reel["images"] != false || reel["durationMax"] != 900.0 {
		t.Fatalf("a reel's limits: %v", reel)
	}

	pic := b.do("POST", "/api/media", picture(t, 1080, 1080)).json(t)["media"].(map[string]any)["id"].(string)
	reel := map[string]any{"account": 1, "kind": "reel", "caption": "Spring", "status": "queued", "media": []map[string]any{{"id": pic}}}
	if res := b.do("POST", "/api/posts", reel); res.status != 422 || !strings.Contains(res.body, "A reel is a video") {
		t.Fatalf("a reel of a picture: %d %s", res.status, res.body)
	}
	reel["media"] = []map[string]any{{"id": m["id"]}}
	reel["status"] = "draft"
	made := b.do("POST", "/api/posts", reel)
	if made.status != 201 {
		t.Fatalf("a reel: %d %s", made.status, made.body)
	}
	id := made.json(t)["post"].(map[string]any)["id"].(string)

	// Its kind is its for good: written again without one it stays a reel, and as another kind
	// it is refused, here and through the API.
	delete(reel, "kind")
	if res := b.do("PUT", "/api/posts/"+id, reel); res.status != 200 || res.json(t)["post"].(map[string]any)["kind"] != "reel" {
		t.Fatalf("written again without a kind: %d %s", res.status, res.body)
	}
	reel["kind"] = "post"
	if res := b.do("PUT", "/api/posts/"+id, reel); res.status < 400 || !strings.Contains(res.body, "A reel can't be changed to a post") {
		t.Fatalf("made a post: %d %s", res.status, res.body)
	}
	agent := s.token("write")
	if res := agent.doc("PATCH", "/api/v1/posts/"+id, map[string]any{"data": map[string]any{
		"type": "posts", "id": id, "attributes": map[string]any{"kind": "story"},
	}}); res.status < 400 || !strings.Contains(res.body, "A reel can't be changed to a story") {
		t.Fatalf("made a story through the API: %d %s", res.status, res.body)
	}
}

// Each request is logged with the address it came from.
func TestARequestIsLoggedWithTheAddress(t *testing.T) {
	s := newSite(t)
	var logged bytes.Buffer
	s.api.log = slog.New(slog.NewJSONHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
	s.api.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/nope", nil))
	want := `"msg":"request answered","ip":"192.0.2.1","method":"GET","path":"/api/nope"`
	if !strings.Contains(logged.String(), want) {
		t.Errorf("no %s in:\n%s", want, logged.String())
	}
}
