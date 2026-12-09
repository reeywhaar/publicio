// Package instagram speaks to Instagram: Meta's Unified Login, the token it gives, and
// publishing.
//
// It is the only package that does, and it knows nothing of the database. Everything here is the
// Instagram API with Unified Login, on graph.facebook.com, which reaches a professional account
// without a Facebook Page, signed in to with Instagram or with Facebook. See docs/instagram.md.
package instagram

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"publicio/internal/app"
	"publicio/internal/config"
)

// timeout bounds one request.
const timeout = 60 * time.Second

// Client is one Meta app, and its Unified Login configuration.
type Client struct {
	cfg config.Instagram
	// RedirectURI is where Meta sends a browser back to, as the configuration names it.
	RedirectURI string
	http        *http.Client
	// proxy is the proxio server every request goes through, or nil for none: set and cleared
	// while the process runs, from the instance's settings.
	proxy atomic.Pointer[proxio]
}

func New(cfg config.Instagram, redirectURI string) *Client {
	c := &Client{cfg: cfg, RedirectURI: redirectURI}
	c.http = &http.Client{Timeout: timeout, Transport: viaProxy{c: c, next: http.DefaultTransport}}
	return c
}

// proxio is a proxio server: https://github.com/reeywhaar/proxio. A request goes to its /proxy
// with the address it was for, and comes back as that address answered.
type proxio struct {
	base *url.URL
	// key is sha256 of the token, which is all a nonced token is made from.
	key string
}

// SetProxy sends every request through a proxio server from now on, with a token it issued.
func (c *Client) SetProxy(rawURL, token string) error {
	p, err := newProxio(rawURL, token)
	if err == nil {
		c.proxy.Store(p)
	}
	return err
}

// ClearProxy sends requests directly again.
func (c *Client) ClearProxy() { c.proxy.Store(nil) }

func newProxio(rawURL, token string) (*proxio, error) {
	u, err := url.Parse(strings.TrimSuffix(rawURL, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("the proxy's address is not a URL: %q", rawURL)
	}
	sum := sha256.Sum256([]byte(token))
	return &proxio{base: u, key: hex.EncodeToString(sum[:])}, nil
}

// nonced proves the token without sending it, as proxio takes it: pxc_<unix seconds>.<id>.<hash>,
// useless five minutes later, so a URL written into a log holds no credential.
func (p *proxio) nonced(now time.Time) string {
	ts := strconv.FormatInt(now.Unix(), 10)
	id := p.key[:8]
	sum := sha256.Sum256([]byte(ts + "." + id + "." + p.key))
	return "pxc_" + ts + "." + id + "." + hex.EncodeToString(sum[:])
}

// via is a request as proxio is sent it: the same method, headers and body, to its /proxy, with
// the address it was for. hide=1, so the target is not told this server's address.
func (p *proxio) via(req *http.Request) *http.Request {
	out := req.Clone(req.Context())
	u := *p.base
	u.Path = strings.TrimSuffix(u.Path, "/") + "/proxy"
	u.RawQuery = url.Values{"token": {p.nonced(time.Now())}, "url": {req.URL.String()}, "hide": {"1"}}.Encode()
	out.URL = &u
	out.Host = u.Host
	return out
}

// viaProxy sends a request through the client's proxy when it has one, and directly when not.
type viaProxy struct {
	c    *Client
	next http.RoundTripper
}

func (v viaProxy) RoundTrip(req *http.Request) (*http.Response, error) {
	if p := v.c.proxy.Load(); p != nil {
		req = p.via(req)
	}
	return v.next.RoundTrip(req)
}

// TryProxy sends one request to the Graph API through a proxio server, saved or not, and says
// whether it got there: anything the Graph API answers, a refusal included, is a proxy that works.
func (c *Client) TryProxy(ctx context.Context, rawURL, token string) error {
	p, err := newProxio(rawURL, token)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.GraphURL+"/"+app.GraphVersion+"/me", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultTransport.RoundTrip(p.via(req))
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return &Error{Proxy: true, Transient: true, Message: "it did not answer: " + err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.Header.Get("X-Proxio-Error") != "" {
		return proxyRefusal(resp.StatusCode, body)
	}
	return nil
}

// Configured reports whether there is an app to connect accounts through.
func (c *Client) Configured() bool { return c.cfg.Configured() }

// AuthorizeURL is where a browser is sent to let accounts be connected. What they are let do,
// and for how long, is the configuration's to say, rather than a scope here.
func (c *Client) AuthorizeURL(state string) string {
	q := url.Values{
		"client_id":     {c.cfg.AppID},
		"config_id":     {c.cfg.ConfigID},
		"redirect_uri":  {c.RedirectURI},
		"response_type": {"code"},
		"state":         {state},
		// Asked to sign in every time, with Instagram or Facebook, rather than going on as whoever
		// the browser is signed in to Facebook as: connecting another account means signing in as it.
		"prompt": {"login"},
	}
	return c.cfg.AuthorizeURL + "?" + q.Encode()
}

// Error is Instagram's refusal, in its words, or the proxy's, which says it could not get there.
type Error struct {
	Status    int
	Code      int
	Subcode   int
	Type      string
	Message   string
	UserTitle string
	UserMsg   string
	Transient bool
	// Proxy is whether it is the proxy's: Instagram said nothing.
	Proxy bool
}

func (e *Error) Error() string {
	if e.Proxy {
		return "Proxy: " + e.Message
	}
	msg := e.Message
	if e.UserMsg != "" {
		msg = e.UserMsg
	}
	if e.UserTitle != "" && e.UserMsg != "" {
		msg = e.UserTitle + ": " + e.UserMsg
	}
	if e.Code != 0 {
		return fmt.Sprintf("Instagram: %s (code %d)", msg, e.Code)
	}
	return "Instagram: " + msg
}

// TokenDead is whether the error says the token works no longer: expired, or the app taken out of
// the account's business portfolio, or the account moved to another. Only connecting again
// mends it.
func (e *Error) TokenDead() bool {
	return e.Code == 190 || e.Code == 102 || (e.Code == 10 && e.Status == http.StatusForbidden)
}

// Retryable is whether trying the same again later may work: Instagram's own say-so, its
// throttling, and its servers' failures.
func (e *Error) Retryable() bool {
	switch {
	case e.Transient, e.Status >= 500:
		return true
	case e.Code == 1, e.Code == 2, e.Code == 4, e.Code == 17, e.Code == 32, e.Code == 613:
		return true
	}
	return false
}

// TokenDead reports whether err is Instagram saying the token is dead.
func TokenDead(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.TokenDead()
}

// Retryable reports whether trying again later may get past err: Instagram's say-so, or a
// request that did not get an answer at all.
func Retryable(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Retryable()
}

// Token is an access token and when it stops working: zero for never, which is what a
// configuration gives unless it says otherwise.
type Token struct {
	AccessToken string
	ExpiresAt   time.Time
}

// Exchange turns the code a browser came back with into a token: a business integration system
// user's, for the accounts the sign-in shared.
func (c *Client) Exchange(ctx context.Context, code string) (Token, error) {
	q := url.Values{
		"client_id":     {c.cfg.AppID},
		"client_secret": {c.cfg.AppSecret},
		"redirect_uri":  {c.RedirectURI},
		"code":          {code},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.TokenURL+"?"+q.Encode(), nil)
	if err != nil {
		return Token{}, err
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := c.do(req, &out); err != nil {
		return Token{}, err
	}
	if out.AccessToken == "" {
		return Token{}, &Error{Message: "the code was exchanged for no token"}
	}
	tok := Token{AccessToken: out.AccessToken}
	if out.ExpiresIn > 0 {
		tok.ExpiresAt = time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)
	}
	return tok, nil
}

// Profile is a professional account a token reaches.
type Profile struct {
	// UserID is the account's id, which media is published under.
	UserID     string
	Username   string
	Name       string
	PictureURL string
}

// Accounts are the professional accounts a sign-in shared, which its token reaches: one or more.
func (c *Client) Accounts(ctx context.Context, token string) ([]Profile, error) {
	var out struct {
		Data []struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"data"`
	}
	q := url.Values{"fields": {"id,username"}, "limit": {"100"}}
	if err := c.get(ctx, token, "me/assigned_instagram_accounts", q, &out); err != nil {
		return nil, err
	}
	list := make([]Profile, 0, len(out.Data))
	for _, a := range out.Data {
		p, err := c.Profile(ctx, token, a.ID)
		if err != nil {
			// The name and the picture are for show: an account is connected without them.
			p = Profile{UserID: a.ID, Username: a.Username}
		}
		list = append(list, p)
	}
	return list, nil
}

// Profile is one account as it is now, which says too whether the token still reaches it.
func (c *Client) Profile(ctx context.Context, token, userID string) (Profile, error) {
	var out struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Name     string `json:"name"`
		Picture  string `json:"profile_picture_url"`
	}
	if err := c.get(ctx, token, userID, url.Values{"fields": {"id,username,name,profile_picture_url"}}, &out); err != nil {
		return Profile{}, err
	}
	if out.ID == "" {
		out.ID = userID
	}
	return Profile{UserID: out.ID, Username: out.Username, Name: out.Name, PictureURL: out.Picture}, nil
}

// pictureMax is the most a profile picture is taken at: Instagram's are a few tens of kilobytes.
const pictureMax = 2 << 20

// Picture fetches a profile picture from the address its profile gave, through the proxy when
// there is one, as every request to Meta goes. The address is signed to stop working within days,
// so the bytes are what is kept. Only a JPEG, PNG, WebP or GIF is taken.
func (c *Client) Picture(ctx context.Context, rawURL string) (data []byte, typ string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("the picture's address: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, "", fmt.Errorf("the picture could not be fetched: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("the picture could not be fetched: it answered %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, pictureMax+1))
	if err != nil {
		return nil, "", fmt.Errorf("the picture could not be read: %w", err)
	}
	if len(data) > pictureMax {
		return nil, "", fmt.Errorf("the picture is over %d MB", pictureMax>>20)
	}
	switch typ = http.DetectContentType(data); typ {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return data, typ, nil
	}
	return nil, "", fmt.Errorf("what came back is not a picture: %s", typ)
}

// PublishingLimit is how many posts an account has published through the API in the last 24
// hours, and how many it may: asked only with a token that may publish.
func (c *Client) PublishingLimit(ctx context.Context, token, userID string) (int, int, error) {
	var out struct {
		Data []struct {
			Usage  int `json:"quota_usage"`
			Config struct {
				Total int `json:"quota_total"`
			} `json:"config"`
		} `json:"data"`
	}
	q := url.Values{"fields": {"quota_usage,config"}}
	if err := c.get(ctx, token, userID+"/content_publishing_limit", q, &out); err != nil {
		return 0, 0, err
	}
	if len(out.Data) == 0 {
		return 0, 0, nil
	}
	return out.Data[0].Usage, out.Data[0].Config.Total, nil
}

// Image is a picture to publish, at an address Instagram fetches it from, with the people tagged
// on it.
type Image struct {
	URL     string
	AltText string
	People  []UserTag
	// Video is whether it is a video, sent as video_url: a story's may be.
	Video bool
}

// UserTag is somebody tagged on a picture: their username, at a point from 0 to 1 across and down
// the picture as it is published.
type UserTag struct {
	Username string  `json:"username"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// Extras are what a post carries beside its pictures: on a post of one picture, that picture's
// container has them, and on a carousel, the carousel's, as no item may.
type Extras struct {
	Caption string
	// Location is a Facebook Page's id, of a Page with a place.
	Location      string
	Collaborators []string
	AIGenerated   bool
}

func (e Extras) into(form url.Values) {
	if e.Caption != "" {
		form.Set("caption", e.Caption)
	}
	if e.Location != "" {
		form.Set("location_id", e.Location)
	}
	if len(e.Collaborators) > 0 {
		raw, _ := json.Marshal(e.Collaborators)
		form.Set("collaborators", string(raw))
	}
	if e.AIGenerated {
		form.Set("is_ai_generated", "true")
	}
}

// CreateImage makes a container for one picture: a post of its own, or, with no post, an item of a
// carousel.
func (c *Client) CreateImage(ctx context.Context, token, userID string, img Image, post *Extras) (string, error) {
	form := url.Values{"image_url": {img.URL}}
	if img.AltText != "" {
		form.Set("alt_text", img.AltText)
	}
	if len(img.People) > 0 {
		raw, _ := json.Marshal(img.People)
		form.Set("user_tags", string(raw))
	}
	if post == nil {
		form.Set("is_carousel_item", "true")
	} else {
		post.into(form)
	}
	return c.create(ctx, token, userID, form)
}

// CreateStory makes a container for a story: one picture or one video, with the people tagged on
// it. A story takes no caption, collaborators or location.
func (c *Client) CreateStory(ctx context.Context, token, userID string, m Image) (string, error) {
	form := url.Values{"media_type": {"STORIES"}}
	if m.Video {
		form.Set("video_url", m.URL)
	} else {
		form.Set("image_url", m.URL)
	}
	if len(m.People) > 0 {
		raw, _ := json.Marshal(m.People)
		form.Set("user_tags", string(raw))
	}
	return c.create(ctx, token, userID, form)
}

// CreateReel makes a container for a reel: a video, with what the post carries, shown in the feed
// as well as among reels.
func (c *Client) CreateReel(ctx context.Context, token, userID, videoURL string, post Extras) (string, error) {
	form := url.Values{"media_type": {"REELS"}, "video_url": {videoURL}, "share_to_feed": {"true"}}
	post.into(form)
	return c.create(ctx, token, userID, form)
}

// CreateCarousel makes a container of the items' containers, in order, with what the post carries.
func (c *Client) CreateCarousel(ctx context.Context, token, userID string, children []string, post Extras) (string, error) {
	form := url.Values{"media_type": {"CAROUSEL"}, "children": {strings.Join(children, ",")}}
	post.into(form)
	return c.create(ctx, token, userID, form)
}

func (c *Client) create(ctx context.Context, token, userID string, form url.Values) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if err := c.post(ctx, token, userID+"/media", form, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// Container statuses.
const (
	ContainerFinished   = "FINISHED"
	ContainerInProgress = "IN_PROGRESS"
	ContainerPublished  = "PUBLISHED"
	ContainerExpired    = "EXPIRED"
	ContainerError      = "ERROR"
)

// ContainerStatus is where a container is: FINISHED to publish, and the rest, with what
// Instagram says of an error.
func (c *Client) ContainerStatus(ctx context.Context, token, container string) (string, string, error) {
	var out struct {
		StatusCode string `json:"status_code"`
		Status     string `json:"status"`
	}
	if err := c.get(ctx, token, container, url.Values{"fields": {"status_code,status"}}, &out); err != nil {
		return "", "", err
	}
	return out.StatusCode, out.Status, nil
}

// Publish publishes a container and says the post's id.
func (c *Client) Publish(ctx context.Context, token, userID, container string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if err := c.post(ctx, token, userID+"/media_publish", url.Values{"creation_id": {container}}, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// Permalink is a published post's address on Instagram.
func (c *Client) Permalink(ctx context.Context, token, mediaID string) (string, error) {
	var out struct {
		Permalink string `json:"permalink"`
	}
	if err := c.get(ctx, token, mediaID, url.Values{"fields": {"permalink"}}, &out); err != nil {
		return "", err
	}
	return out.Permalink, nil
}

// Latest is the account's newest post: what a container that says it was published became, when
// the answer saying so was lost.
func (c *Client) Latest(ctx context.Context, token, userID string) (string, string, error) {
	var out struct {
		Data []struct {
			ID        string `json:"id"`
			Permalink string `json:"permalink"`
		} `json:"data"`
	}
	q := url.Values{"fields": {"id,permalink"}, "limit": {"1"}}
	if err := c.get(ctx, token, userID+"/media", q, &out); err != nil {
		return "", "", err
	}
	if len(out.Data) == 0 {
		return "", "", nil
	}
	return out.Data[0].ID, out.Data[0].Permalink, nil
}

func (c *Client) graph(path string) string {
	return c.cfg.GraphURL + "/" + app.GraphVersion + "/" + path
}

// get and post carry the token in the query and the body: Instagram reads either, and a
// form body keeps it out of any log a URL is written to.
func (c *Client) get(ctx context.Context, token, path string, q url.Values, out any) error {
	q.Set("access_token", token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.graph(path)+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	return c.do(req, out)
}

func (c *Client) post(ctx context.Context, token, path string, form url.Values, out any) error {
	form.Set("access_token", token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.graph(path), strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req, out)
}

// do sends a request and reads its answer into out, or Instagram's refusal into an *Error.
func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		// The URL holds the token; the error the client makes quotes it.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		if req.Context().Err() != nil {
			return req.Context().Err()
		}
		return &Error{Transient: true, Proxy: c.proxy.Load() != nil, Message: "it did not answer: " + err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return &Error{Transient: true, Message: "its answer could not be read: " + err.Error()}
	}
	if resp.Header.Get("X-Proxio-Error") != "" {
		return proxyRefusal(resp.StatusCode, body)
	}
	if resp.StatusCode >= 300 {
		return refusal(resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("Instagram answered with something that is not the JSON expected: %w", err)
	}
	return nil
}

// proxyRefusal is proxio failing a request, in its words: it could not reach Instagram, or would
// not take the token. One it could not reach may get through later.
func proxyRefusal(status int, body []byte) error {
	var out struct {
		Error string `json:"error"`
	}
	msg := fmt.Sprintf("it answered %d %s", status, http.StatusText(status))
	if json.Unmarshal(body, &out) == nil && out.Error != "" {
		msg = out.Error
	}
	if status == http.StatusUnauthorized {
		msg = "it does not take the token (" + msg + "). Check it in Settings."
	}
	return &Error{Proxy: true, Status: status, Message: msg, Transient: status >= 500}
}

// refusal reads either shape a refusal comes in: the Graph API's error object, and a flat one
// that answers from Instagram's own hosts have been seen in.
func refusal(status int, body []byte) error {
	var graph struct {
		Error *struct {
			Message   string `json:"message"`
			Type      string `json:"type"`
			Code      int    `json:"code"`
			Subcode   int    `json:"error_subcode"`
			Transient bool   `json:"is_transient"`
			UserTitle string `json:"error_user_title"`
			UserMsg   string `json:"error_user_msg"`
		} `json:"error"`
		ErrorType    string          `json:"error_type"`
		Code         json.RawMessage `json:"code"`
		ErrorMessage string          `json:"error_message"`
	}
	if json.Unmarshal(body, &graph) == nil {
		if g := graph.Error; g != nil {
			return &Error{
				Status: status, Code: g.Code, Subcode: g.Subcode, Type: g.Type, Message: g.Message,
				UserTitle: g.UserTitle, UserMsg: g.UserMsg, Transient: g.Transient,
			}
		}
		if graph.ErrorMessage != "" {
			code, _ := strconv.Atoi(strings.Trim(string(graph.Code), `"`))
			return &Error{Status: status, Code: code, Type: graph.ErrorType, Message: graph.ErrorMessage}
		}
	}
	return &Error{Status: status, Message: fmt.Sprintf("it answered %d %s", status, http.StatusText(status))}
}
