// Package api is the HTTP surface: handlers, the guard, and static serving.
//
// It takes an fs.FS, so tests drive an fstest.MapFS and `go test ./...` passes with no
// frontend build present.
package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"publicio/internal/app"
	"publicio/internal/config"
	"publicio/internal/instagram"
	"publicio/internal/mail"
	"publicio/internal/media"
	"publicio/internal/notify"
	"publicio/internal/publish"
	"publicio/internal/session"
	"publicio/internal/store"
)

// bodyMax bounds a JSON request.
const bodyMax = 1 << 20

// Queue is the publisher, as far as a request can ask anything of it: to look now, and to try
// everything publishing to an account, or a post, takes but publishing.
type Queue interface {
	Wake()
	Check(ctx context.Context, a store.Account, by int64) publish.Check
	CheckPost(ctx context.Context, a store.Account, post store.Post, by int64) publish.Check
}

// Server holds what every handler needs.
//
// Rate limiters belong on it, not at package level: two instances in one process would
// otherwise share one budget.
type Server struct {
	cfg      *config.Config
	log      *slog.Logger
	store    *store.Store
	sessions *session.Manager
	spa      *SPA
	media    *media.Library
	mail     *notify.Mailer
	ig       *instagram.Client
	queue    Queue
	mux      *http.ServeMux

	loginAll  *limiter
	loginIP   *limiter
	loginName *limiter

	// check signs in to a relay without sending; a field so a test can stand in for a relay.
	check func(mail.Relay) error

	mu sync.Mutex
	// states are the Instagram connections under way, by the state they were sent with. Only in
	// memory: one lasts minutes, and a restart that drops one costs a press of Connect.
	states map[string]pending
	// links are the agent access links that still show their token, by a digest of their code.
	// Only in memory, for the same reason, and because a code on disk would be a token on disk.
	links map[string]accessLink
}

// New wires the routes. Authorization is decided at registration, so a handler cannot forget
// to check: one registered without its guard is visibly registered without it.
func New(cfg *config.Config, log *slog.Logger, st *store.Store, spa *SPA, lib *media.Library,
	mailer *notify.Mailer, ig *instagram.Client, queue Queue) *Server {
	s := &Server{
		cfg:       cfg,
		log:       log,
		store:     st,
		spa:       spa,
		media:     lib,
		mail:      mailer,
		ig:        ig,
		queue:     queue,
		mux:       http.NewServeMux(),
		loginAll:  newLimiter(30, 2*time.Second),
		loginIP:   newLimiter(5, 20*time.Second),
		loginName: newLimiter(5, 12*time.Second),
		check:     mail.Check,
		states:    map[string]pending{},
		links:     map[string]accessLink{},
	}
	s.sessions = session.New(st, cfg.Secure, s.clientIP)

	s.mux.HandleFunc("GET /healthz", s.healthz)

	// Signing in, and what a link to set a password opens.
	s.mux.HandleFunc("GET /api/auth/instance", s.instance)
	s.mux.HandleFunc("POST /api/auth/login", s.login)
	s.mux.HandleFunc("POST /api/auth/forgot", s.forgot)
	s.mux.HandleFunc("POST /api/auth/link/check", s.checkLink)
	s.mux.HandleFunc("POST /api/auth/link", s.useLink)
	s.mux.Handle("POST /api/auth/logout", s.requireSession(s.logout))
	s.mux.Handle("GET /api/auth/me", s.requireSession(s.me))
	s.mux.Handle("PUT /api/auth/password", s.requireSession(s.changePassword))
	s.mux.Handle("PUT /api/auth/notify", s.requireSession(s.putNotify))
	s.mux.Handle("POST /api/auth/email", s.requireSession(s.startEmail))
	s.mux.Handle("POST /api/auth/email/confirm", s.requireSession(s.confirmEmail))
	s.mux.Handle("DELETE /api/auth/email", s.requireSession(s.forgetEmail))
	s.mux.Handle("GET /api/auth/sessions", s.requireSession(s.listSessions))
	s.mux.Handle("DELETE /api/auth/sessions/{id}", s.requireSession(s.revokeSession))
	s.mux.Handle("DELETE /api/auth/sessions", s.requireSession(s.revokeOtherSessions))

	// Users, tokens and the relay are seen to by somebody signed in, never by a token: a token
	// is let in to publish, and never to let anybody else in.
	s.mux.Handle("GET /api/users", s.requireSession(s.listUsers))
	s.mux.Handle("POST /api/users/invitations", s.requireSession(s.invite))
	s.mux.Handle("POST /api/users/{id}/reset", s.requireSession(s.resetUser))
	s.mux.Handle("DELETE /api/users/{id}", s.requireSession(s.deleteUser))
	s.mux.Handle("GET /api/auth/tokens", s.requireSession(s.listTokens))
	s.mux.Handle("POST /api/auth/tokens", s.requireSession(s.issueToken))
	s.mux.Handle("DELETE /api/auth/tokens/{id}", s.requireSession(s.revokeToken))
	s.mux.Handle("POST /api/auth/tokens/{id}/extend", s.requireSession(s.extendToken))
	s.mux.Handle("POST /api/auth/agent-access", s.requireSession(s.agentAccess))
	s.mux.HandleFunc("GET /agent-access/{code}", s.accessPage)
	s.mux.Handle("GET /api/settings/relay", s.requireSession(s.getRelay))
	s.mux.Handle("PUT /api/settings/relay", s.requireSession(s.putRelay))
	s.mux.Handle("DELETE /api/settings/relay", s.requireSession(s.deleteRelay))
	s.mux.Handle("POST /api/settings/relay/test", s.requireSession(s.testRelay))
	s.mux.Handle("POST /api/settings/relay/check", s.requireSession(s.checkRelay))
	s.mux.Handle("GET /api/settings/proxy", s.requireSession(s.getProxy))
	s.mux.Handle("PUT /api/settings/proxy", s.requireSession(s.putProxy))
	s.mux.Handle("DELETE /api/settings/proxy", s.requireSession(s.deleteProxy))
	s.mux.Handle("POST /api/settings/proxy/check", s.requireSession(s.checkProxy))

	// Connecting an account is a browser's: Instagram's sign-in is a page somebody uses.
	s.mux.Handle("GET /oauth/instagram/start", s.navigation(s.connectStart))
	s.mux.Handle("GET /oauth/instagram/callback", s.navigation(s.connectBack))
	s.mux.Handle("POST /api/accounts/{id}/check", s.requireSession(s.checkAccount))
	s.mux.Handle("DELETE /api/accounts/{id}", s.requireSession(s.removeAccount))

	// The interface's own accounts, pictures and posts, with its session.
	s.mux.Handle("GET /api/platforms", s.requireSession(s.platforms))
	s.mux.Handle("GET /api/accounts", s.requireSession(s.listAccounts))
	s.mux.Handle("GET /api/accounts/{id}", s.requireSession(s.getAccount))
	s.mux.Handle("POST /api/media", s.requireSession(s.upload))
	s.mux.Handle("GET /api/media/{id}", s.requireSession(s.getMedia))
	s.mux.Handle("GET /api/posts", s.requireSession(s.listPosts))
	s.mux.Handle("POST /api/posts", s.requireSession(s.createPost))
	s.mux.Handle("POST /api/posts/check", s.requireSession(s.checkDraft))
	s.mux.Handle("GET /api/posts/{id}", s.requireSession(s.getPost))
	s.mux.Handle("PUT /api/posts/{id}", s.requireSession(s.updatePost))
	s.mux.Handle("PUT /api/posts/{id}/tags", s.requireSession(s.putTags))
	s.mux.Handle("DELETE /api/posts/{id}", s.requireSession(s.deletePost))

	// The same for scripts and agents, in JSON:API, with a token or a session.
	s.handleV1()

	// Public: Instagram fetches a post's pictures from here, with nothing but the address.
	s.mux.HandleFunc("GET /media/{file}", s.serveMedia)
	s.mux.HandleFunc("GET /pictures/{key}", s.servePicture)

	// Catch-all, so a mistyped API path never falls through to the SPA and reaches a fetch as
	// an HTML document it cannot parse.
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		refuse(w, http.StatusNotFound, CodeNotFound, "There is no such endpoint. docs/api.md lists them all.")
	})

	s.mux.Handle("/", s.gate(spa))
	return s
}

const signInPath = "/login"

// gate decides who gets which document, before the bundle loads.
//
// A signed-out visitor handed the application shell sees the whole interface draw and then
// every panel in it fail. Only shells are gated: a file is served to anybody, which is what lets
// the sign-in page load its own stylesheet.
func (s *Server) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sh := s.spa.shellFor(r.URL.Path)
		if sh == nil {
			next.ServeHTTP(w, r)
			return
		}
		_, err := s.sessions.Resolve(r.Context(), w, r)
		switch {
		case err != nil && !sh.public:
			redirect(w, r, signInPath)
		case err == nil && r.URL.Path == signInPath:
			redirect(w, r, "/")
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// redirect sends a navigation elsewhere, uncached, or a browser would keep redirecting after
// the sign-in that fixed it.
func redirect(w http.ResponseWriter, r *http.Request, to string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, to, http.StatusFound)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(context.WithValue(r.Context(), ctxStart, time.Now()))
	sv := &served{ResponseWriter: w}
	defer s.logRequest(r, sv)
	s.guard(s.mux).ServeHTTP(sv, r)
}

// served is what a request's line in the log says: the status it was answered with, and who
// asked, by user and token.
type served struct {
	http.ResponseWriter
	status int
	user   int64
	token  string
}

func (sv *served) WriteHeader(code int) {
	if sv.status == 0 {
		sv.status = code
	}
	sv.ResponseWriter.WriteHeader(code)
}

func (sv *served) Write(b []byte) (int, error) {
	if sv.status == 0 {
		sv.status = http.StatusOK
	}
	return sv.ResponseWriter.Write(b)
}

func (sv *served) Unwrap() http.ResponseWriter { return sv.ResponseWriter }

// logRequest says what was changed, from which address, and how it was answered: writes at info,
// reads at debug, so the interface reading the queue does not fill the log. Not the query, and not
// the bundle's files, the pictures or the health check.
func (s *Server) logRequest(r *http.Request, sv *served) {
	path := r.URL.Path
	if !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/oauth/") {
		return
	}
	status := cmp.Or(sv.status, http.StatusOK)
	level := slog.LevelDebug
	switch {
	case status >= 500:
		level = slog.LevelWarn
	case r.Method != http.MethodGet || strings.HasPrefix(path, "/oauth/"):
		level = slog.LevelInfo
	}
	attrs := []any{"ip", s.clientIP(r), "method", r.Method, "path", path, "status", status, "took", elapsed(r)}
	if sv.user != 0 {
		attrs = append(attrs, "user", sv.user)
	}
	if sv.token != "" {
		attrs = append(attrs, "token", sv.token)
	}
	s.log.Log(r.Context(), level, "request answered", attrs...)
}

type ctxKey int

const (
	ctxStart ctxKey = iota
	ctxCaller
)

func elapsed(r *http.Request) time.Duration {
	if at, ok := r.Context().Value(ctxStart).(time.Time); ok {
		return time.Since(at).Round(100 * time.Microsecond)
	}
	return 0
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": app.Version})
}

// guard is the CSRF defense: SameSite on the cookie, Sec-Fetch-Site, and a declared content
// type. It leans on this origin being the only one the browser talks to.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		// A browser sets this; a script cannot forge it.
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			refuseFor(w, r, http.StatusForbidden, CodeForbidden, "That request came from somewhere else.")
			return
		}
		// Only when a body is present: a write with nothing to say carries none. JSON, or under
		// /api/v1 JSON:API's, which a form can no more send, and which /api/v1 holds to the
		// letter. A picture is sent as itself, which a form can send as well, and is let in by a
		// session or a token like everything else.
		ct := r.Header.Get("Content-Type")
		picture := (r.URL.Path == "/api/media" || r.URL.Path == "/api/v1/media") &&
			(strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "video/"))
		if r.ContentLength != 0 && !isJSON(ct) && !(isV1(r) && mediaIs(ct, MediaType)) && !picture {
			want := "application/json"
			if isV1(r) {
				want = MediaType
			}
			refuseFor(w, r, http.StatusUnsupportedMediaType, CodeUnsupportedMediaType, "Send "+want+".")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// mediaIs is whether a Content-Type names this media type, whatever its parameters.
func mediaIs(ct, mt string) bool {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.TrimSpace(ct) == mt
}

// decode reads a JSON body into v, refusing anything it does not recognize: a caller's typo'd
// field is a refusal saying so rather than an ignored intention.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	// MaxBytesReader rather than LimitReader: a limit that cuts the body short silently reads as
	// JSON that ends early. Hitting this limit says so.
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, bodyMax))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var over *http.MaxBytesError
		if errors.As(err, &over) {
			refuse(w, http.StatusRequestEntityTooLarge, CodeBodyTooLarge, fmt.Sprintf("That request body is over %d MB.", bodyMax>>20))
			return false
		}
		refuse(w, http.StatusBadRequest, CodeInvalid, "That request body is not the JSON this expects: "+err.Error())
		return false
	}
	return true
}

// fail maps a store error onto a status and a code, in the one place that does.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		refuse(w, http.StatusNotFound, CodeNotFound, sentence(err, "There is no such thing."))
	case errors.Is(err, store.ErrChanged):
		refuse(w, http.StatusConflict, CodeChanged, sentence(err, "That was changed since it was read."))
	case errors.Is(err, store.ErrConflict):
		refuse(w, http.StatusConflict, CodeConflict, sentence(err, "That already exists."))
	case errors.Is(err, store.ErrInvalid):
		refuse(w, http.StatusBadRequest, CodeInvalid, sentence(err, "That request is not valid."))
	case errors.Is(err, context.Canceled):
		// The caller left, or the process is stopping: nobody reads an answer.
	default:
		// An unclassified error is a bug, and the message that reaches the caller deliberately
		// does not say what it was.
		s.log.Error("request failed with an error nothing here explains", "method", r.Method, "path", r.URL.Path, "error", err.Error())
		refuse(w, http.StatusInternalServerError, CodeInternal, "Something went wrong here.")
	}
}

// sentence is the error's own text when it carries one written for a reader.
func sentence(err error, fallback string) string {
	switch msg := err.Error(); msg {
	case "", store.ErrNotFound.Error(), store.ErrConflict.Error(), store.ErrInvalid.Error(), store.ErrChanged.Error():
		return fallback
	default:
		return msg
	}
}

func isJSON(ct string) bool {
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.TrimSpace(ct) == "application/json"
}

// base is the address this is opened at: links and pictures are made with it.
func (s *Server) base() string { return s.cfg.PublicURL.String() }

// clientIP is who sent the request.
//
// X-Forwarded-For is read only from a trusted peer, right to left: each proxy appends who it
// accepted, so the first hop that is not a trusted proxy is the caller, and everything left of it
// is whatever the caller sent. From any other peer it is the caller's own claim, and believing it
// would let a stranger name the address a refusal is logged with.
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return r.RemoteAddr
	}
	peer = peer.Unmap()
	trusted := s.cfg.TrustedProxies
	if !trusted.Trusts(peer) {
		return peer.String()
	}
	client := peer
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		client = hop.Unmap()
		if !trusted.Trusts(client) {
			break
		}
	}
	return client.String()
}
