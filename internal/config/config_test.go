package config

import (
	"strings"
	"testing"
)

func env(t *testing.T, kv map[string]string) {
	t.Helper()
	for _, k := range []string{PublicURLEnv, DataDirEnv, LogLevelEnv, TrustedProxiesEnv,
		InstagramAppIDEnv, InstagramAppSecretEnv, InstagramConfigIDEnv, InstagramStandInEnv, InstagramStandInSignInEnv} {
		t.Setenv(k, kv[k])
	}
}

func TestTheLeastItStartsWithIsTheAddress(t *testing.T) {
	env(t, map[string]string{PublicURLEnv: "https://Publicio.Example.com/"})
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicURL.String() != "https://publicio.example.com" || !cfg.Secure || cfg.Instagram.Configured() {
		t.Fatalf("got %+v", cfg)
	}
}

func TestAnAppIsConfiguredWithItsSecretAndItsConfiguration(t *testing.T) {
	env(t, map[string]string{
		PublicURLEnv: "https://publicio.example.com", InstagramAppIDEnv: " 123 ", InstagramAppSecretEnv: "s",
		InstagramConfigIDEnv: "456",
	})
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if ig := cfg.Instagram; !ig.Configured() || ig.AppID != "123" || ig.ConfigID != "456" ||
		!strings.HasPrefix(ig.AuthorizeURL, "https://www.facebook.com/") || !strings.HasPrefix(ig.GraphURL, "https://graph.facebook.com") {
		t.Fatalf("got %+v", ig)
	}
}

func TestAnAppIsRefusedWithoutItsSecretOrItsConfiguration(t *testing.T) {
	for name, kv := range map[string]map[string]string{
		"an app with no secret":        {InstagramAppIDEnv: "123", InstagramConfigIDEnv: "456"},
		"an app with no configuration": {InstagramAppIDEnv: "123", InstagramAppSecretEnv: "s"},
		"a configuration alone":        {InstagramConfigIDEnv: "456"},
	} {
		t.Run(name, func(t *testing.T) {
			kv[PublicURLEnv] = "https://publicio.example.com"
			env(t, kv)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "come together") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestAMalformedSettingIsNamedInTheRefusal(t *testing.T) {
	for name, c := range map[string]struct {
		kv   map[string]string
		says string
	}{
		"a path":    {map[string]string{PublicURLEnv: "https://example.com/publicio"}, "path"},
		"an app id": {map[string]string{InstagramAppIDEnv: "abc", InstagramAppSecretEnv: "s", InstagramConfigIDEnv: "456"}, InstagramAppIDEnv},
		"a level":   {map[string]string{LogLevelEnv: "loud"}, LogLevelEnv},
	} {
		t.Run(name, func(t *testing.T) {
			if c.kv[PublicURLEnv] == "" {
				c.kv[PublicURLEnv] = "https://publicio.example.com"
			}
			env(t, c.kv)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("got %v, want it to name %s", err, c.says)
			}
		})
	}
}
