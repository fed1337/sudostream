package oidc

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func testOIDCConfig(issuerURL string) Config {
	return Config{
		Enabled:      true,
		IssuerURL:    issuerURL,
		IssuerName:   "Test IdP",
		ClientID:     "sudostream",
		ClientSecret: "secret",
		BaseURL:      "http://localhost:8080",
		Only:         true,
		AutoRedirect: true,
	}
}

func TestProvider_DegradedUntilDiscovery(t *testing.T) {
	t.Parallel()

	allure.Test(t, "oidc provider stays degraded when issuer is unreachable", func(a *allure.Context) {
		t := a.T()
		cfg := testOIDCConfig("http://127.0.0.1:1")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		provider, err := NewProvider(ctx, cfg)
		if err != nil {
			t.Fatalf("NewProvider: %v", err)
		}
		if provider.Ready() {
			t.Fatal("expected not ready")
		}

		status := provider.PublicStatus()
		want := PublicStatus{
			Enabled:      true,
			IssuerName:   "Test IdP",
			Only:         true,
			AutoRedirect: true,
		}
		if status != want {
			t.Fatalf("PublicStatus=%+v want %+v", status, want)
		}

		_, err = provider.AuthCodeURL("state", "nonce", "challenge")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("AuthCodeURL err=%v want %v", err, ErrUnavailable)
		}

		_, err = provider.Exchange(ctx, "code", "state", "state", "nonce", "verifier")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("Exchange err=%v want %v", err, ErrUnavailable)
		}

		if _, ok := provider.EndSessionURL("hint", "http://localhost/logout"); ok {
			t.Fatal("EndSessionURL should be false when not ready")
		}
	})
}

func TestProvider_RediscoverMakesReady(t *testing.T) {
	t.Parallel()

	allure.Test(t, "oidc provider becomes ready after successful rediscovery", func(a *allure.Context) {
		t := a.T()

		var issuer string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/.well-known/openid-configuration" {
				http.NotFound(w, r)

				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer":                 issuer,
				"authorization_endpoint": issuer + "/auth",
				"token_endpoint":         issuer + "/token",
				"jwks_uri":               issuer + "/jwks",
				"userinfo_endpoint":      issuer + "/userinfo",
			})
		}))
		defer server.Close()
		issuer = server.URL

		degraded, err := NewProvider(context.Background(), testOIDCConfig("http://127.0.0.1:1"))
		if err != nil {
			t.Fatalf("NewProvider degraded: %v", err)
		}
		if degraded.Ready() {
			t.Fatal("expected degraded provider")
		}

		degraded.cfg = testOIDCConfig(issuer)
		err = degraded.discover(context.Background())
		if err != nil {
			t.Fatalf("discover: %v", err)
		}
		if !degraded.Ready() {
			t.Fatal("expected ready after discover")
		}

		authURL, err := degraded.AuthCodeURL("state", "nonce", "challenge")
		if err != nil {
			t.Fatalf("AuthCodeURL: %v", err)
		}
		if authURL == "" {
			t.Fatal("expected non-empty auth URL")
		}
	})
}

func TestNewProvider_InvalidConfigStillFails(t *testing.T) {
	t.Parallel()

	allure.Test(t, "oidc NewProvider fails fast on invalid env config", func(a *allure.Context) {
		t := a.T()
		_, err := NewProvider(context.Background(), Config{
			Enabled:      true,
			ClientID:     "id",
			ClientSecret: "secret",
			BaseURL:      "http://localhost:8080",
		})
		if err == nil {
			t.Fatal("expected validation error")
		}
	})
}
