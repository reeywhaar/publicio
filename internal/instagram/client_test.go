package instagram_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"publicio/internal/instagram"
	"publicio/internal/instagram/standin"
)

func TestTheSignInNamesTheConfigurationAndAsksAfresh(t *testing.T) {
	ig := standin.New()
	defer ig.Close()
	at, err := url.Parse(instagram.New(ig.Config(), "https://publicio.example.com/oauth/instagram/callback").AuthorizeURL("a state"))
	if err != nil {
		t.Fatal(err)
	}
	q := at.Query()
	for k, want := range map[string]string{
		"client_id": ig.Config().AppID, "config_id": ig.Config().ConfigID, "response_type": "code",
		"state": "a state", "prompt": "login", "redirect_uri": "https://publicio.example.com/oauth/instagram/callback",
	} {
		if q.Get(k) != want {
			t.Fatalf("%s is %q, want %q, in %s", k, q.Get(k), want, at)
		}
	}
	if q.Has("scope") {
		t.Fatalf("a scope, which is the configuration's to say: %s", at)
	}
}

func TestACodeBecomesATokenForEveryAccountShared(t *testing.T) {
	ig := standin.New()
	defer ig.Close()
	c := instagram.New(ig.Config(), "https://publicio.example.com/oauth/instagram/callback")
	// The stand-in's code is the accounts the sign-in shared.
	tok, err := c.Exchange(context.Background(), standin.Username+",second.studio")
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken == "" || !tok.ExpiresAt.IsZero() {
		t.Fatalf("a token that does not run out: %+v", tok)
	}
	list, err := c.Accounts(context.Background(), tok.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].UserID != standin.UserID || list[0].Username != standin.Username ||
		list[1].Username != "second.studio" || list[1].UserID == "" || list[1].UserID == list[0].UserID {
		t.Fatalf("accounts: %+v", list)
	}

	ig.ExpiresIn = 3600
	tok, err = c.Exchange(context.Background(), standin.Username)
	if err != nil || tok.ExpiresAt.IsZero() {
		t.Fatalf("a token a configuration gives for an hour: %+v %v", tok, err)
	}
}

func TestARevokedTokenIsToldFromInstagramBeingBusy(t *testing.T) {
	ig := standin.New()
	defer ig.Close()
	c := instagram.New(ig.Config(), "")
	ig.Kill("dead")
	_, err := c.Profile(context.Background(), "dead", standin.UserID)
	var e *instagram.Error
	if !errors.As(err, &e) || !e.TokenDead() || e.Retryable() {
		t.Fatalf("a dead token: %v", err)
	}
	ig.Fail("profile", 2)
	_, err = c.Profile(context.Background(), "alive", standin.UserID)
	if instagram.TokenDead(err) || !instagram.Retryable(err) {
		t.Fatalf("Instagram busy: %v", err)
	}
	if _, err := c.Exchange(context.Background(), ""); err == nil || !strings.Contains(err.Error(), "code") {
		t.Fatalf("no code: %v", err)
	}
}

func TestAnAccountKeepsItsIdInAStandInStartedAfresh(t *testing.T) {
	idIn := func(account string) string {
		ig := standin.New()
		defer ig.Close()
		c := instagram.New(ig.Config(), "https://publicio.example.com/oauth/instagram/callback")
		tok, err := c.Exchange(context.Background(), account)
		if err != nil {
			t.Fatal(err)
		}
		list, err := c.Accounts(context.Background(), tok.AccessToken)
		if err != nil || len(list) != 1 {
			t.Fatalf("%v %v", list, err)
		}
		return list[0].UserID
	}
	first, again := idIn("second.studio"), idIn("second.studio")
	if first != again {
		t.Fatalf("one account is %s, then %s after a restart", first, again)
	}
	if other := idIn("third.studio"); other == first {
		t.Fatalf("two accounts share the id %s", other)
	}
}

func TestEveryRequestGoesThroughProxioWhenOneIsSet(t *testing.T) {
	ig := standin.New()
	defer ig.Close()
	px := standin.NewProxio("px_secret")
	defer px.Close()
	c := instagram.New(ig.Config(), "https://publicio.example.com/oauth/instagram/callback")

	if err := c.TryProxy(context.Background(), px.URL, "px_secret"); err != nil {
		t.Fatalf("a proxy that works: %v", err)
	}
	if err := c.TryProxy(context.Background(), px.URL, "px_wrong"); err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("a token it does not take: %v", err)
	}

	if err := c.SetProxy(px.URL, "px_secret"); err != nil {
		t.Fatal(err)
	}
	before := px.Relayed.Load()
	tok, err := c.Exchange(context.Background(), standin.Username)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Accounts(context.Background(), tok.AccessToken); err != nil {
		t.Fatal(err)
	}
	if n := px.Relayed.Load() - before; n < 3 {
		t.Fatalf("%d requests went through the proxy", n)
	}

	px.Down.Store(true)
	_, err = c.Profile(context.Background(), tok.AccessToken, standin.UserID)
	var e *instagram.Error
	if !errors.As(err, &e) || !e.Proxy || !e.Retryable() || e.TokenDead() || !strings.HasPrefix(err.Error(), "Proxy: ") {
		t.Fatalf("the proxy unable to reach Instagram: %v", err)
	}

	c.ClearProxy()
	relayed := px.Relayed.Load()
	if _, err := c.Profile(context.Background(), tok.AccessToken, standin.UserID); err != nil || px.Relayed.Load() != relayed {
		t.Fatalf("with no proxy: %v, relayed %d more", err, px.Relayed.Load()-relayed)
	}
}
