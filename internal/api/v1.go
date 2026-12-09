package api

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"publicio/internal/app"
	"publicio/internal/ids"
	"publicio/internal/instagram"
	"publicio/internal/media"
	"publicio/internal/store"
)

// /api/v1 is the API for scripts and agents: JSON:API 1.1, described by openapi.json. It is the
// interface's accounts, pictures and posts in another shape, taken with an API token or the
// browser's session; each of its routes says whether a read token may take it.

type v1Route struct {
	Method, Path string
	// Write is whether it changes anything: a read token is refused it.
	Write bool
	// Body is whether it takes a body of its own rather than a JSON:API document: a picture.
	Body   bool
	handle http.HandlerFunc
}

func (s *Server) v1Routes() []v1Route {
	return []v1Route{
		{"GET", "/api/v1/platforms", false, false, s.v1Platforms},
		{"GET", "/api/v1/accounts", false, false, s.v1Accounts},
		{"GET", "/api/v1/accounts/{id}", false, false, s.v1Account},
		{"POST", "/api/v1/media", true, true, s.v1Upload},
		{"GET", "/api/v1/media/{id}", false, false, s.v1Media},
		{"GET", "/api/v1/posts", false, false, s.v1Posts},
		{"POST", "/api/v1/posts", true, false, s.v1CreatePost},
		{"GET", "/api/v1/posts/{id}", false, false, s.v1Post},
		{"PATCH", "/api/v1/posts/{id}", true, false, s.v1UpdatePost},
		{"DELETE", "/api/v1/posts/{id}", true, false, s.v1DeletePost},
		{"POST", "/api/v1/posts/{id}/check", true, false, s.v1CheckPost},
	}
}

func (s *Server) handleV1() {
	for _, rt := range s.v1Routes() {
		s.mux.Handle(rt.Method+" "+rt.Path, s.v1(rt))
	}
	// What /api/v1 is, for whoever is about to ask for a token to use it.
	s.mux.HandleFunc("GET /api/v1/openapi.json", s.openAPI)
	s.mux.HandleFunc("/api/v1/", func(w http.ResponseWriter, r *http.Request) {
		refuseDoc(w, http.StatusNotFound, CodeNotFound, "There is no such endpoint. /api/v1/openapi.json lists them all.")
	})
}

// v1 admits a request that carries a working API token or a live session, in JSON:API's media
// type, and a write only from a token that may write.
func (s *Server) v1(rt v1Route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch status, why := mediaRefusal(r, rt.Body); status {
		case http.StatusUnsupportedMediaType:
			refuseDoc(w, status, CodeUnsupportedMediaType, why)
			return
		case http.StatusNotAcceptable:
			refuseDoc(w, status, CodeNotAcceptable, why)
			return
		}
		r, ok := s.v1Caller(w, r)
		if !ok {
			return
		}
		if rt.Write && callerOf(r).scope() != app.ScopeWrite {
			refuseDoc(w, http.StatusForbidden, CodeForbidden, "This token can read, and this changes something. It takes a token that can read and write.")
			return
		}
		rt.handle(w, r)
	})
}

// v1Caller is who a request to /api/v1 is: a token's user, or a session's.
func (s *Server) v1Caller(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		r, ok, err := s.signedIn(w, r)
		if err != nil {
			s.failDoc(w, r, err)
			return r, false
		}
		if !ok {
			refuseDoc(w, http.StatusUnauthorized, CodeUnauthenticated,
				"Send an API token, as Authorization: Bearer pio_…. Settings in the interface issues them.")
		}
		return r, ok
	}
	text, bearer := strings.CutPrefix(auth, "Bearer ")
	tok, ok, err := s.store.VerifyToken(r.Context(), strings.TrimSpace(text))
	if err != nil {
		s.failDoc(w, r, err)
		return r, false
	}
	if !bearer || !ok {
		ip := s.clientIP(r)
		// A line per refused token, as for a wrong password. Never the token.
		s.log.Warn("token refused", "ip", ip)
		if !s.loginIP.allow(ip) {
			refuseDoc(w, http.StatusTooManyRequests, CodeRateLimited, "Too many refused tokens from here. Wait a minute.")
			return r, false
		}
		refuseDoc(w, http.StatusUnauthorized, CodeUnauthenticated,
			"That token is not one this server issued, or it was revoked, or it has expired.")
		return r, false
	}
	u, err := s.store.User(r.Context(), tok.UserID)
	if err != nil {
		s.failDoc(w, r, err)
		return r, false
	}
	return s.with(w, r, caller{user: u, token: &tok}), true
}

// self is a link to a resource under /api/v1.
func self(segments ...string) *links {
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return &links{Self: "/api/v1/" + strings.Join(segments, "/")}
}

// typed checks a request's resource type, which JSON:API answers with 409 when it is not this
// endpoint's.
func typed(w http.ResponseWriter, got, want string) bool {
	if got != want {
		refuseDoc(w, http.StatusConflict, CodeConflict, "This endpoint takes resources of type "+want+".")
		return false
	}
	return true
}

func v1ID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		refuseDoc(w, http.StatusBadRequest, CodeInvalid, "An id is a number.")
		return 0, false
	}
	return id, true
}

// Platforms.

func (s *Server) v1Platforms(w http.ResponseWriter, r *http.Request) {
	writeDoc(w, http.StatusOK, document{Data: []resource{{
		Type: "platforms", ID: store.PlatformInstagram,
		Attributes: map[string]any{
			"name":       "Instagram",
			"configured": s.ig.Configured(),
			"kinds":      instagram.Kinds,
			"limits":     instagram.KindLimits,
		},
		Links: self("platforms", store.PlatformInstagram),
	}}, Links: &links{Self: "/api/v1/platforms"}})
}

// Accounts.

func (s *Server) accountResource(a store.Account, person func(int64) map[string]any) resource {
	return resource{
		Type: "accounts", ID: strconv.FormatInt(a.ID, 10),
		Attributes: map[string]any{
			"platform":     a.Platform,
			"username":     a.Username,
			"name":         a.Name,
			"picture":      s.pictureURL(a),
			"state":        a.State(s.store.Now()),
			"problem":      a.Problem,
			"tokenExpires": unixOr0(a.TokenExpiresAt),
			"connected":    unixOr0(a.ConnectedAt),
			"connectedBy":  person(a.UserID),
		},
		Links: self("accounts", strconv.FormatInt(a.ID, 10)),
	}
}

func (s *Server) v1Accounts(w http.ResponseWriter, r *http.Request) {
	l, err := s.lookups(r.Context(), me(r))
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	list, err := s.store.AccountsOf(r.Context(), me(r))
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	data := make([]resource, len(list))
	for i, a := range list {
		data[i] = s.accountResource(a, l.person)
	}
	writeDoc(w, http.StatusOK, document{Data: data, Links: &links{Self: "/api/v1/accounts"}})
}

func (s *Server) v1Account(w http.ResponseWriter, r *http.Request) {
	id, ok := v1ID(w, r)
	if !ok {
		return
	}
	a, err := s.store.AccountOf(r.Context(), me(r), id)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	counts, err := s.store.PostCounts(r.Context(), id)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	person, err := s.people(r.Context())
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	writeDoc(w, http.StatusOK, document{Data: s.accountResource(a, person), Meta: map[string]any{"posts": counts}})
}

// Pictures.

func (s *Server) mediaResource(m store.Media) resource {
	attrs := s.mediaOut(m)
	delete(attrs, "id")
	return resource{Type: "media", ID: m.ID, Attributes: attrs, Links: self("media", m.ID)}
}

// v1Upload takes a picture as itself, which JSON:API has no document for, and answers with one.
func (s *Server) v1Upload(w http.ResponseWriter, r *http.Request) {
	m, err := s.takePicture(w, r)
	switch {
	case errors.Is(err, errNotPicture):
		refuseDoc(w, http.StatusUnsupportedMediaType, CodeUnsupportedMediaType, err.Error())
	case errors.Is(err, errTooLarge), errors.Is(err, media.ErrVideoTooLarge):
		refuseDoc(w, http.StatusRequestEntityTooLarge, CodeBodyTooLarge, err.Error())
	case err != nil:
		s.failDoc(w, r, err)
	default:
		res := s.mediaResource(m)
		w.Header().Set("Location", res.Links.Self)
		writeDoc(w, http.StatusCreated, document{Data: res})
	}
}

func (s *Server) v1Media(w http.ResponseWriter, r *http.Request) {
	m, err := s.mediaOf(r, r.PathValue("id"))
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	writeDoc(w, http.StatusOK, document{Data: s.mediaResource(m)})
}

// Posts.

// postPicture is a picture as a post has it: the picture, and its description and the people
// tagged on it there.
type postPicture struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	Alt        string          `json:"alt"`
	People     []store.UserTag `json:"people"`
	URL        string          `json:"url"`
	Width      int             `json:"width"`
	Height     int             `json:"height"`
	DurationMs int64           `json:"durationMs"`
}

func (s *Server) postResource(p store.Post, l lookups) resource {
	pics := make([]postPicture, len(p.Media))
	for i, m := range p.Media {
		pics[i] = postPicture{
			ID: m.ID, Kind: m.Kind, Alt: m.AltText, People: m.People, URL: s.mediaOut(m.Media)["url"].(string),
			Width: m.Width, Height: m.Height, DurationMs: m.DurationMs,
		}
	}
	id := p.ID
	return resource{
		Type: "posts", ID: id,
		Attributes: map[string]any{
			"kind":          p.Kind,
			"caption":       p.Caption,
			"status":        p.Status,
			"publishAt":     unixOr0(p.PublishAt),
			"retryAt":       unixOr0(p.RetryAt),
			"attempts":      p.Attempts,
			"author":        l.person(p.AuthorID),
			"created":       p.CreatedAt.Unix(),
			"updated":       p.UpdatedAt.Unix(),
			"published":     unixOr0(p.PublishedAt),
			"permalink":     p.Permalink,
			"error":         p.Error,
			"media":         pics,
			"tags":          p.Tags,
			"collaborators": p.Collaborators,
			"location":      p.Location,
			"aiGenerated":   p.AIGenerated,
			"version":       p.Version,
			"problems":      s.standing(p, l.accounts[p.AccountID]),
		},
		Relationships: map[string]relationship{
			"account": {Data: &identifier{Type: "accounts", ID: strconv.FormatInt(p.AccountID, 10)}},
		},
		Links: self("posts", id),
	}
}

func (s *Server) v1Posts(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q, err := postQuery(v.Get("filter[status]"), v.Get("filter[account]"), v.Get("filter[tag]"), v.Get("page[size]"), v.Get("page[offset]"))
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	q.UserID = me(r)
	posts, total, err := s.store.Posts(r.Context(), q)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	totals, err := s.store.PostTotals(r.Context(), q)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	l, err := s.lookups(r.Context(), me(r))
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	data := make([]resource, len(posts))
	for i, p := range posts {
		data[i] = s.postResource(p, l)
	}
	page := &links{Self: r.URL.RequestURI()}
	if q.Offset+len(posts) < total {
		next := r.URL.Query()
		next.Set("page[offset]", strconv.Itoa(q.Offset+len(posts)))
		page.Next = r.URL.Path + "?" + next.Encode()
	}
	writeDoc(w, http.StatusOK, document{Data: data, Links: page, Meta: map[string]any{"total": total, "totals": totals}})
}

func (s *Server) v1Post(w http.ResponseWriter, r *http.Request) {
	id, err := postID(r)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	s.v1Answer(w, r, id, http.StatusOK)
}

func (s *Server) v1Answer(w http.ResponseWriter, r *http.Request, id string, status int) {
	p, err := s.store.PostOf(r.Context(), me(r), id)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	l, err := s.lookups(r.Context(), me(r))
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	res := s.postResource(p, l)
	if status == http.StatusCreated {
		w.Header().Set("Location", res.Links.Self)
	}
	writeDoc(w, status, document{Data: res})
}

// postDoc is a post as a document writes it. Every attribute is optional: one left out of a
// PATCH stays as it is, and one left out of a POST is its default.
type postDoc struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Attributes struct {
		Kind          *string     `json:"kind"`
		Caption       *string     `json:"caption"`
		Status        *string     `json:"status"`
		PublishAt     *int64      `json:"publishAt"`
		Media         *[]mediaRef `json:"media"`
		Tags          *[]string   `json:"tags"`
		Collaborators *[]string   `json:"collaborators"`
		Location      *string     `json:"location"`
		AIGenerated   *bool       `json:"aiGenerated"`
	} `json:"attributes"`
	Relationships struct {
		Account *relationship `json:"account"`
	} `json:"relationships"`
}

// over lays what a document says onto a post as it was, or as a new one starts.
func (d postDoc) over(in store.PostInput) (store.PostInput, error) {
	a := d.Attributes
	if rel := d.Relationships.Account; rel != nil {
		if rel.Data == nil || rel.Data.Type != "accounts" {
			return in, store.Invalid("A post's account is a resource of type accounts.")
		}
		id, err := strconv.ParseInt(rel.Data.ID, 10, 64)
		if err != nil {
			return in, store.Invalid("An account's id is a number.")
		}
		in.AccountID = id
	}
	if a.Kind != nil {
		in.Kind = *a.Kind
	}
	if a.Caption != nil {
		in.Caption = *a.Caption
	}
	if a.Status != nil {
		in.Status = *a.Status
	}
	if a.PublishAt != nil {
		in.PublishAt = fromUnix(*a.PublishAt)
	}
	if a.Media != nil {
		in.Media = refs(*a.Media)
	}
	if a.Tags != nil {
		in.Tags = *a.Tags
	}
	if a.Collaborators != nil {
		in.Collaborators = *a.Collaborators
	}
	if a.Location != nil {
		in.Location = *a.Location
	}
	if a.AIGenerated != nil {
		in.AIGenerated = *a.AIGenerated
	}
	return in, nil
}

// onlyTags is whether a document changes a post's tags and nothing else, which any post takes.
func (d postDoc) onlyTags() bool {
	a := d.Attributes
	return a.Tags != nil && a.Kind == nil && a.Caption == nil && a.Status == nil && a.PublishAt == nil &&
		a.Media == nil && a.Collaborators == nil && a.Location == nil && a.AIGenerated == nil &&
		d.Relationships.Account == nil
}

func (s *Server) v1CreatePost(w http.ResponseWriter, r *http.Request) {
	var req in[postDoc]
	if !decodeDoc(w, r, &req) || !typed(w, req.Data.Type, "posts") {
		return
	}
	if req.Data.Relationships.Account == nil {
		refuseDoc(w, http.StatusBadRequest, CodeInvalid, "A post goes to an account: relationships.account, of type accounts.")
		return
	}
	input, err := req.Data.over(store.PostInput{Status: store.StatusDraft})
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	s.v1Save(w, r, "", input)
}

func (s *Server) v1UpdatePost(w http.ResponseWriter, r *http.Request) {
	id, err := postID(r)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	var req in[postDoc]
	if !decodeDoc(w, r, &req) || !typed(w, req.Data.Type, "posts") {
		return
	}
	if named, err := ids.Normalize(req.Data.ID); err != nil || named != id {
		refuseDoc(w, http.StatusConflict, CodeConflict, "The resource's id is "+id+", as its address says.")
		return
	}
	if req.Data.onlyTags() {
		if err := s.tag(r, id, *req.Data.Attributes.Tags); err != nil {
			s.failDoc(w, r, err)
			return
		}
		s.v1Answer(w, r, id, http.StatusOK)
		return
	}
	p, err := s.store.PostOf(r.Context(), me(r), id)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	was := store.PostInput{
		AccountID: p.AccountID, Kind: p.Kind, Caption: p.Caption, Status: p.Status, PublishAt: p.PublishAt,
		Tags: p.Tags, Collaborators: p.Collaborators, Location: p.Location, AIGenerated: p.AIGenerated,
		// What was read just now: a change made between the read and the write is not undone.
		Version: p.Version,
	}
	for _, m := range p.Media {
		was.Media = append(was.Media, store.MediaRef{ID: m.ID, AltText: m.AltText, People: m.People})
	}
	input, err := req.Data.over(was)
	if err == nil && input.Status == store.StatusFailed {
		err = store.Invalid("A failed post is changed into a draft or queued again: send attributes.status.")
	}
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	s.v1Save(w, r, id, input)
}

func (s *Server) v1Save(w http.ResponseWriter, r *http.Request, id string, input store.PostInput) {
	p, list, err := s.savePost(r.Context(), id, callerOf(r).user.ID, input)
	switch {
	case err != nil:
		s.failDoc(w, r, err)
	case len(list) > 0:
		refuseDoc(w, http.StatusUnprocessableEntity, CodeNotPublishable, list...)
	case id == "":
		s.v1Answer(w, r, p.ID, http.StatusCreated)
	default:
		s.v1Answer(w, r, p.ID, http.StatusOK)
	}
}

// v1CheckPost has Instagram make a post as it is kept, and leave it unpublished: whether Instagram
// takes it, before it is queued. A write, though nothing here changes: Instagram is asked as the
// account.
func (s *Server) v1CheckPost(w http.ResponseWriter, r *http.Request) {
	id, err := postID(r)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	p, err := s.store.PostOf(r.Context(), me(r), id)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	a, err := s.store.Account(r.Context(), p.AccountID)
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeDoc(w, http.StatusOK, document{Meta: checkOut(s.queue.CheckPost(r.Context(), a, p, callerOf(r).user.ID))})
}

func (s *Server) v1DeletePost(w http.ResponseWriter, r *http.Request) {
	id, err := postID(r)
	if err == nil {
		err = s.removePost(r, id)
	}
	if err != nil {
		s.failDoc(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
