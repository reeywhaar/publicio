// Package standin is Instagram as far as publicio uses it: Meta's Unified Login, tokens, and
// publishing, for the tests and for running publicio from a checkout with no Meta app.
//
// It keeps what it was asked in memory, fetches every picture it is given the address of, as
// Instagram does, and can be told to refuse.
package standin

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"html"
	"image"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"

	"publicio/internal/app"
	"publicio/internal/config"
)

// Account is the professional account the stand-in signs in as unless it is told another.
const (
	UserID   = "17841400000000001"
	Username = "standin.studio"
)

// Container is what was asked to be published.
type Container struct {
	ID       string
	ImageURL string
	Caption  string
	AltText  string
	Children []string
	Item     bool
	Status   string
	// MediaType is what it was made as: "" for a picture, CAROUSEL, STORIES or REELS; VideoURL
	// is a story's or a reel's video, and ShareToFeed whether a reel was to be shown in the feed.
	MediaType   string
	VideoURL    string
	ShareToFeed bool
	// People are the user_tags it was given, Location its location_id, Collaborators its
	// collaborators, and AIGenerated whether is_ai_generated was true.
	People        []Tag
	Location      string
	Collaborators []string
	AIGenerated   bool
	// Width and Height are the picture's as it was fetched.
	Width  int
	Height int
}

// Tag is somebody tagged on a picture, as user_tags names them.
type Tag struct {
	Username string  `json:"username"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// Server is the stand-in.
type Server struct {
	*httptest.Server
	mu sync.Mutex
	// Containers are every container made, by id.
	Containers map[string]*Container
	// Published are the containers published, in order, and Media the posts they became.
	Published []string
	// Dead are tokens refused as Instagram refuses one revoked.
	Dead map[string]bool
	// Failures are refusals waiting to be given, by what they refuse: "media", "media_publish",
	// "status", "profile", "limit". Each is given once.
	Failures map[string][]int
	// ExpiresIn is how long a token is given for, in seconds; 0 for never, which is what a
	// configuration gives unless it says otherwise.
	ExpiresIn int64
	// Pending is how many times a new container says IN_PROGRESS before FINISHED.
	Pending int
	// FetchErrors are the pictures that could not be fetched, which a container then fails on.
	FetchErrors []string
	// PicturesFrom is where pictures are fetched from in place of the scheme and host an address
	// names: publicio's own on a network where the public address is the browser's.
	PicturesFrom string
	tokens       int
	next         int
	polls        map[string]int
	// owners are the accounts each token reaches, by their usernames.
	owners map[string][]string
	// names are the usernames of the accounts it has signed in as, by their ids.
	names map[string]string
}

// New starts the stand-in on a port of its own.
func New() *Server {
	s := build()
	s.Start()
	return s
}

// At starts the stand-in at an address, for a browser to be sent to.
func At(addr string) (*Server, error) {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := build()
	s.Listener.Close()
	s.Listener = l
	s.Start()
	return s, nil
}

func build() *Server {
	s := &Server{
		Containers: map[string]*Container{},
		Dead:       map[string]bool{},
		Failures:   map[string][]int{},
		polls:      map[string]int{},
		owners:     map[string][]string{},
		names:      map[string]string{UserID: Username},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /dialog/oauth", s.authorize)
	mux.HandleFunc("GET /"+app.GraphVersion+"/oauth/access_token", s.exchange)
	mux.HandleFunc("/"+app.GraphVersion+"/", s.graph)
	mux.HandleFunc("GET /profile-pictures/{name}", s.profilePicture)
	s.Server = httptest.NewUnstartedServer(mux)
	return s
}

// Config is a Meta app that speaks to the stand-in.
func (s *Server) Config() config.Instagram {
	return config.Instagram{
		AppID: "1234567890", AppSecret: "stand-in secret", ConfigID: "9876543210",
		AuthorizeURL: s.URL + "/dialog/oauth", TokenURL: s.URL + "/" + app.GraphVersion + "/oauth/access_token",
		GraphURL: s.URL,
	}
}

// Fail makes the next request of a kind refused with Instagram's error code.
func (s *Server) Fail(kind string, code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Failures[kind] = append(s.Failures[kind], code)
}

func (s *Server) failure(kind string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.Failures[kind]
	if len(list) == 0 {
		return 0
	}
	s.Failures[kind] = list[1:]
	return list[0]
}

func refuse(w http.ResponseWriter, code int) {
	status := http.StatusBadRequest
	transient := false
	msg := "Invalid parameter"
	switch code {
	case 190:
		msg, status = "Error validating access token: The session has been invalidated because the user changed their password.", http.StatusBadRequest
	case 2:
		msg, status, transient = "An unexpected error has occurred. Please retry your request later.", http.StatusServiceUnavailable, true
	case 9:
		msg = "Application request limit reached"
	case 10:
		msg, status = "(#10) Application does not have permission for this action", http.StatusForbidden
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
		"message": msg, "type": "OAuthException", "code": code, "is_transient": transient, "fbtrace_id": "AbCdEf",
	}})
}

// invalid refuses a request as the Graph API refuses a parameter it cannot take.
func invalid(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
		"message": msg, "type": "OAuthException", "code": 100, "fbtrace_id": "AbCdEf",
	}})
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// authorize is Meta's sign-in: a page asking which accounts to share, and, once they are given,
// the way back with a code for them, as somebody who lets them be connected at once. One who
// cancels goes back with Meta's refusal, and no state.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || q.Get("client_id") == "" || q.Get("config_id") == "" || q.Get("response_type") != "code" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	v := back.Query()
	if q.Get("cancel") != "" {
		v.Set("error", "access_denied")
		v.Set("error_reason", "user_denied")
		v.Set("error_description", "Permissions error")
		back.RawQuery = v.Encode()
		http.Redirect(w, r, back.String()+"#_=_", http.StatusFound)
		return
	}
	accounts := shared(q.Get("account"))
	if len(accounts) == 0 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`+
			`<title>Instagram's stand-in</title><style>body{font:14px system-ui;max-width:22rem;margin:4rem auto;padding:0 1rem}`+
			`input,button{font:inherit;padding:.4rem .6rem}</style><h1>Instagram's stand-in</h1>`+
			`<p>Share one account or more, separated by commas, each made the first time it is named.</p><form>`)
		for k, v := range q {
			fmt.Fprintf(w, `<input type="hidden" name="%s" value="%s">`, html.EscapeString(k), html.EscapeString(v[0]))
		}
		fmt.Fprintf(w, `<input name="account" value="%s" autofocus> <button>Allow</button> `+
			`<button name="cancel" value="1">Cancel</button></form>`, html.EscapeString(Username))
		return
	}
	v.Set("code", strings.Join(accounts, ","))
	v.Set("state", q.Get("state"))
	back.RawQuery = v.Encode()
	// Facebook's own: a fragment that is not part of the code.
	http.Redirect(w, r, back.String()+"#_=_", http.StatusFound)
}

// shared are the accounts a sign-in names, separated by commas.
func shared(list string) []string {
	var out []string
	for _, a := range strings.Split(list, ",") {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// exchange turns a code into a token for the accounts it names, as the configuration says: for
// ever, unless ExpiresIn says otherwise.
func (s *Server) exchange(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	accounts := shared(q.Get("code"))
	if q.Get("client_secret") == "" || q.Get("redirect_uri") == "" || len(accounts) == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
			"message": "Invalid verification code format.", "type": "OAuthException", "code": 100,
		}})
		return
	}
	out := map[string]any{"access_token": s.newToken(accounts), "token_type": "bearer"}
	if s.ExpiresIn > 0 {
		out["expires_in"] = s.ExpiresIn
	}
	answer(w, out)
}

// newToken is a token for accounts.
func (s *Server) newToken(accounts []string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens++
	token := fmt.Sprintf("stand-in-token-%d", s.tokens)
	s.owners[token] = accounts
	for _, a := range accounts {
		s.names[idOf(a)] = a
	}
	return token
}

// idOf is an account's id: worked out from its username, so it is the same in a stand-in started
// afresh, as an account's id on Instagram is the same whenever it is asked for. One numbered by
// arrival named another account after a restart, which publicio took for the same one.
func idOf(account string) string {
	if account == Username {
		return UserID
	}
	h := fnv.New64a()
	h.Write([]byte(account))
	return fmt.Sprintf("17841%012d", h.Sum64()%1_000_000_000_000)
}

// reaches are the accounts a token is for: the first account, for one it never gave.
func (s *Server) reaches(token string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if list := s.owners[token]; len(list) > 0 {
		return list
	}
	return []string{Username}
}

// account is the username of an account it has signed in as, by its id, or "".
func (s *Server) account(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.names[id]
}

func (s *Server) dead(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return token == "" || s.Dead[token]
}

// graph is the Graph API: the accounts a token reaches, an account, its media and media_publish,
// and a container or a post.
func (s *Server) graph(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	if s.dead(r.Form.Get("access_token")) {
		refuse(w, 190)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"+app.GraphVersion+"/"), "/")
	switch {
	case len(parts) == 2 && parts[0] == "me" && parts[1] == "assigned_instagram_accounts":
		data := []map[string]string{}
		for _, a := range s.reaches(r.Form.Get("access_token")) {
			data = append(data, map[string]string{"id": idOf(a), "username": a})
		}
		answer(w, map[string]any{"data": data})
	// An account's id, one signed in as since it started or before: a restart forgets the name.
	case len(parts) == 1 && strings.HasPrefix(parts[0], "17841"):
		if code := s.failure("profile"); code != 0 {
			refuse(w, code)
			return
		}
		// A picture of its own, at an address on this server, as Instagram's are on its CDN.
		picture := "http://" + r.Host + "/profile-pictures/" + parts[0] + ".jpg"
		answer(w, map[string]any{"id": parts[0], "username": s.account(parts[0]), "name": "", "profile_picture_url": picture})
	case len(parts) == 2 && parts[1] == "content_publishing_limit":
		if code := s.failure("limit"); code != 0 {
			refuse(w, code)
			return
		}
		s.mu.Lock()
		used := len(s.Published)
		s.mu.Unlock()
		answer(w, map[string]any{"data": []map[string]any{{
			"quota_usage": used, "config": map[string]int{"quota_total": 100, "quota_duration": 86400},
		}}})
	case len(parts) == 2 && parts[1] == "media" && r.Method == http.MethodPost:
		s.create(w, r)
	case len(parts) == 2 && parts[1] == "media":
		s.mu.Lock()
		data := []map[string]string{}
		if n := len(s.Published); n > 0 {
			data = append(data, map[string]string{"id": "media-" + s.Published[n-1], "permalink": permalink(s.Published[n-1])})
		}
		s.mu.Unlock()
		answer(w, map[string]any{"data": data})
	case len(parts) == 2 && parts[1] == "media_publish":
		s.publish(w, r)
	case len(parts) == 1 && strings.HasPrefix(parts[0], "media-"):
		answer(w, map[string]any{"id": parts[0], "permalink": permalink(strings.TrimPrefix(parts[0], "media-"))})
	case len(parts) == 1:
		s.status(w, parts[0])
	default:
		http.NotFound(w, r)
	}
}

func permalink(container string) string { return "https://www.instagram.com/p/" + container + "/" }

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	if code := s.failure("media"); code != 0 {
		refuse(w, code)
		return
	}
	c := &Container{
		ImageURL: r.Form.Get("image_url"), Caption: r.Form.Get("caption"), AltText: r.Form.Get("alt_text"),
		Item: r.Form.Get("is_carousel_item") == "true", Status: "IN_PROGRESS",
		Location: r.Form.Get("location_id"), AIGenerated: r.Form.Get("is_ai_generated") == "true",
		MediaType: r.Form.Get("media_type"), VideoURL: r.Form.Get("video_url"),
		ShareToFeed: r.Form.Get("share_to_feed") == "true",
	}
	for field, into := range map[string]any{"user_tags": &c.People, "collaborators": &c.Collaborators} {
		if raw := r.Form.Get(field); raw != "" && json.Unmarshal([]byte(raw), into) != nil {
			invalid(w, "Invalid parameter: "+field)
			return
		}
	}
	if c.Location != "" && strings.Trim(c.Location, "0123456789") != "" {
		invalid(w, "Invalid location ID")
		return
	}
	switch {
	case c.MediaType == "CAROUSEL":
		c.Children = strings.Split(r.Form.Get("children"), ",")
	case c.MediaType == "REELS" && c.VideoURL == "":
		invalid(w, "The parameter video_url is required")
		return
	case c.VideoURL != "":
		if !s.fetchVideo(c.VideoURL) {
			c.Status = "ERROR"
		}
	default:
		// A story's picture is taken in any shape, and shown on a background; a post's only
		// within 4:5 and 1.91:1.
		if c.Width, c.Height = s.fetch(c.ImageURL, c.MediaType == "STORIES"); c.Width == 0 {
			c.Status = "ERROR"
		}
	}
	s.mu.Lock()
	s.next++
	c.ID = fmt.Sprintf("1790%011d", s.next)
	s.Containers[c.ID] = c
	s.mu.Unlock()
	answer(w, map[string]string{"id": c.ID})
}

// from is where a picture or a video is fetched from: its address, or the same on PicturesFrom.
func (s *Server) from(u string) string {
	if s.PicturesFrom != "" {
		if parsed, err := url.Parse(u); err == nil {
			u = strings.TrimSuffix(s.PicturesFrom, "/") + parsed.RequestURI()
		}
	}
	return u
}

// fetchVideo gets a video as Instagram does, and says whether it is an MP4 or a QuickTime file:
// one that begins with an ftyp box.
func (s *Server) fetchVideo(u string) bool {
	u = s.from(u)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(u)
	ok := false
	if err == nil {
		head := make([]byte, 8)
		_, rerr := io.ReadFull(resp.Body, head)
		ok = resp.StatusCode == http.StatusOK && rerr == nil && string(head[4:8]) == "ftyp"
		resp.Body.Close()
	}
	if !ok {
		s.mu.Lock()
		s.FetchErrors = append(s.FetchErrors, u)
		s.mu.Unlock()
	}
	return ok
}

// fetch gets a picture as Instagram does, and says its size, 0 by 0 for anything but a JPEG
// Instagram would take the shape of, any shape for a story's.
func (s *Server) fetch(u string, anyShape bool) (int, int) {
	u = s.from(u)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(u)
	var cfg image.Config
	if err == nil {
		if resp.StatusCode == http.StatusOK {
			cfg, err = jpeg.DecodeConfig(resp.Body)
		}
		resp.Body.Close()
	}
	r := float64(cfg.Width) / float64(max(cfg.Height, 1))
	if err != nil || cfg.Width == 0 || (!anyShape && (r < 0.795 || r > 1.915)) {
		s.mu.Lock()
		s.FetchErrors = append(s.FetchErrors, u)
		s.mu.Unlock()
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

func (s *Server) status(w http.ResponseWriter, id string) {
	if code := s.failure("status"); code != 0 {
		refuse(w, code)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.Containers[id]
	if c == nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
			"message": "Unsupported get request.", "type": "GraphMethodException", "code": 100,
		}})
		return
	}
	if c.Status == "IN_PROGRESS" {
		s.polls[id]++
		if s.polls[id] > s.Pending {
			c.Status = "FINISHED"
		}
	}
	detail := ""
	if c.Status == "ERROR" {
		detail = "Error: Media download has failed. The media URI doesn't meet our requirements."
	}
	answer(w, map[string]string{"id": id, "status_code": c.Status, "status": detail})
}

func (s *Server) publish(w http.ResponseWriter, r *http.Request) {
	if code := s.failure("media_publish"); code != 0 {
		refuse(w, code)
		return
	}
	id := r.Form.Get("creation_id")
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.Containers[id]
	if c == nil || c.Status != "FINISHED" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
			"message": "Media ID is not available", "type": "OAuthException", "code": 9007, "error_subcode": 2207027,
		}})
		return
	}
	c.Status = "PUBLISHED"
	s.Published = append(s.Published, id)
	answer(w, map[string]string{"id": "media-" + id})
}

// Container is one container, by id.
func (s *Server) Container(id string) Container {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.Containers[id]; c != nil {
		return *c
	}
	return Container{}
}

// PublishedCount is how many posts went out.
func (s *Server) PublishedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.Published)
}

// Kill makes Instagram refuse a token from now on.
func (s *Server) Kill(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Dead[token] = true
}

// profilePicture is an account's picture: a square of a colour its id picks. Failures["picture"]
// answers 403 instead, as Instagram's CDN does to an address whose signature has run out.
func (s *Server) profilePicture(w http.ResponseWriter, r *http.Request) {
	if s.failure("picture") != 0 {
		http.Error(w, "URL signature expired", http.StatusForbidden)
		return
	}
	h := fnv.New32a()
	h.Write([]byte(r.PathValue("name")))
	sum := h.Sum32()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(sum), byte(sum>>8), byte(sum>>16), 255
	}
	w.Header().Set("Content-Type", "image/jpeg")
	jpeg.Encode(w, img, nil)
}
