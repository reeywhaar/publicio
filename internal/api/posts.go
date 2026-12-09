package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"publicio/internal/ids"
	"publicio/internal/instagram"
	"publicio/internal/media"
	"publicio/internal/publish"
	"publicio/internal/store"
)

// The interface's routes for pictures and posts: the same as /api/v1's, in the interface's
// shape, and taken with its session only.

// mediaOut is a picture as the API says it: where it is, and its size.
func (s *Server) mediaOut(m store.Media) map[string]any {
	return map[string]any{
		"id":         m.ID,
		"kind":       m.Kind,
		"durationMs": m.DurationMs,
		"url":        publish.MediaURL(s.base(), m.File()),
		"width":      m.Width,
		"height":     m.Height,
		"bytes":      m.Bytes,
		"created":    m.CreatedAt.Unix(),
	}
}

var (
	errNotPicture = errors.New("Send the picture or video itself as the body, with its type as the Content-Type: " +
		"image/jpeg, image/png, image/webp, image/gif, video/mp4 or video/quicktime.")
	errTooLarge = errors.New("A picture is at most 40 MB.")
)

// takePicture keeps a picture or a video sent as itself, its type the Content-Type: a picture as
// a JPEG, a video as it came.
func (s *Server) takePicture(w http.ResponseWriter, r *http.Request) (store.Media, error) {
	ct, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	ct = strings.ToLower(strings.TrimSpace(ct))
	var (
		m   store.Media
		err error
	)
	switch {
	case strings.HasPrefix(ct, "image/"):
		m, err = s.media.Add(r.Context(), callerOf(r).user.ID, http.MaxBytesReader(w, r.Body, media.UploadMax+1))
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			return store.Media{}, errTooLarge
		}
	case slices.Contains(media.VideoTypes, ct):
		m, err = s.media.AddVideo(r.Context(), callerOf(r).user.ID, http.MaxBytesReader(w, r.Body, media.VideoMax+1))
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			return store.Media{}, media.ErrVideoTooLarge
		}
	default:
		return store.Media{}, errNotPicture
	}
	if err == nil {
		s.log.Info("media uploaded", "media", m.ID, "kind", m.Kind, "width", m.Width, "height", m.Height,
			"bytes", m.Bytes, "user", callerOf(r).user.ID)
	}
	return m, err
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	m, err := s.takePicture(w, r)
	switch {
	case errors.Is(err, errNotPicture):
		refuse(w, http.StatusUnsupportedMediaType, CodeUnsupportedMediaType, err.Error())
	case errors.Is(err, errTooLarge), errors.Is(err, media.ErrVideoTooLarge):
		refuse(w, http.StatusRequestEntityTooLarge, CodeBodyTooLarge, err.Error())
	case err != nil:
		s.fail(w, r, err)
	default:
		writeJSON(w, http.StatusCreated, map[string]any{"media": s.mediaOut(m)})
	}
}

// me is whose request it is: whose accounts, posts and pictures it reaches, and no one else's.
func me(r *http.Request) int64 { return callerOf(r).user.ID }

// mediaOf is one of the caller's pictures, or ErrNotFound for one that is somebody else's.
func (s *Server) mediaOf(r *http.Request, id string) (store.Media, error) {
	m, err := s.store.GetMedia(r.Context(), id)
	if err == nil && m.UserID != me(r) {
		return store.Media{}, store.NotFound("There is no picture %s.", id)
	}
	return m, err
}

func (s *Server) getMedia(w http.ResponseWriter, r *http.Request) {
	m, err := s.mediaOf(r, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"media": s.mediaOut(m)})
}

// serveMedia is a picture, to anybody with its address: Instagram fetches it without signing in.
func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	s.media.ServeFile(w, r, r.PathValue("file"))
}

// lookups are what a post or an account names, read once for a whole answer: every account by
// id, and every user's username.
type lookups struct {
	accounts map[int64]store.Account
	person   func(int64) map[string]any
}

func (s *Server) lookups(ctx context.Context, userID int64) (lookups, error) {
	list, err := s.store.AccountsOf(ctx, userID)
	if err != nil {
		return lookups{}, err
	}
	l := lookups{accounts: make(map[int64]store.Account, len(list))}
	for _, a := range list {
		l.accounts[a.ID] = a
	}
	l.person, err = s.people(ctx)
	return l, err
}

// postOut is a post as the interface says it, with what keeps it from being published.
func (s *Server) postOut(p store.Post, l lookups) map[string]any {
	a := l.accounts[p.AccountID]
	pics := make([]map[string]any, len(p.Media))
	for i, m := range p.Media {
		out := s.mediaOut(m.Media)
		out["alt"] = m.AltText
		out["people"] = m.People
		pics[i] = out
	}
	return map[string]any{
		"id": p.ID,
		"account": map[string]any{
			"id": a.ID, "platform": a.Platform, "username": a.Username, "picture": s.pictureURL(a),
			"state": a.State(s.store.Now()),
		},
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
		"problems":      s.standing(p, a),
	}
}

// standing is what keeps a post from being published now, none for one that is out or going.
func (s *Server) standing(p store.Post, a store.Account) []string {
	if p.Status == store.StatusPublished || p.Status == store.StatusPublishing {
		return []string{}
	}
	return problems(a, p, s.store.Now())
}

// problems is everything that keeps a post from being published: its account, and what its
// platform takes.
func problems(a store.Account, p store.Post, now time.Time) []string {
	out := []string{}
	if st := a.State(now); st != store.AccountConnected {
		out = append(out, "@"+a.Username+" needs connecting again under Accounts.")
	}
	if a.Platform == store.PlatformInstagram {
		pics := make([]instagram.Picture, len(p.Media))
		for i, m := range p.Media {
			pics[i] = instagram.Picture{
				Width: m.Width, Height: m.Height, AltText: m.AltText, Video: m.IsVideo(), DurationMs: m.DurationMs, Bytes: m.Bytes,
			}
			for _, t := range m.People {
				pics[i].People = append(pics[i].People, t.Username)
			}
		}
		out = append(out, instagram.Check(p.Kind, pics, instagram.Extras{
			Caption: p.Caption, Location: p.Location, Collaborators: p.Collaborators, AIGenerated: p.AIGenerated,
		})...)
	}
	return out
}

// postQuery is which posts to list: statuses separated by commas, an account, a tag, and a page.
func postQuery(status, account, tag, limit, offset string) (store.PostQuery, error) {
	q := store.PostQuery{Tag: tag, Limit: 50}
	if status != "" {
		for _, st := range strings.Split(status, ",") {
			if !slices.Contains(store.Statuses, st) {
				return q, store.Invalid("A status is draft, queued, publishing, published or failed.")
			}
			q.Statuses = append(q.Statuses, st)
		}
	}
	for _, v := range []struct {
		raw   string
		into  *int
		least int
	}{{limit, &q.Limit, 1}, {offset, &q.Offset, 0}} {
		if v.raw == "" {
			continue
		}
		n, err := strconv.Atoi(v.raw)
		if err != nil || n < v.least || (v.into == &q.Limit && n > 200) {
			return q, store.Invalid("A page is 1 to 200 posts, from an offset of 0 or more.")
		}
		*v.into = n
	}
	if account != "" {
		id, err := strconv.ParseInt(account, 10, 64)
		if err != nil {
			return q, store.Invalid("An account is its id, a number.")
		}
		q.AccountID = id
	}
	return q, nil
}

func (s *Server) listPosts(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q, err := postQuery(v.Get("status"), v.Get("account"), v.Get("tag"), v.Get("limit"), v.Get("offset"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q.UserID = me(r)
	posts, total, err := s.store.Posts(r.Context(), q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	totals, err := s.store.PostTotals(r.Context(), q)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	l, err := s.lookups(r.Context(), me(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(posts))
	for i, p := range posts {
		out[i] = s.postOut(p, l)
	}
	writeJSON(w, http.StatusOK, map[string]any{"posts": out, "total": total, "totals": totals})
}

// postID is the {id} of a post's route, read as somebody may have typed it, or a refusal saying
// it is not one.
func postID(r *http.Request) (string, error) {
	id, err := ids.Normalize(r.PathValue("id"))
	if err != nil {
		return "", store.Invalid("%s.", sentenceCase(err.Error()))
	}
	return id, nil
}

func sentenceCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (s *Server) getPost(w http.ResponseWriter, r *http.Request) {
	id, err := postID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.answerPost(w, r, id, http.StatusOK)
}

func (s *Server) answerPost(w http.ResponseWriter, r *http.Request, id string, status int) {
	p, err := s.store.PostOf(r.Context(), me(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	l, err := s.lookups(r.Context(), me(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, status, map[string]any{"post": s.postOut(p, l)})
}

// postBody is a post as the interface writes it, whole.
type postBody struct {
	Account       int64      `json:"account"`
	Kind          string     `json:"kind"`
	Caption       string     `json:"caption"`
	Status        string     `json:"status"`
	PublishAt     int64      `json:"publishAt"`
	Media         []mediaRef `json:"media"`
	Tags          []string   `json:"tags"`
	Collaborators []string   `json:"collaborators"`
	Location      string     `json:"location"`
	AIGenerated   bool       `json:"aiGenerated"`
	// Version is the post's as it was opened, for a write over a change made since to be refused;
	// 0 or none writes whatever it is.
	Version int `json:"version"`
}

func (b postBody) input() store.PostInput {
	return store.PostInput{
		AccountID: b.Account, Kind: b.Kind, Caption: b.Caption, Status: b.Status,
		PublishAt: fromUnix(b.PublishAt), Media: refs(b.Media), Tags: b.Tags,
		Collaborators: b.Collaborators, Location: b.Location, AIGenerated: b.AIGenerated, Version: b.Version,
	}
}

// mediaRef is a picture as a post is written with it: its description, and the people tagged on
// it at points from 0 to 1 across and down the picture as it was uploaded.
type mediaRef struct {
	ID     string          `json:"id"`
	Alt    string          `json:"alt"`
	People []store.UserTag `json:"people"`
}

func refs(list []mediaRef) []store.MediaRef {
	out := make([]store.MediaRef, len(list))
	for i, m := range list {
		out[i] = store.MediaRef{ID: m.ID, AltText: m.Alt, People: m.People}
	}
	return out
}

// fromUnix is a moment as the API sends it, zero for 0.
func fromUnix(sec int64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

// savePost writes a post, a new one when id is "", and wakes the queue for one due now. One that
// is queued is checked as its platform would check it, now rather than at its time, when a
// refusal reaches nobody until the mail does; what stands in the way is said, and nothing written.
func (s *Server) savePost(ctx context.Context, id string, author int64, in store.PostInput) (store.Post, []string, error) {
	// A post's kind is chosen when it is made: one written again without a kind keeps its own,
	// and one written as another kind is refused before what it holds is checked as that kind.
	if id != "" {
		was, err := s.store.PostOf(ctx, author, id)
		if err != nil {
			return store.Post{}, nil, err
		}
		if in.Kind == "" {
			in.Kind = was.Kind
		}
		if in.Kind != was.Kind {
			return store.Post{}, nil, store.Invalid("A %s can't be changed to a %s. Make a new one.", was.Kind, in.Kind)
		}
	}
	if in.Kind == "" {
		in.Kind = instagram.KindPost
	}
	in.Location = instagram.LocationID(in.Location)
	if in.Status == store.StatusQueued {
		a, p, err := s.unsaved(ctx, author, in)
		if err != nil {
			return store.Post{}, nil, err
		}
		if list := problems(a, p, s.store.Now()); len(list) > 0 {
			return store.Post{}, list, nil
		}
	}
	var (
		p   store.Post
		err error
	)
	if id == "" {
		p, err = s.store.CreatePost(ctx, author, in)
	} else {
		p, err = s.store.UpdatePost(ctx, author, id, in)
	}
	if err != nil {
		return store.Post{}, nil, err
	}
	s.log.Info("post written", "post", p.ID, "status", p.Status, "user", author)
	if p.Status == store.StatusQueued && !p.PublishAt.After(s.store.Now()) {
		s.queue.Wake()
	}
	return p, nil, nil
}

// unsaved is a post as it would be once written, and its account: for saying what keeps it from
// being published, and checking it with Instagram, before it is kept, or without its being.
func (s *Server) unsaved(ctx context.Context, userID int64, in store.PostInput) (store.Account, store.Post, error) {
	if in.Kind == "" {
		in.Kind = instagram.KindPost
	}
	in.Location = instagram.LocationID(in.Location)
	in, err := store.Tidy(in)
	if err != nil {
		return store.Account{}, store.Post{}, err
	}
	a, err := s.store.AccountOf(ctx, userID, in.AccountID)
	if errors.Is(err, store.ErrNotFound) {
		return store.Account{}, store.Post{}, store.Invalid("There is no account %d.", in.AccountID)
	}
	if err != nil {
		return store.Account{}, store.Post{}, err
	}
	p := store.Post{
		AccountID: a.ID, Kind: in.Kind, Caption: in.Caption, Tags: in.Tags,
		Collaborators: in.Collaborators, Location: in.Location, AIGenerated: in.AIGenerated,
	}
	for _, ref := range in.Media {
		m, err := s.store.GetMedia(ctx, ref.ID)
		if err != nil || m.UserID != userID {
			return store.Account{}, store.Post{}, store.Invalid("There is no picture %s; upload it first.", ref.ID)
		}
		p.Media = append(p.Media, store.PostMedia{Media: m, AltText: ref.AltText, People: ref.People})
	}
	return a, p, nil
}

// checkDraft has Instagram make a post as the interface has it now, saved or not, and leave it
// unpublished: whether Instagram takes it, pictures, people, location and all.
func (s *Server) checkDraft(w http.ResponseWriter, r *http.Request) {
	var req postBody
	if !decode(w, r, &req) {
		return
	}
	a, p, err := s.unsaved(r.Context(), me(r), req.input())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, checkOut(s.queue.CheckPost(r.Context(), a, p, callerOf(r).user.ID)))
}

// checkOut is a check as the API says it.
func checkOut(c publish.Check) map[string]any {
	steps := make([]map[string]any, len(c.Steps))
	for i, st := range c.Steps {
		steps[i] = map[string]any{"name": st.Name, "ok": st.OK, "said": st.Said}
	}
	return map[string]any{"ok": c.OK, "steps": steps}
}

func (s *Server) createPost(w http.ResponseWriter, r *http.Request) { s.writePost(w, r, "") }

func (s *Server) updatePost(w http.ResponseWriter, r *http.Request) {
	id, err := postID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writePost(w, r, id)
}

func (s *Server) writePost(w http.ResponseWriter, r *http.Request, id string) {
	var req postBody
	if !decode(w, r, &req) {
		return
	}
	p, list, err := s.savePost(r.Context(), id, callerOf(r).user.ID, req.input())
	switch {
	case err != nil:
		s.fail(w, r, err)
	case len(list) > 0:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{
			Code: CodeNotPublishable, Message: strings.Join(list, " "), Problems: list,
		})
	case id == "":
		s.answerPost(w, r, p.ID, http.StatusCreated)
	default:
		s.answerPost(w, r, p.ID, http.StatusOK)
	}
}

// putTags rewrites a post's tags and nothing else, whatever its status: one published is tied to
// what is written after it.
func (s *Server) putTags(w http.ResponseWriter, r *http.Request) {
	id, err := postID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var req struct {
		Tags []string `json:"tags"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.tag(r, id, req.Tags); err != nil {
		s.fail(w, r, err)
		return
	}
	s.answerPost(w, r, id, http.StatusOK)
}

func (s *Server) tag(r *http.Request, id string, tags []string) error {
	p, err := s.store.SetTags(r.Context(), me(r), id, tags)
	if err == nil {
		s.log.Info("post tagged", "post", p.ID, "tags", len(p.Tags), "user", callerOf(r).user.ID)
	}
	return err
}

func (s *Server) deletePost(w http.ResponseWriter, r *http.Request) {
	id, err := postID(r)
	if err == nil {
		err = s.removePost(r, id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removePost(r *http.Request, id string) error {
	p, err := s.store.DeletePost(r.Context(), me(r), id)
	if err == nil {
		s.log.Info("post deleted", "post", p.ID, "status", p.Status, "user", callerOf(r).user.ID)
	}
	return err
}
