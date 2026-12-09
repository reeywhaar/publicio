package api

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"publicio/internal/instagram"
	"publicio/internal/publish"
	"publicio/internal/store"
)

// stateFor is how long a connection under way waits for Instagram to send the browser back.
const stateFor = 15 * time.Minute

// pending is a connection under way: who started it, and until when it may come back.
type pending struct {
	userID int64
	ends   time.Time
}

// platforms is what each platform takes, for the interface and an agent to write against.
func (s *Server) platforms(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"platforms": []map[string]any{{
		"id":         store.PlatformInstagram,
		"name":       "Instagram",
		"configured": s.ig.Configured(),
		"kinds":      instagram.Kinds,
		"limits":     instagram.KindLimits,
	}}})
}

// accountOut is an account as the API says it. Never its token.
func (s *Server) accountOut(a store.Account, person func(int64) map[string]any) map[string]any {
	return map[string]any{
		"id":           a.ID,
		"platform":     a.Platform,
		"username":     a.Username,
		"name":         a.Name,
		"picture":      s.pictureURL(a),
		"state":        a.State(s.store.Now()),
		"problem":      a.Problem,
		"tokenExpires": unixOr0(a.TokenExpiresAt),
		"connected":    unixOr0(a.ConnectedAt),
		"connectedBy":  person(a.UserID),
	}
}

func (s *Server) listAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.AccountsOf(r.Context(), me(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	person, err := s.people(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i, a := range list {
		out[i] = s.accountOut(a, person)
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": out})
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.AccountOf(r.Context(), me(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	counts, err := s.store.PostCounts(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	person, err := s.people(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := s.accountOut(a, person)
	out["posts"] = counts
	writeJSON(w, http.StatusOK, map[string]any{"account": out})
}

// checkAccount tries everything publishing to an account takes but publishing, and says how each
// step went. It takes as long as Instagram does, up to half a minute.
func (s *Server) checkAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.AccountOf(r.Context(), me(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, checkOut(s.queue.Check(r.Context(), a, callerOf(r).user.ID)))
}

// removeAccount deletes an account and every post of it from here. What was published stays on
// Instagram.
func (s *Server) removeAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.RemoveAccount(r.Context(), me(r), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("account removed", "account", a.ID, "by", callerOf(r).user.ID)
	w.WriteHeader(http.StatusNoContent)
}

// accountsPage is where a connection ends up, saying how it went.
func accountsPage(key, value string) string {
	return "/accounts?" + url.Values{key: {value}}.Encode()
}

// connectStart sends the browser to Meta's sign-in to let accounts be connected, with a state
// that only this user's coming back can spend.
func (s *Server) connectStart(w http.ResponseWriter, r *http.Request) {
	if !s.ig.Configured() {
		redirect(w, r, accountsPage("error", "There is no Instagram app to connect through: set PUBLICIO_INSTAGRAM_APP_ID, "+
			"PUBLICIO_INSTAGRAM_APP_SECRET and PUBLICIO_INSTAGRAM_CONFIG_ID. See docs/instagram.md."))
		return
	}
	b := make([]byte, 24)
	rand.Read(b)
	state := base64.RawURLEncoding.EncodeToString(b)
	now := s.store.Now()
	s.mu.Lock()
	for k, p := range s.states {
		if !now.Before(p.ends) {
			delete(s.states, k)
		}
	}
	s.states[state] = pending{userID: callerOf(r).user.ID, ends: now.Add(stateFor)}
	s.mu.Unlock()
	redirect(w, r, s.ig.AuthorizeURL(state))
}

// connectBack is where Meta sends the browser back: with a code to exchange for a token, which
// reaches every account the sign-in shared, or with why there is none.
func (s *Server) connectBack(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	u := callerOf(r).user
	s.mu.Lock()
	p, ok := s.states[q.Get("state")]
	delete(s.states, q.Get("state"))
	s.mu.Unlock()
	ours := ok && s.store.Now().Before(p.ends) && p.userID == u.ID
	switch {
	// Before the state: a sign-in cancelled comes back without one. Nothing is done with it, and
	// its words are shown only to whoever started it.
	case q.Get("error") != "":
		why := q.Get("error_description")
		if !ours || q.Get("error_reason") == "user_denied" || why == "" {
			why = "The accounts were not let to be connected."
		}
		s.log.Info("an Instagram connection was refused", "user", u.ID, "error", q.Get("error"))
		redirect(w, r, accountsPage("error", why))
		return
	case !ours:
		s.log.Warn("an Instagram connection came back that was not started here", "user", u.ID, "ip", s.clientIP(r))
		redirect(w, r, accountsPage("error", "That connection was not started from this browser, or took too long. Connect again."))
		return
	case q.Get("code") == "":
		redirect(w, r, accountsPage("error", "Meta sent the browser back with no code. Connect again."))
		return
	}

	tok, err := s.ig.Exchange(r.Context(), q.Get("code"))
	if err != nil {
		s.log.Warn("an Instagram code could not be exchanged", "user", u.ID, "error", err.Error())
		redirect(w, r, accountsPage("error", "Meta did not give a token for the accounts: "+err.Error()))
		return
	}
	list, err := s.ig.Accounts(r.Context(), tok.AccessToken)
	if err != nil {
		s.log.Warn("the Instagram accounts shared could not be read", "user", u.ID, "error", err.Error())
		redirect(w, r, accountsPage("error", "The accounts could not be read from Instagram: "+err.Error()))
		return
	}
	if len(list) == 0 {
		redirect(w, r, accountsPage("error", "No Instagram account was shared. Connect again, and choose one when asked."))
		return
	}
	names := make([]string, 0, len(list))
	for _, me := range list {
		a, err := s.store.Connect(r.Context(), store.Account{
			Platform: store.PlatformInstagram, ExternalID: me.UserID, Username: me.Username, Name: me.Name,
			PictureURL: me.PictureURL, AccessToken: tok.AccessToken, TokenExpiresAt: tok.ExpiresAt, UserID: u.ID,
		})
		if err != nil {
			s.log.Error("a connected account could not be kept", "error", err.Error())
			redirect(w, r, accountsPage("error", "The accounts could not be kept. The log says why."))
			return
		}
		publish.KeepPicture(r.Context(), s.ig, s.store, s.log, a.ID, me.PictureURL)
		s.log.Info("account connected", "account", a.ID, "platform", a.Platform, "user", u.ID)
		names = append(names, a.Username)
	}
	redirect(w, r, accountsPage("connected", strings.Join(names, ",")))
}

// pictureURL is where an account's picture is kept here, for anybody to fetch: "" when none is.
func (s *Server) pictureURL(a store.Account) string {
	if a.PictureKey == "" {
		return ""
	}
	return s.base() + "/pictures/" + a.PictureKey
}

// servePicture is an account's picture, to anybody with its key, which is new whenever the
// picture is: cached for good.
func (s *Server) servePicture(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.PictureByKey(r.Context(), r.PathValue("key"))
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", p.Type)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(p.Data)
}
