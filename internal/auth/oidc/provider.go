//nolint:funcorder // helpers stay near Exchange for readability
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

var (
	// ErrDisabled is returned when OIDC is not configured/enabled.
	ErrDisabled = errors.New("oidc disabled")
	// ErrUnavailable is returned when OIDC is enabled but issuer discovery has not succeeded yet.
	ErrUnavailable = errors.New("oidc temporarily unavailable")
	// ErrInvalidState is returned when the OAuth state cookie does not match.
	ErrInvalidState = errors.New("oidc invalid state")
	// ErrMissingCode is returned when the callback lacks an authorization code.
	ErrMissingCode = errors.New("oidc missing authorization code")
	// ErrMissingIDToken is returned when the token response has no id_token.
	ErrMissingIDToken = errors.New("oidc missing id_token")
	// ErrNonceMismatch is returned when the ID token nonce does not match.
	ErrNonceMismatch = errors.New("oidc nonce mismatch")
)

const (
	pkceVerifierBytes  = 32
	stateNonceBytes    = 24
	warmupInitialDelay = 2 * time.Second
	warmupMaxDelay     = time.Minute
)

// Provider is an OIDC relying-party client (discovery + code exchange + verify).
// Discovery may complete asynchronously via StartWarmup; SSO use fails with ErrUnavailable until ready.
type Provider struct {
	cfg Config

	mu       sync.RWMutex
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    oauth2.Config
	ready    bool
}

// NewProvider validates config and builds an RP client. Issuer discovery is best-effort:
// failure leaves the provider degraded (PublicStatus still reflects env) instead of failing construct.
func NewProvider(ctx context.Context, cfg Config) (*Provider, error) {
	err := cfg.Validate()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return nil, ErrDisabled
	}

	provider := &Provider{cfg: cfg}
	discoverErr := provider.discover(ctx)
	if discoverErr != nil {
		slog.Warn("oidc discovery not ready at startup",
			"issuer", cfg.IssuerURL,
			"err", discoverErr,
		)
	}

	return provider, nil
}

// Ready reports whether issuer discovery has succeeded.
func (p *Provider) Ready() bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()

	return p.ready
}

// StartWarmup retries issuer discovery in the background until success or ctx cancel.
// No-op when already ready. Safe to call once after NewProvider.
func (p *Provider) StartWarmup(ctx context.Context) {
	if p == nil || p.Ready() {
		return
	}
	go p.warmupLoop(ctx)
}

func (p *Provider) warmupLoop(ctx context.Context) {
	delay := warmupInitialDelay
	for attempt := 1; ; attempt++ {
		err := p.discover(ctx)
		if err == nil {
			slog.Info("oidc discovery ready",
				"issuer", p.cfg.IssuerURL,
				"attempt", attempt,
			)

			return
		}
		slog.Warn("oidc discovery not ready, retrying",
			"attempt", attempt,
			"issuer", p.cfg.IssuerURL,
			"err", err,
		)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay *= 2
		if delay > warmupMaxDelay {
			delay = warmupMaxDelay
		}
	}
}

func (p *Provider) discover(ctx context.Context) error {
	p.mu.RLock()
	if p.ready {
		p.mu.RUnlock()

		return nil
	}
	p.mu.RUnlock()

	issuer := strings.TrimRight(strings.TrimSpace(p.cfg.IssuerURL), "/")
	ctx = oidcHTTPContext(ctx, p.cfg.InsecureSkipVerify)
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return fmt.Errorf("oidc discover %s: %w", issuer, err)
	}

	oauthCfg := oauth2.Config{
		ClientID:     strings.TrimSpace(p.cfg.ClientID),
		ClientSecret: p.cfg.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  p.cfg.RedirectURI(),
		Scopes:       p.cfg.Scopes(),
	}
	verifier := provider.Verifier(&oidc.Config{ClientID: oauthCfg.ClientID})

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ready {
		return nil
	}
	p.provider = provider
	p.verifier = verifier
	p.oauth = oauthCfg
	p.ready = true

	return nil
}

// Config returns the loaded RP config.
func (p *Provider) Config() Config {
	if p == nil {
		return Config{}
	}

	return p.cfg
}

// PublicStatus returns FE-safe flags.
func (p *Provider) PublicStatus() PublicStatus {
	if p == nil {
		return PublicStatus{}
	}

	return p.cfg.Public()
}

// AuthCodeURL builds the authorize URL for the given state, nonce, and PKCE challenge.
func (p *Provider) AuthCodeURL(state, nonce, codeChallenge string) (string, error) {
	if p == nil || !p.cfg.Enabled {
		return "", ErrDisabled
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.ready {
		return "", ErrUnavailable
	}

	return p.oauth.AuthCodeURL(
		state,
		oauth2.SetAuthURLParam("nonce", nonce),
		oauth2.SetAuthURLParam("code_challenge", codeChallenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	), nil
}

// ExchangeResult is the verified identity after code exchange.
type ExchangeResult struct {
	Issuer        string
	Subject       string
	Email         string
	EmailVerified bool
	Username      string
	DisplayName   string
	Groups        []string
	RawIDToken    string
	Claims        map[string]any
}

type discoveredClient struct {
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	discovered *oidc.Provider
}

func (p *Provider) snapshotClient() (discoveredClient, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.ready {
		return discoveredClient{}, ErrUnavailable
	}

	return discoveredClient{
		oauth:      p.oauth,
		verifier:   p.verifier,
		discovered: p.provider,
	}, nil
}

// Exchange verifies state, exchanges the code with PKCE, and validates the ID token.
func (p *Provider) Exchange(
	ctx context.Context,
	code, expectedState, gotState, nonce, codeVerifier string,
) (ExchangeResult, error) {
	err := p.validateCallback(code, expectedState, gotState)
	if err != nil {
		return ExchangeResult{}, err
	}

	client, err := p.snapshotClient()
	if err != nil {
		return ExchangeResult{}, err
	}

	ctx = oidcHTTPContext(ctx, p.cfg.InsecureSkipVerify)
	token, idToken, rawIDToken, err := exchangeAndVerifyIDToken(ctx, client, code, codeVerifier, nonce)
	if err != nil {
		return ExchangeResult{}, err
	}

	result, err := p.exchangeResultFromIDToken(idToken, rawIDToken)
	if err != nil {
		return ExchangeResult{}, err
	}

	// Authelia 4.39+ (and many IdPs) keep email/profile/groups on UserInfo, not the ID token.
	err = p.mergeUserInfoClaims(ctx, client.discovered, token, &result)
	if err != nil {
		return ExchangeResult{}, err
	}

	return result, nil
}

func exchangeAndVerifyIDToken(
	ctx context.Context,
	client discoveredClient,
	code, codeVerifier, nonce string,
) (*oauth2.Token, *oidc.IDToken, string, error) {
	token, err := client.oauth.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", codeVerifier))
	if err != nil {
		return nil, nil, "", fmt.Errorf("oidc token exchange: %w", err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, nil, "", ErrMissingIDToken
	}

	idToken, err := client.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, nil, "", fmt.Errorf("verify id_token: %w", err)
	}
	if nonce != "" && idToken.Nonce != nonce {
		return nil, nil, "", ErrNonceMismatch
	}

	return token, idToken, rawIDToken, nil
}

func (p *Provider) validateCallback(code, expectedState, gotState string) error {
	if p == nil || !p.cfg.Enabled {
		return ErrDisabled
	}
	if strings.TrimSpace(code) == "" {
		return ErrMissingCode
	}
	if expectedState == "" || gotState == "" || !secureEqual(expectedState, gotState) {
		return ErrInvalidState
	}

	return nil
}

func (p *Provider) exchangeResultFromIDToken(
	idToken *oidc.IDToken,
	rawIDToken string,
) (ExchangeResult, error) {
	var claims map[string]any
	err := idToken.Claims(&claims)
	if err != nil {
		return ExchangeResult{}, fmt.Errorf("parse id_token claims: %w", err)
	}

	email := claimString(claims, "email")

	return ExchangeResult{
		Issuer:        idToken.Issuer,
		Subject:       idToken.Subject,
		Email:         strings.TrimSpace(strings.ToLower(email)),
		EmailVerified: claimBool(claims, "email_verified"),
		Username:      resolveUsername(claims, p.cfg.UsernameClaimName(), email, idToken.Subject),
		DisplayName:   resolveDisplayName(claims),
		Groups:        claimStringSlice(claims, "groups"),
		RawIDToken:    rawIDToken,
		Claims:        claims,
	}, nil
}

func (p *Provider) mergeUserInfoClaims(
	ctx context.Context,
	discovered *oidc.Provider,
	token *oauth2.Token,
	result *ExchangeResult,
) error {
	userInfo, err := discovered.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		// Some IdPs omit UserInfo; keep ID-token claims when already complete.
		if result.Email != "" {
			return nil
		}

		return fmt.Errorf("oidc userinfo: %w", err)
	}

	var claims map[string]any
	err = userInfo.Claims(&claims)
	if err != nil {
		return fmt.Errorf("parse userinfo claims: %w", err)
	}
	if result.Claims == nil {
		result.Claims = map[string]any{}
	}
	maps.Copy(result.Claims, claims)

	if email := claimString(claims, "email"); email != "" {
		result.Email = strings.TrimSpace(strings.ToLower(email))
	}
	if _, ok := claims["email_verified"]; ok {
		result.EmailVerified = claimBool(claims, "email_verified")
	}
	if groups := claimStringSlice(claims, "groups"); len(groups) > 0 {
		result.Groups = groups
	}
	result.Username = resolveUsername(
		result.Claims,
		p.cfg.UsernameClaimName(),
		result.Email,
		result.Subject,
	)
	if displayName := resolveDisplayName(result.Claims); displayName != "" {
		result.DisplayName = displayName
	}

	return nil
}

func resolveUsername(claims map[string]any, usernameClaim, email, subject string) string {
	username := claimString(claims, usernameClaim)
	if username == "" {
		username = claimString(claims, "preferred_username")
	}
	if username == "" {
		username = email
	}
	if username == "" {
		username = subject
	}

	return username
}

// resolveDisplayName prefers the OIDC profile "name" claim (Authelia displayname).
func resolveDisplayName(claims map[string]any) string {
	name := strings.TrimSpace(claimString(claims, "name"))
	if name != "" {
		return name
	}

	return strings.TrimSpace(claimString(claims, "given_name"))
}

// EndSessionURL builds an RP-initiated logout URL when the IdP advertises one.
func (p *Provider) EndSessionURL(idTokenHint, postLogoutRedirectURI string) (string, bool) {
	if p == nil {
		return "", false
	}

	p.mu.RLock()
	discovered := p.provider
	ready := p.ready
	clientID := p.cfg.ClientID
	p.mu.RUnlock()
	if !ready || discovered == nil {
		return "", false
	}

	//nolint:tagliatelle // OIDC discovery document uses snake_case keys.
	var discovery struct {
		EndSessionEndpoint string `json:"end_session_endpoint"`
	}
	err := discovered.Claims(&discovery)
	if err != nil || discovery.EndSessionEndpoint == "" {
		return "", false
	}

	endpoint, err := url.Parse(discovery.EndSessionEndpoint)
	if err != nil {
		return "", false
	}
	query := endpoint.Query()
	if idTokenHint != "" {
		query.Set("id_token_hint", idTokenHint)
	}
	if postLogoutRedirectURI != "" {
		query.Set("post_logout_redirect_uri", postLogoutRedirectURI)
	}
	if clientID != "" {
		query.Set("client_id", clientID)
	}
	endpoint.RawQuery = query.Encode()

	return endpoint.String(), true
}

func oidcHTTPContext(ctx context.Context, insecureSkipVerify bool) context.Context {
	if !insecureSkipVerify {
		return ctx
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // local Authelia smoke / self-signed IdP only
		},
	}

	return oidc.ClientContext(ctx, &http.Client{Transport: transport})
}

// NewPKCEVerifier returns a high-entropy PKCE code_verifier.
func NewPKCEVerifier() (string, error) {
	buf := make([]byte, pkceVerifierBytes)
	_, err := rand.Read(buf)
	if err != nil {
		return "", fmt.Errorf("pkce verifier: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// PKCEChallengeS256 returns the S256 code_challenge for verifier.
func PKCEChallengeS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// NewState returns a random OAuth state/nonce value.
func NewState() (string, error) {
	buf := make([]byte, stateNonceBytes)
	_, err := rand.Read(buf)
	if err != nil {
		return "", fmt.Errorf("oidc state: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func claimString(claims map[string]any, key string) string {
	raw, ok := claims[key]
	if !ok || raw == nil {
		return ""
	}
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v)
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func claimBool(claims map[string]any, key string) bool {
	raw, ok := claims[key]
	if !ok || raw == nil {
		return false
	}
	switch v := raw.(type) {
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "yes":
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func claimStringSlice(claims map[string]any, key string) []string {
	raw, ok := claims[key]
	if !ok || raw == nil {
		return nil
	}
	switch typed := raw.(type) {
	case []string:
		return typed
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			s := strings.TrimSpace(fmt.Sprint(item))
			if s != "" {
				out = append(out, s)
			}
		}

		return out
	case string:
		s := strings.TrimSpace(typed)
		if s == "" {
			return nil
		}

		return []string{s}
	default:
		return nil
	}
}

func secureEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}

	return diff == 0
}
