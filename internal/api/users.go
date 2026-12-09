package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"publicio/internal/store"
)

// userOut is a user as the API says it.
func userOut(u store.User) map[string]any {
	return map[string]any{
		"id":       u.ID,
		"username": u.Username,
		"email":    u.Email,
		"created":  u.CreatedAt.Unix(),
		"notify": notifyBody{
			Published: u.Notify.Published, Failed: u.Notify.Failed, Tokens: u.Notify.Tokens,
		},
	}
}

// people names users as a post or an account does, read once for a whole answer: a user's id and
// username, or nil for one who is gone.
func (s *Server) people(ctx context.Context) (func(id int64) map[string]any, error) {
	users, err := s.store.Users(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]store.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	return func(id int64) map[string]any {
		u, ok := byID[id]
		if !ok {
			return nil
		}
		return map[string]any{"id": u.ID, "username": u.Username}
	}, nil
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.Users(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(users))
	for i, u := range users {
		out[i] = userOut(u)
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

// invite makes a link that lets somebody in, under a username they choose. It is in the answer,
// to pass on, and nowhere else: whoever is invited has no address here yet to mail it to.
func (s *Server) invite(w http.ResponseWriter, r *http.Request) {
	by := callerOf(r).user.ID
	token, link, err := s.store.Invite(r.Context(), by)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("invitation made", "by", by)
	writeJSON(w, http.StatusCreated, map[string]any{"link": s.linkURL(token), "expires": link.ExpiresAt.Unix()})
}

// resetUser makes a link for another user to set a new password from, to pass on. It changes
// nothing until it is used: nobody is signed out, and their password works until then, so an
// answer to "I am locked out" does not lock out somebody who was fine.
//
// Never mailed from here: an inbox gets a link only when its owner asks, at the sign-in. One who
// could both mail a link and read it would hold a way into every account.
func (s *Server) resetUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	by := callerOf(r).user.ID
	if id == by {
		refuse(w, http.StatusBadRequest, CodeInvalid, "Change your own password with your current one, under You.")
		return
	}
	token, link, err := s.store.ResetLink(r.Context(), id, by)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("reset link made", "user", id, "by", by)
	writeJSON(w, http.StatusCreated, map[string]any{
		"user": userOut(link.User), "link": s.linkURL(token), "expires": link.ExpiresAt.Unix(),
	})
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	u, err := s.store.DeleteUser(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if u.ID == callerOf(r).user.ID {
		s.sessions.Clear(w)
	}
	s.log.Info("user removed", "user", u.ID, "by", callerOf(r).user.ID)
	w.WriteHeader(http.StatusNoContent)
}

// pathID is the {id} of a route, a number, or a refusal saying it is not one.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		refuse(w, http.StatusBadRequest, CodeInvalid, "An id is a number.")
		return 0, false
	}
	return id, true
}

// startEmail mails a code to an address, which comes back before the address is the user's.
// Until then they have no address at all, not a provisional one: one typed wrong would point
// their mail at a stranger's inbox.
func (s *Server) startEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &req) {
		return
	}
	u := callerOf(r).user
	if _, err := s.mail.Relay(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.loginName.allow("email:" + strconv.FormatInt(u.ID, 10)) {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many codes asked for. Wait a minute.")
		return
	}
	code, err := s.store.StartEmail(r.Context(), u.ID, req.Email)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.mail.Code(r.Context(), u, strings.TrimSpace(req.Email), code); err != nil {
		// A code that was not sent leaves nothing waiting, or the page waits on one that never left.
		s.store.DropEmail(context.WithoutCancel(r.Context()), u.ID)
		refuse(w, http.StatusBadGateway, CodeRelayFailed, err.Error())
		return
	}
	s.log.Info("address code mailed", "user", u.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) confirmEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &req) {
		return
	}
	u, err := s.store.ConfirmEmail(r.Context(), callerOf(r).user.ID, req.Code)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("address proved", "user", u.ID)
	writeJSON(w, http.StatusOK, map[string]any{"user": userOut(u)})
}

func (s *Server) forgetEmail(w http.ResponseWriter, r *http.Request) {
	u := callerOf(r).user
	if err := s.store.ForgetEmail(r.Context(), u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("address forgotten", "user", u.ID)
	w.WriteHeader(http.StatusNoContent)
}
