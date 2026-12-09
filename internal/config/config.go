// Package config is the environment, parsed once. See README.md.
package config

import (
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strings"

	"publicio/internal/app"
)

// Environment variables read by this package.
const (
	// PublicURLEnv is the address a browser opens, and the one Instagram fetches a post's
	// pictures from and sends a browser back to after connecting an account.
	PublicURLEnv = "PUBLICIO_PUBLIC_URL"

	// DataDirEnv is where publicio.db and the pictures live.
	DataDirEnv = "PUBLICIO_DATA_DIR"

	// LogLevelEnv sets the slog level: debug, info, warn or error.
	LogLevelEnv = "PUBLICIO_LOG_LEVEL"

	// TrustedProxiesEnv is whose X-Forwarded-For is believed: addresses and ranges, "private"
	// for the private and loopback ranges, or "none". Unset, "private".
	TrustedProxiesEnv = "PUBLICIO_TRUSTED_PROXIES"

	// InstagramAppIDEnv and InstagramAppSecretEnv are the Meta app's own, from its App settings,
	// Basic; InstagramConfigIDEnv is its Unified Login configuration's, from Instagram, API setup
	// with Unified login. All three or none: without them, nothing can be connected.
	InstagramAppIDEnv     = "PUBLICIO_INSTAGRAM_APP_ID"
	InstagramAppSecretEnv = "PUBLICIO_INSTAGRAM_APP_SECRET"
	InstagramConfigIDEnv  = "PUBLICIO_INSTAGRAM_CONFIG_ID"

	// InstagramStandInEnv points Instagram's addresses at a stand-in, the one dev/instagram runs,
	// for running from a checkout with no Meta app: where publicio reaches it, and, in
	// InstagramStandInSignInEnv, where a browser is sent to sign in, when that is another.
	InstagramStandInEnv       = "PUBLICIO_INSTAGRAM_STAND_IN"
	InstagramStandInSignInEnv = "PUBLICIO_INSTAGRAM_STAND_IN_SIGN_IN"
)

// DefaultDataDir is where the image expects the volume.
const DefaultDataDir = "/data"

// Config is everything the process was told at startup.
type Config struct {
	// PublicURL is normalized: lowercased, no trailing slash, no path, query or fragment.
	PublicURL *url.URL

	DataDir  string
	LogLevel slog.Level

	// Secure is PublicURL being https, derived once rather than at each Set-Cookie.
	Secure bool

	// TrustedProxies are the peers whose X-Forwarded-For says who the caller is.
	TrustedProxies Proxies

	Instagram Instagram
}

// Instagram is the Meta app accounts are connected through, and its Unified Login
// configuration, which says what a connection is allowed and for how long.
type Instagram struct {
	AppID     string
	AppSecret string
	ConfigID  string
	// The addresses, Meta's or a stand-in's in tests.
	AuthorizeURL string
	TokenURL     string
	GraphURL     string
}

// Configured reports whether there is an app to connect accounts through.
func (i Instagram) Configured() bool { return i.AppID != "" && i.AppSecret != "" && i.ConfigID != "" }

// Proxies are the addresses a request may come through and still name its caller.
type Proxies []netip.Prefix

// Trusts reports whether addr is one of them.
func (p Proxies) Trusts(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, prefix := range p {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// private is what "private" stands for: where a proxy on the same host or Docker network
// connects from.
var private = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7", "127.0.0.0/8", "::1/128"}

// ParseProxies reads a list of addresses, ranges, "private" and "none", split by commas or spaces.
func ParseProxies(raw string) (Proxies, error) {
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	var out Proxies
	for _, f := range fields {
		switch {
		case f == "none":
			if len(fields) > 1 {
				return nil, fmt.Errorf("%s: \"none\" goes alone, not with %q", TrustedProxiesEnv, raw)
			}
			return Proxies{}, nil
		case f == "private":
			for _, r := range private {
				out = append(out, netip.MustParsePrefix(r))
			}
		case strings.Contains(f, "/"):
			prefix, err := netip.ParsePrefix(f)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not a range", TrustedProxiesEnv, f)
			}
			out = append(out, prefix.Masked())
		default:
			addr, err := netip.ParseAddr(f)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not an address, a range, \"private\" or \"none\"", TrustedProxiesEnv, f)
			}
			addr = addr.Unmap()
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return out, nil
}

// Load reads the environment. Errors are written for somebody looking at a container that
// refused to start.
func Load() (*Config, error) {
	raw := strings.TrimSpace(os.Getenv(PublicURLEnv))
	if raw == "" {
		return nil, fmt.Errorf("%s is required: set it to the address you open in a browser, e.g. https://publicio.example.com", PublicURLEnv)
	}
	public, err := parsePublicURL(raw)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		PublicURL: public,
		DataDir:   DefaultDataDir,
		LogLevel:  slog.LevelInfo,
		Secure:    public.Scheme == "https",
		Instagram: Instagram{
			AppID:        strings.TrimSpace(os.Getenv(InstagramAppIDEnv)),
			AppSecret:    strings.TrimSpace(os.Getenv(InstagramAppSecretEnv)),
			ConfigID:     strings.TrimSpace(os.Getenv(InstagramConfigIDEnv)),
			AuthorizeURL: app.InstagramAuthorize,
			TokenURL:     app.InstagramToken,
			GraphURL:     app.InstagramGraph,
		},
	}
	if dir := strings.TrimSpace(os.Getenv(DataDirEnv)); dir != "" {
		cfg.DataDir = dir
	}
	proxies := strings.TrimSpace(os.Getenv(TrustedProxiesEnv))
	if proxies == "" {
		proxies = "private"
	}
	if cfg.TrustedProxies, err = ParseProxies(proxies); err != nil {
		return nil, err
	}

	if at := strings.TrimSuffix(strings.TrimSpace(os.Getenv(InstagramStandInEnv)), "/"); at != "" {
		signIn := strings.TrimSuffix(strings.TrimSpace(os.Getenv(InstagramStandInSignInEnv)), "/")
		if signIn == "" {
			signIn = at
		}
		cfg.Instagram = Instagram{
			AppID: "1234567890", AppSecret: "stand-in", ConfigID: "1234567890", AuthorizeURL: signIn + "/dialog/oauth",
			TokenURL: at + "/" + app.GraphVersion + "/oauth/access_token", GraphURL: at,
		}
	}
	ig := cfg.Instagram
	if set := (ig.AppID != "") && (ig.AppSecret != "") && (ig.ConfigID != ""); !set && ig.AppID+ig.AppSecret+ig.ConfigID != "" {
		return nil, fmt.Errorf("%s, %s and %s come together: the Meta app's ID and secret from its App settings, "+
			"and its configuration's ID from Instagram, API setup with Unified login", InstagramAppIDEnv, InstagramAppSecretEnv, InstagramConfigIDEnv)
	}
	if ig.AppID != "" && strings.Trim(ig.AppID, "0123456789") != "" {
		return nil, fmt.Errorf("%s is %q, and it is a number: the App ID in the Meta app's App settings, Basic", InstagramAppIDEnv, ig.AppID)
	}

	// A startup error rather than a fall back to info: a level that quietly works is one
	// nobody finds until the log lacks what they came for.
	if v := strings.TrimSpace(os.Getenv(LogLevelEnv)); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(strings.ToLower(v))); err != nil {
			return nil, fmt.Errorf("%s: %q is not a level (debug, info, warn, error)", LogLevelEnv, v)
		}
	}
	return cfg, nil
}

// parsePublicURL validates and normalizes.
//
// A trailing slash is trimmed: it is the commonest way to write one down. A path is refused —
// this serves from the root, and a prefix would produce links that half work.
func parsePublicURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %q is not a URL: %w", PublicURLEnv, raw, err)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%s: %q needs an http:// or https:// scheme", PublicURLEnv, raw)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("%s: %q names no host", PublicURLEnv, raw)
	}
	u.Host = strings.ToLower(u.Host)
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%s: %q should be a scheme and a host, with no query or fragment", PublicURLEnv, raw)
	}
	if p := strings.Trim(u.Path, "/"); p != "" {
		return nil, fmt.Errorf("%s: %q has a path in it, and this serves from the root", PublicURLEnv, raw)
	}
	u.Path = ""
	u.User = nil
	return u, nil
}
