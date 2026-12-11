// Package cli is the command line: the server, the question a container's health check asks of
// it, and the users, for whoever has a shell on the server and nobody who can sign in.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"publicio/internal/api"
	"publicio/internal/app"
	"publicio/internal/config"
	"publicio/internal/instagram"
	"publicio/internal/media"
	"publicio/internal/notify"
	"publicio/internal/publish"
	"publicio/internal/store"
)

const usage = `usage: publicio <command>

  serve                run the server
  healthcheck          ask the running server whether it is well
  version              print the version this binary was built from
  user list               list the users
  user invite             print a link that makes a user, good once for a day
  user reset <username>   print a link for that user to set a new password from, good once for a day
`

// Execute runs the command line and returns a process exit code.
func Execute(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	var err error
	switch {
	case args[0] == "serve" && len(args) == 1:
		err = serve()
	case args[0] == "healthcheck" && len(args) == 1:
		err = healthcheck()
	case args[0] == "version" && len(args) == 1:
		fmt.Println(app.Version)
	case args[0] == "user":
		err = user(args[1:])
	case args[0] == "help" || args[0] == "-h" || args[0] == "--help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, app.Name+":", err)
		return 1
	}
	return 0
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// JSON, so a line is a record a collector reads field by field.
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel, ReplaceAttr: readable}))

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := firstRun(ctx, cfg, st, log); err != nil {
		return err
	}
	if cfg.PublicURL.Scheme != "https" {
		log.Warn("the public url is http: the session cookie goes without Secure, and Instagram fetches pictures only over https", "url", cfg.PublicURL.String())
	}
	if !cfg.Instagram.Configured() {
		log.Warn("no Instagram app: accounts cannot be connected until PUBLICIO_INSTAGRAM_APP_ID, PUBLICIO_INSTAGRAM_APP_SECRET and PUBLICIO_INSTAGRAM_CONFIG_ID are set")
	}

	spa, err := api.NewSPA(bundle(log))
	if err != nil {
		return err
	}
	lib, err := media.Open(cfg.DataDir, st)
	if err != nil {
		return err
	}
	base := cfg.PublicURL.String()
	mailer := notify.New(st, log, base)
	ig := instagram.New(cfg.Instagram, base+"/oauth/instagram/callback")
	// Saved under Settings, for an instance where Meta is not reachable directly.
	if p, err := st.Proxy(ctx); err != nil {
		return err
	} else if p != nil {
		if err := ig.SetProxy(p.URL, p.Token); err != nil {
			log.Warn("the saved proxy is not used", "error", err.Error())
		} else {
			log.Info("requests to Meta go through a proxy", "proxy", p.URL)
		}
	}
	publisher := publish.New(st, ig, lib, mailer, base, log)
	srv := &http.Server{
		Addr:              app.ListenAddr,
		Handler:           api.New(cfg, log, st, spa, lib, mailer, ig, publisher),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Waited on below, so nothing is still writing when the database closes.
	var background sync.WaitGroup
	background.Go(func() { publisher.Run(ctx) })
	background.Go(func() { sweep(ctx, st, lib, log) })

	errc := make(chan error, 1)
	go func() {
		log.Info("publicio started", "addr", app.ListenAddr, "version", app.Version,
			"url", base, "data", cfg.DataDir, "instagram", cfg.Instagram.Configured())
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		stop()
		background.Wait()
		mailer.Wait()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		// Bounded, or one slow request costs the full kill timeout every deploy.
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		log.Info("publicio stopping")
		err := srv.Shutdown(shutdown)
		background.Wait()
		mailer.Wait()
		return err
	}
}

// firstRun logs an invitation when nobody can sign in: a new data directory. Every start makes a
// new one, and the one before stops working. The one place a link is logged: the only way into a
// new instance is somebody with its log.
func firstRun(ctx context.Context, cfg *config.Config, st *store.Store, log *slog.Logger) error {
	can, err := st.CanSignIn(ctx)
	if err != nil || can {
		return err
	}
	token, link, err := st.Invite(ctx, 0)
	if err != nil {
		return err
	}
	log.Info("nobody can sign in yet: open this link to make the first user",
		"link", cfg.PublicURL.String()+"/password#"+token, "expires", link.ExpiresAt.Format(time.RFC3339))
	return nil
}

// bundle is the built frontend: the image's, or a checkout's own web/dist. Neither is the
// placeholder page, said once at startup.
func bundle(log *slog.Logger) fs.FS {
	for _, dir := range []string{app.WebDir, "web/dist"} {
		if _, err := os.Stat(dir); err == nil {
			return os.DirFS(dir)
		}
	}
	log.Warn("no web directory: browsers get the placeholder page instead of the app", "dir", app.WebDir)
	return nil
}

// sweep deletes what is already unusable every hour: lapsed sessions, links and agents' tokens,
// and pictures no post kept.
func sweep(ctx context.Context, st *store.Store, lib *media.Library, log *slog.Logger) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		for what, f := range map[string]func(context.Context) (int64, error){
			"sessions": st.SweepSessions, "links": st.SweepLinks, "agent tokens": st.SweepTokens,
			"pictures": func(ctx context.Context) (int64, error) { n, err := lib.Sweep(ctx); return int64(n), err },
		} {
			if n, err := f(ctx); err != nil && ctx.Err() == nil {
				log.Error("what lapsed could not be swept", "what", what, "error", err.Error())
			} else if n > 0 {
				log.Info("swept what lapsed", "what", what, "count", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// readable writes a duration as one reads it, "1.2s", rather than as a count of nanoseconds.
func readable(_ []string, a slog.Attr) slog.Attr {
	if a.Value.Kind() == slog.KindDuration {
		return slog.String(a.Key, a.Value.Duration().String())
	}
	return a
}

// healthcheck is what HEALTHCHECK runs: a second process asking the first, so the image needs
// no HTTP client and a wedged server fails it.
func healthcheck() error {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://127.0.0.1" + app.ListenAddr + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %s", resp.Status)
	}
	return nil
}

// user answers the user commands, on the database the server has open: SQLite's WAL lets two
// processes share it.
func user(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	show := func(token string, l store.Link, err error) error {
		if err != nil {
			return err
		}
		fmt.Printf("%s/password#%s\n\nIt works once, until %s.\n", cfg.PublicURL, token, l.ExpiresAt.Format(time.RFC1123))
		return nil
	}

	switch {
	case len(args) == 1 && args[0] == "list":
		users, err := st.Users(ctx)
		if err != nil {
			return err
		}
		for _, u := range users {
			fmt.Printf("%s\t%s\n", u.Username, u.Email)
		}
		return nil
	case len(args) == 1 && args[0] == "invite":
		return show(st.Invite(ctx, 0))
	case len(args) == 2 && args[0] == "reset":
		u, err := st.UserNamed(ctx, args[1])
		if err != nil {
			return err
		}
		return show(st.ResetLink(ctx, u.ID, 0))
	}
	return errors.New(strings.TrimSpace(usage[strings.Index(usage, "  user list"):]))
}
