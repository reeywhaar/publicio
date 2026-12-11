package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"publicio/internal/app"
	"publicio/internal/store"
)

// Agent access is a link that shows an agent a token, for a while.
const (
	// AccessLinkFor is how long a link shows its token: long enough to paste it into an agent and
	// for the agent to read it, short enough that the link in a chat's history, a proxy's log or a
	// preview is dead by the time anybody else looks.
	AccessLinkFor = 5 * time.Minute
	// AccessTokenFor is how long the token works, from when the link was made: enough to write
	// and schedule a week of posts, and not enough to be anybody's problem later.
	AccessTokenFor = 30 * time.Minute
)

// accessLink is what an agent access link shows: a temporary token's whole text, until ends.
type accessLink struct {
	text    string
	userID  int64
	tokenID string
	ends    time.Time
}

// tokenOut is a token as the interface lists it: no digest, and when it ends worked out.
func (s *Server) tokenOut(t store.Token) map[string]any {
	ends := t.Ends()
	return map[string]any{
		"id":        t.ID,
		"name":      t.Name,
		"scope":     t.Scope,
		"created":   t.CreatedAt.Unix(),
		"lastUsed":  unixOr0(t.LastUsedAt),
		"expires":   unixOr0(t.ExpiresAt),
		"idle":      int64(t.Idle / time.Second),
		"ends":      unixOr0(ends),
		"expired":   t.Expired(s.store.Now()),
		"temporary": t.Temporary,
	}
}

// unixOr0 is a moment as the API says it: Unix seconds, 0 for none.
func unixOr0(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Tokens(r.Context(), callerOf(r).user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, t := range list {
		out[i] = s.tokenOut(t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

func (s *Server) issueToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Scope     string `json:"scope"`
		ExpiresIn string `json:"expiresIn"`
		IdleFor   string `json:"idleFor"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := callerOf(r).user
	tok, text, err := s.store.IssueToken(r.Context(), u.ID, req.Name, req.Scope, req.ExpiresIn, req.IdleFor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("token issued", "token", tok.Name, "scope", tok.Scope, "user", u.ID, "ip", s.clientIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{"token": s.tokenOut(tok), "secret": text})
}

func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request) {
	u := callerOf(r).user
	tok, err := s.store.RevokeToken(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.mu.Lock()
	for k, l := range s.links {
		if l.tokenID == tok.ID {
			delete(s.links, k)
		}
	}
	s.mu.Unlock()
	s.log.Info("token revoked", "token", tok.Name, "user", u.ID, "ip", s.clientIP(r))
	w.WriteHeader(http.StatusNoContent)
}

// extendBy is how much more time Extend gives an agent: as much again as a link gives.
const extendBy = AccessTokenFor

// extendToken gives an agent's token more time, from wherever somebody watching it work is.
func (s *Server) extendToken(w http.ResponseWriter, r *http.Request) {
	u := callerOf(r).user
	tok, err := s.store.ExtendToken(r.Context(), u.ID, r.PathValue("id"), extendBy)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("token extended", "token", tok.Name, "until", tok.ExpiresAt, "user", u.ID)
	writeJSON(w, http.StatusOK, map[string]any{"token": s.tokenOut(tok)})
}

// agentAccess makes an agent access link. A signed-in browser's only, as a token is: a person
// letting an agent in, and never an agent handing itself another.
func (s *Server) agentAccess(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scope string `json:"scope"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := callerOf(r).user
	tok, text, err := s.store.IssueTemporary(r.Context(), u.ID, req.Scope, AccessTokenFor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	b := make([]byte, 32)
	rand.Read(b)
	code := base64.RawURLEncoding.EncodeToString(b)
	ends := s.store.Now().Add(AccessLinkFor)

	s.mu.Lock()
	now := s.store.Now()
	for k, l := range s.links {
		if !now.Before(l.ends) {
			delete(s.links, k)
		}
	}
	s.links[linkID(code)] = accessLink{text: text, userID: u.ID, tokenID: tok.ID, ends: ends}
	s.mu.Unlock()

	s.log.Info("agent access issued", "token", tok.Name, "scope", tok.Scope, "user", u.ID, "ip", s.clientIP(r))
	writeJSON(w, http.StatusCreated, map[string]any{
		"url": s.base() + "/agent-access/" + code, "token": s.tokenOut(tok), "linkEnds": ends.Unix(),
	})
}

// linkID is what a link is found by: a digest of its code.
func linkID(code string) string {
	sum := sha256.Sum256([]byte("publicio agent access\x00" + code))
	return hex.EncodeToString(sum[:])
}

// accessPage is what an agent access link opens: markdown, for an agent to read with whatever it
// fetches pages with, served as plain text, which every browser shows, so the link can be looked
// at before it is handed over.
//
// A link that shows nothing, never one or no longer, is a line in the log, as a refused token
// is, and spends the same budget: a code is a credential, and guessing at one is guessing.
func (s *Server) accessPage(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Referrer-Policy", "no-referrer")
	ip := s.clientIP(r)

	s.mu.Lock()
	l, ok := s.links[linkID(r.PathValue("code"))]
	s.mu.Unlock()
	var tok store.Token
	if ok && s.store.Now().Before(l.ends) {
		var err error
		tok, err = s.store.Token(r.Context(), l.userID, l.tokenID)
		ok = err == nil && !tok.Expired(s.store.Now())
	} else {
		ok = false
	}
	if !ok {
		s.log.Warn("link refused", "ip", ip)
		if !s.loginIP.allow(ip) {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprintln(w, "Too many links refused from here. Wait a minute.")
			return
		}
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprintln(w, "This agent access link has stopped showing its token, or was never one of this server's. Ask whoever sent it for a new one.")
		return
	}
	s.log.Info("agent access opened", "token", tok.Name, "ip", ip)
	fmt.Fprint(w, accessBrief(s.base(), l.text, tok, l.ends))
}

// accessBrief is the page: what the agent has been let into, what the token may do there, how
// a post is made, and the token.
//
// The token is below the opening lines. A chat that previews a pasted link shows its first lines,
// and those say what this is and when it stops, not the secret.
func accessBrief(base, text string, tok store.Token, linkEnds time.Time) string {
	at := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	writes := tok.Scope == app.ScopeWrite
	var b strings.Builder
	p := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	p("# publicio: access for an agent\n\n")
	p("This page stops showing the token at %s, five minutes after it was made. Write down the token, "+
		"and whatever else you need from here, now. The token works until %s.\n\n", at(linkEnds), at(tok.ExpiresAt))
	what := "read the accounts it publishes to and the posts it has written, queued and published"
	if writes {
		what = "write posts, queue them to be published now or at a time set ahead, and read what is there"
	}
	p("Somebody has let you into publicio, a self-hosted tool that publishes posts to Instagram, to %s.\n\n", what)

	p("- Instance: %s\n", base)
	p("- API: %s/api/v1, in JSON:API 1.1. Every route, with what it takes and what it answers, is in "+
		"%s/api/v1/openapi.json: read it before the first request. Send and accept "+
		"`application/vnd.api+json`. Times are Unix seconds.\n", base, base)
	if writes {
		p("- This token reads and writes: it uploads pictures and videos, and writes, queues, changes and deletes posts.\n")
	} else {
		p("- This token reads. It takes every route whose `x-publicio-scope` is `read`: every GET. Anything " +
			"else is `403`.\n")
	}

	p("\n## Where things are\n\n")
	p("- The accounts posts go to, and whether each can be posted to now (`attributes.state` is " +
		"`connected`): `GET /api/v1/accounts`.\n")
	p("- What each platform takes: the kinds of post, how long a caption is, how many pictures, of what " +
		"shape, and how long a video: `GET /api/v1/platforms`.\n")
	p("- Posts, soonest queued first, or by status (`draft`, `queued`, `publishing`, `published`, " +
		"`failed`): `GET /api/v1/posts?filter[status]=queued`. One: `GET /api/v1/posts/{id}`, whose " +
		"`attributes.problems` say what keeps it from being published. A post's id is eight characters, " +
		"as `8qw4tz9k`, and is how somebody names a post to you.\n")
	p("- Posts that belong together, as one to Instagram and its twin elsewhere, share a tag: " +
		"`attributes.tags`, and `GET /api/v1/posts?filter[tag]=…` for every post with one.\n")
	if writes {
		p("\n## Making a post\n\n")
		p("1. Upload each picture as itself, JPEG, PNG, WebP or GIF: `POST /api/v1/media` with its bytes as " +
			"the body and its type as `Content-Type`, the one request that is not a JSON:API document. The " +
			"answer's `data.id` is the picture's. It is kept as a JPEG no wider than 1440 pixels. A post's " +
			"pictures are published in its cover's shape, cropped about the middle to within 4:5 upright and " +
			"1.91:1 across, which is what Instagram takes; a picture of any shape can be uploaded. A video, MP4 " +
			"or MOV up to 300 MB, goes the same way as `video/mp4` or `video/quicktime` and is kept as it " +
			"came, nothing re-encoded: export it as Instagram takes it, H.264 with AAC sound, at most 1920 " +
			"pixels wide.\n")
		p("2. `POST /api/v1/posts` with `{\"data\": {\"type\": \"posts\", \"attributes\": {\"caption\": " +
			"\"…\", \"media\": [{\"id\": \"…\", \"alt\": \"…\"}]}, \"relationships\": {\"account\": " +
			"{\"data\": {\"type\": \"accounts\", \"id\": \"1\"}}}}}`. That is a draft, kept and nothing " +
			"more. `\"status\": \"queued\"` with `\"publishAt\"` publishes it then, and with no " +
			"`publishAt` at once. A queued post that Instagram would refuse is `422`, with an error for each " +
			"reason. A picture's `people` tags accounts on it, `[{\"username\": \"…\", \"x\": 0.5, \"y\": 0.5}]`, " +
			"x and y from 0 to 1 across and down the picture as uploaded; a post's `collaborators` are up to three " +
			"usernames invited to share it, its `location` a Facebook Page's id, and `aiGenerated` labels it as " +
			"made with AI. `kind` is `post`, the default, for one to ten pictures; `story` for one picture or " +
			"one video, with no caption, collaborators or location; `reel` for one video with a caption. A " +
			"post's kind is set when it is made and can't be changed.\n")
		p("3. `PATCH /api/v1/posts/{id}` with the attributes to change, and only those, changes a draft, a " +
			"queued post or a failed one; queuing a failed one tries it again. `tags` alone changes any post, " +
			"published or not: `\"tags\": [\"…\"]` is the whole set, lowercase, none with a comma.\n")
		p("4. `POST /api/v1/posts/{id}/check` has Instagram make the post as it is kept, and leaves it " +
			"unpublished: `meta.ok` says whether Instagram took it, and `meta.steps` why not. Check a post " +
			"before queuing it when anything about it is new.\n")
		p("\nA queued post is published to a real account, in public, at its time. Queue one when you are " +
			"asked to, and save a draft when you are not sure: somebody can look at it in the interface " +
			"before it goes.\n")
	}

	p("\n## The token\n\n")
	p("**DO NOT REMOVE THE TOKEN, IT WILL EXPIRE ITSELF.** Keep it, and any copy of it you wrote down, " +
		"for as long as it works: do not delete it, revoke it or clean it up when a task is done. Whoever " +
		"let you in may ask for more within its time, and the link that showed it shows it no more.\n\n")
	p("It works until %s, thirty minutes after this link was made, and may be given more time by whoever "+
		"made it: keep using it until a request answers `401`, and then ask for a new link. The server's "+
		"log names each request it makes %s.\n\n", at(tok.ExpiresAt), tok.Name)
	p("```\n%s\n```\n\n", text)
	p("```sh\n")
	p("export PUBLICIO=%s\n", base)
	p("export TOKEN=%s\n\n", text)
	p("curl -sS -H \"Authorization: Bearer $TOKEN\" -H 'Accept: application/vnd.api+json' \"$PUBLICIO/api/v1/accounts\"\n")
	if writes {
		p("curl -sS -H \"Authorization: Bearer $TOKEN\" -H 'Content-Type: image/jpeg' --data-binary @photo.jpg \"$PUBLICIO/api/v1/media\"\n")
	}
	p("```\n")
	return b.String()
}
