package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Proxy is the proxio server requests to Meta go through, for an instance where Meta is not
// reachable directly. See https://github.com/reeywhaar/proxio.
type Proxy struct {
	// URL is proxio's address, as https://proxio.example.com.
	URL string
	// Token is a token proxio issued, px_…; never shown again once saved.
	Token string
}

// Proxy reads the instance's, or nil.
func (s *Store) Proxy(ctx context.Context) (*Proxy, error) {
	p := &Proxy{}
	err := s.reader.QueryRowContext(ctx, `SELECT url, token FROM proxy WHERE singleton = 1`).Scan(&p.URL, &p.Token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("proxy: %w", err)
	}
	return p, nil
}

// CompleteProxy checks a proxy as a form gives it, and fills in the saved token where the form
// left it empty: the form is never given the saved one, so it cannot send it back.
func (s *Store) CompleteProxy(ctx context.Context, p Proxy) (Proxy, error) {
	p.URL = strings.TrimSuffix(strings.TrimSpace(p.URL), "/")
	p.Token = strings.TrimSpace(p.Token)
	u, err := url.Parse(p.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return p, Invalid("The proxy's address is a URL, like https://proxio.example.com.")
	}
	if p.Token == "" {
		saved, err := s.Proxy(ctx)
		if err != nil {
			return p, err
		}
		if saved == nil {
			return p, Invalid("Enter the proxy's token.")
		}
		p.Token = saved.Token
	}
	if !strings.HasPrefix(p.Token, "px_") {
		return p, Invalid("A proxio token starts with px_.")
	}
	return p, nil
}

// SetProxy saves the instance's proxy. An empty token keeps the saved one.
func (s *Store) SetProxy(ctx context.Context, p Proxy) (Proxy, error) {
	p, err := s.CompleteProxy(ctx, p)
	if err != nil {
		return p, err
	}
	_, err = s.writer.ExecContext(ctx,
		`INSERT INTO proxy (singleton, url, token) VALUES (1, ?, ?)
		 ON CONFLICT (singleton) DO UPDATE SET url = excluded.url, token = excluded.token`, p.URL, p.Token)
	if err != nil {
		return p, fmt.Errorf("set proxy: %w", err)
	}
	return p, nil
}

// DeleteProxy forgets it: requests to Meta go out directly again.
func (s *Store) DeleteProxy(ctx context.Context) error {
	_, err := s.writer.ExecContext(ctx, `DELETE FROM proxy WHERE singleton = 1`)
	return err
}
