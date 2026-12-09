package api

import (
	"errors"
	"net/http"
	"strings"

	"publicio/internal/mail"
	"publicio/internal/notify"
	"publicio/internal/store"
)

// relayBody is the relay as the form sees it. The password never comes back out; the form is
// told only whether there is one.
type relayBody struct {
	Configured  bool   `json:"configured"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Security    string `json:"security"`
	Username    string `json:"username"`
	PasswordSet bool   `json:"passwordSet"`
	FromAddress string `json:"fromAddress"`
	FromName    string `json:"fromName"`
}

func (s *Server) getRelay(w http.ResponseWriter, r *http.Request) {
	relay, err := s.store.Relay(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if relay == nil {
		writeJSON(w, http.StatusOK, relayBody{Port: 587, Security: store.SecurityStartTLS})
		return
	}
	writeJSON(w, http.StatusOK, relayBody{
		Configured:  true,
		Host:        relay.Host,
		Port:        relay.Port,
		Security:    relay.Security,
		Username:    relay.Username,
		PasswordSet: relay.Password != "",
		FromAddress: relay.FromAddress,
		FromName:    relay.FromName,
	})
}

type putRelayRequest struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Security    string `json:"security"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	FromAddress string `json:"fromAddress"`
	FromName    string `json:"fromName"`
}

func (s *Server) putRelay(w http.ResponseWriter, r *http.Request) {
	var req putRelayRequest
	if !decode(w, r, &req) {
		return
	}
	err := s.store.SetRelay(r.Context(), store.Relay{
		Host:        req.Host,
		Port:        req.Port,
		Security:    req.Security,
		Username:    req.Username,
		Password:    req.Password,
		FromAddress: req.FromAddress,
		FromName:    req.FromName,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("mail relay set", "by", callerOf(r).user.ID)
	s.getRelay(w, r)
}

func (s *Server) deleteRelay(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteRelay(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("mail relay forgotten", "by", callerOf(r).user.ID)
	w.WriteHeader(http.StatusNoContent)
}

// checkRelay tries the relay in the form, saved or not, as far as signing in, and answers with
// what happened: a 502 with the relay's own words, or 204. A password left empty with the saved
// username is the saved one, as it is on saving.
func (s *Server) checkRelay(w http.ResponseWriter, r *http.Request) {
	var req putRelayRequest
	if !decode(w, r, &req) {
		return
	}
	relay, err := s.store.CompleteRelay(r.Context(), store.Relay{
		Host:     req.Host,
		Port:     req.Port,
		Security: req.Security,
		Username: req.Username,
		Password: req.Password,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	err = s.check(mail.Relay{
		Host:     relay.Host,
		Port:     relay.Port,
		Implicit: relay.Security == store.SecurityImplicit,
		Username: relay.Username,
		Password: relay.Password,
	})
	if err != nil {
		s.log.Info("mail relay checked, and refused", "host", relay.Host, "why", err.Error())
		refuse(w, http.StatusBadGateway, CodeRelayFailed, err.Error())
		return
	}
	s.log.Info("mail relay checked", "host", relay.Host)
	w.WriteHeader(http.StatusNoContent)
}

// testRelay sends one message through the saved relay and answers with what happened.
//
// A refusal is a 502 carrying the relay's own words, not a 500: everything on this side worked,
// and "the host was wrong", "the credentials were rejected" and "the certificate did not verify"
// are three different afternoons.
func (s *Server) testRelay(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To string `json:"to"`
	}
	if !decode(w, r, &req) {
		return
	}
	to := strings.TrimSpace(req.To)
	if to == "" {
		to = callerOf(r).user.Email
	}
	err := s.mail.Send(r.Context(), mail.Message{
		To:      to,
		Subject: "publicio test",
		Body:    "This is publicio, checking that it can hand a message to your relay.\n",
	})
	switch {
	case errors.Is(err, notify.ErrNoRelay):
		s.fail(w, r, err)
		return
	case err != nil:
		refuse(w, http.StatusBadGateway, CodeRelayFailed, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
