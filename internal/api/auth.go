package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"publicio/internal/app"
	"publicio/internal/session"
	"publicio/internal/store"
)

// caller is who a request is: a user, through a session or one of their tokens.
type caller struct {
	user store.User
	// token is the token the request came with, nil for a session.
	token *store.Token
}

// scope is what the caller may do: a token's, or everything for a session.
func (c caller) scope() string {
	if c.token != nil {
		return c.token.Scope
	}
	return app.ScopeWrite
}

func callerOf(r *http.Request) caller {
	c, _ := r.Context().Value(ctxCaller).(caller)
	return c
}

func (s *Server) with(w http.ResponseWriter, r *http.Request, c caller) *http.Request {
	if sv, ok := w.(*served); ok {
		sv.user = c.user.ID
		if c.token != nil {
			sv.token = c.token.Name
		}
	}
	return r.WithContext(context.WithValue(r.Context(), ctxCaller, c))
}

// signedIn is the request with its user, when it carries a live session.
func (s *Server) signedIn(w http.ResponseWriter, r *http.Request) (*http.Request, bool, error) {
	sess, err := s.sessions.Resolve(r.Context(), w, r)
	if errors.Is(err, session.ErrNoSession) {
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	u, err := s.store.User(r.Context(), sess.UserID)
	if errors.Is(err, store.ErrNotFound) {
		s.sessions.Clear(w)
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	return s.with(w, r, caller{user: u}), true, nil
}

// requireSession admits a request that carries a live session, and nothing else.
//
// Never a redirect: a 302 to an HTML page is the least useful thing a fetch can receive. The
// island reads the 401 and navigates itself.
func (s *Server) requireSession(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, ok, err := s.signedIn(w, r)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !ok {
			refuse(w, http.StatusUnauthorized, CodeUnauthenticated, "Sign in first.")
			return
		}
		next(w, r)
	})
}

// navigation admits a page a browser goes to with a live session, and sends one without to the
// sign-in.
func (s *Server) navigation(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, ok, err := s.signedIn(w, r)
		if err != nil {
			s.log.Error("a session could not be read", "error", err.Error())
			http.Error(w, "The sign-in could not be read.", http.StatusInternalServerError)
			return
		}
		if !ok {
			redirect(w, r, signInPath)
			return
		}
		next(w, r)
	})
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// passwordRefused is the line a refused password leaves: the address it came from, and where it
// was tried. Never the username typed, which is now and then a password in the wrong field.
func (s *Server) passwordRefused(ip, via string) {
	s.log.Warn("password refused", "ip", ip, "via", via)
}

// login checks a username and a password, and issues a cookie.
//
// Three buckets, with three jobs: the global one bounds how fast anybody guesses at all, the
// per-address one stops one caller working through a list, and the per-name one stops many
// callers working through one user's.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req credentials
	if !decode(w, r, &req) {
		return
	}
	ip := s.clientIP(r)
	if !s.loginAll.allow("") || !s.loginIP.allow(ip) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many sign-in attempts. Wait a minute.")
		return
	}
	if !s.loginName.allow(strings.ToLower(strings.TrimSpace(req.Username))) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many sign-in attempts for that username. Wait a minute.")
		return
	}
	u, err := s.store.Authenticate(r.Context(), req.Username, req.Password)
	if errors.Is(err, store.ErrRefused) {
		s.passwordRefused(ip, "sign-in")
		refuse(w, http.StatusUnauthorized, CodeUnauthenticated, "That username and password do not match.")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.sessions.Issue(r.Context(), w, r, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("signed in", "user", u.ID, "ip", ip)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Revoke(r.Context(), w, r); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("signed out", "user", callerOf(r).user.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	relay, err := s.store.Relay(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"version":   app.Version,
		"user":      userOut(callerOf(r).user),
		"publicUrl": s.base(),
		"mail":      relay.Configured(),
		"instagram": s.ig.Configured(),
	})
}

// changePassword replaces the signed-in user's own password, the current one first: being signed
// in is not knowing it, and that is what keeps a borrowed browser from becoming a taken account.
// Every other session of theirs is signed out; this one stays.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := callerOf(r).user
	if !s.loginName.allow(strings.ToLower(u.Username)) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many tries. Wait a minute.")
		return
	}
	if _, err := s.store.Authenticate(r.Context(), u.Username, req.Current); errors.Is(err, store.ErrRefused) {
		s.passwordRefused(s.clientIP(r), "current password")
		refuse(w, http.StatusBadRequest, CodeInvalid, "That is not your current password.")
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.store.SetPassword(r.Context(), u.ID, req.Password, session.Token(r)); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("password changed", "user", u.ID, "ip", s.clientIP(r))
	w.WriteHeader(http.StatusNoContent)
}

type notifyBody struct {
	Published bool `json:"published"`
	Failed    bool `json:"failed"`
	Tokens    bool `json:"tokens"`
}

// putNotify changes what the signed-in user is mailed about.
func (s *Server) putNotify(w http.ResponseWriter, r *http.Request) {
	var req notifyBody
	if !decode(w, r, &req) {
		return
	}
	u, err := s.store.SetNotify(r.Context(), callerOf(r).user.ID,
		store.Notify{Published: req.Published, Failed: req.Failed, Tokens: req.Tokens})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": userOut(u)})
}

// instance is what a stranger at the sign-in may know of this instance: whether somebody who
// has forgotten their password can be mailed a link, which is whether there is a relay. Offered
// rather than hidden, since the alternative is a form that says "look in your inbox" and lies.
func (s *Server) instance(w http.ResponseWriter, r *http.Request) {
	relay, err := s.store.Relay(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery": relay.Configured()})
}

// forgot mails a link to set a new password from to whoever proved they read an address.
//
// It answers 204 whatever happens: nobody has that address, there is no relay, the relay refused.
// Anything else makes the form a way to ask who signs in here and by what address. Whoever reads
// that inbox finds out there, which is the only place the answer belongs.
func (s *Server) forgot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &req) {
		return
	}
	address := strings.TrimSpace(req.Email)
	if address == "" {
		refuse(w, http.StatusBadRequest, CodeInvalid, "An address is required.")
		return
	}
	// It posts mail to an address a stranger chose, which nothing else here does: the global
	// bucket is the relay's protection, the per-address one a mailbox's.
	if !s.loginAll.allow("") || !s.loginName.allow(strings.ToLower(address)) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many tries. Wait a minute.")
		return
	}
	if err := s.mailReset(r, address); err != nil {
		s.log.Info("no link mailed", "why", err.Error())
	}
	w.WriteHeader(http.StatusNoContent)
}

// mailReset is everything forgot does that may fail, with one way out, so no step can answer
// differently for an address somebody has.
func (s *Server) mailReset(r *http.Request, address string) error {
	if _, err := s.mail.Relay(r.Context()); err != nil {
		return err
	}
	u, err := s.store.UserByEmail(r.Context(), address)
	if err != nil {
		return err
	}
	token, link, err := s.store.ResetLink(r.Context(), u.ID, 0)
	if err != nil {
		return err
	}
	if err := s.mail.Reset(r.Context(), u, s.linkURL(token), link.ExpiresAt); err != nil {
		// Its one copy went nowhere: thrown away, even with the request gone.
		if err := s.store.VoidLink(context.WithoutCancel(r.Context()), token); err != nil {
			s.log.Error("a link that was never sent could not be thrown away", "user", u.ID, "error", err.Error())
		}
		return err
	}
	s.log.Info("reset mailed", "user", u.ID)
	return nil
}

// linkURL is the page a link opens. The token is the fragment: everything after # stays in the
// browser, out of every access log a URL lands in, and the page posts it in a body.
func (s *Server) linkURL(token string) string { return s.base() + "/password#" + token }

// linkRefused is a link that works no longer, or never did: a line, as a wrong password is,
// since a token is one, and the same budget spent.
func (s *Server) linkRefused(w http.ResponseWriter, r *http.Request, err error) {
	if !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	ip := s.clientIP(r)
	s.log.Warn("link refused", "ip", ip)
	if !s.loginIP.allow(ip) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many links refused from here. Wait a minute.")
		return
	}
	s.fail(w, r, err)
}

// checkLink tells the page what a link is for before somebody types a password into it. A POST,
// because the token belongs in a body.
func (s *Server) checkLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &req) {
		return
	}
	l, err := s.store.LinkFor(r.Context(), req.Token)
	if err != nil {
		s.linkRefused(w, r, err)
		return
	}
	// An invitation is for nobody yet: its username is "", for the page to ask.
	writeJSON(w, http.StatusOK, map[string]any{
		"kind": l.Kind, "username": l.User.Username, "expires": l.ExpiresAt.Unix(),
	})
}

// useLink spends a link and signs its user in: a sign-in form straight after would ask somebody
// to prove what they just proved.
func (s *Server) useLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
		// Username is read only from an invitation, which makes the user.
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	ip := s.clientIP(r)
	if !s.loginAll.allow("") || !s.loginIP.allow(ip) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many attempts. Wait a minute.")
		return
	}
	u, err := s.store.UseLink(r.Context(), req.Token, req.Username, req.Password)
	if err != nil {
		s.linkRefused(w, r, err)
		return
	}
	if err := s.sessions.Issue(r.Context(), w, r, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("link used", "user", u.ID, "ip", ip)
	w.WriteHeader(http.StatusNoContent)
}

// listSessions is every browser the user is signed in on. The device is a guess, shown beside
// the user agent it was guessed from.
func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.Sessions(r.Context(), callerOf(r).user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	current := currentSessionID(r)
	out := make([]map[string]any, 0, len(rows))
	for _, sess := range rows {
		out = append(out, map[string]any{
			"id":        sess.ID,
			"current":   sess.ID == current,
			"created":   sess.CreatedAt.Unix(),
			"lastSeen":  sess.LastSeenAt.Unix(),
			"expires":   sess.ExpiresAt.Unix(),
			"device":    describeAgent(sess.UserAgent),
			"userAgent": sess.UserAgent,
			"ip":        sess.IP,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

// revokeSession signs one of the user's sessions out, the current one included.
func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.RevokeSession(r.Context(), callerOf(r).user.ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	if id == currentSessionID(r) {
		// The cookie names a row that is gone: the page that follows is signed out already.
		s.sessions.Clear(w)
	}
	s.log.Info("session signed out", "user", callerOf(r).user.ID, "session", id)
	w.WriteHeader(http.StatusNoContent)
}

// revokeOtherSessions signs out every session of the user's but this one.
func (s *Server) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	n, err := s.store.RevokeOtherSessions(r.Context(), callerOf(r).user.ID, session.Token(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("other sessions signed out", "user", callerOf(r).user.ID, "count", n)
	w.WriteHeader(http.StatusNoContent)
}

// currentSessionID names the session this request arrived on.
func currentSessionID(r *http.Request) string {
	if token := session.Token(r); token != "" {
		return store.SessionID(token)
	}
	return ""
}

// describeAgent summarises a user agent as a browser and a platform: a guess, shown beside the
// string it was guessed from. Every browser claims to be several others, so the most specific
// claim is tested first.
func describeAgent(ua string) string {
	if ua == "" {
		return ""
	}
	browser := ""
	for _, c := range []struct{ match, name string }{
		{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"Chrome/", "Chrome"},
		{"Safari/", "Safari"}, {"curl/", "curl"},
	} {
		if strings.Contains(ua, c.match) {
			browser = c.name
			break
		}
	}
	platform := ""
	for _, c := range []struct{ match, name string }{
		{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Mac OS X", "a Mac"},
		{"Windows", "Windows"}, {"Linux", "Linux"},
	} {
		if strings.Contains(ua, c.match) {
			platform = c.name
			break
		}
	}
	switch {
	case browser != "" && platform != "":
		return browser + " on " + platform
	case browser != "":
		return browser
	case platform != "":
		return platform
	}
	if i := strings.IndexAny(ua, " /"); i > 0 {
		return ua[:i]
	}
	return ua
}
