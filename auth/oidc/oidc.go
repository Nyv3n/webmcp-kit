package oidc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// GoogleIssuer is the preset issuer (any OpenID Connect issuer works).
const GoogleIssuer = "https://accounts.google.com"

// Errors of Begin and Finish.
var (
	// ErrUnavailable: discovery or the token endpoint cannot be reached; existing sessions keep working.
	ErrUnavailable = errors.New("oidc: identity provider unavailable")
	// ErrInvalid: the answer does not belong to this sign-in or failed verification.
	ErrInvalid = errors.New("oidc: invalid sign-in response")
	// ErrExpired: the login state is older than allowed.
	ErrExpired = errors.New("oidc: sign-in took too long")
)

// Config configures the relying party.
type Config struct {
	Issuer, ClientID, ClientSecret string
	// RedirectURL is <PUBLIC_URL>/auth/callback.
	RedirectURL string
	// HTTPClient talks to the provider (default: 10 s timeout).
	HTTPClient *http.Client
	// Now is the clock (default time.Now).
	Now func() time.Time
	// SwitchPrompt is the OpenID Connect prompt that asks the provider for its account chooser when a person
	// wants to switch accounts (ChooseAccount): "select_account" (default; Google, Microsoft Entra, Keycloak)
	// or "login" for providers without select_account.
	SwitchPrompt string
}

// Identity is a verified sign-in. EmailVerified is true only when the ID token says so as a boolean.
type Identity struct {
	Issuer, Subject, Email, Name string
	EmailVerified                bool
}

// LoginState travels in the sealed login cookie between Begin and Finish.
type LoginState struct {
	State    string    `json:"s"`
	Nonce    string    `json:"n"`
	Verifier string    `json:"v"`
	ReturnTo string    `json:"r"`
	Created  time.Time `json:"c"`
}

const retryAfterFailure = 5 * time.Second

// RP is the relying party. Discovery is lazy and retried, so an unreachable provider blocks only new
// sign-ins, never the start of the app.
type RP struct {
	cfg      Config
	mu       sync.Mutex
	oauth    oauth2.Config
	verifier *gooidc.IDTokenVerifier
	ready    bool
	failedAt time.Time
	lastErr  error
}

// New returns a relying party; it does not contact the provider.
func New(cfg Config) *RP {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.SwitchPrompt == "" {
		cfg.SwitchPrompt = "select_account"
	}
	cfg.Issuer = strings.TrimSuffix(cfg.Issuer, "/")
	return &RP{cfg: cfg}
}

func (r *RP) ctx(ctx context.Context) context.Context {
	return gooidc.ClientContext(ctx, r.cfg.HTTPClient)
}

func (r *RP) discover(ctx context.Context) (oauth2.Config, *gooidc.IDTokenVerifier, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ready {
		return r.oauth, r.verifier, nil
	}
	if !r.failedAt.IsZero() && r.cfg.Now().Sub(r.failedAt) < retryAfterFailure {
		return oauth2.Config{}, nil, r.lastErr
	}
	p, err := gooidc.NewProvider(r.ctx(ctx), r.cfg.Issuer)
	if err != nil {
		r.failedAt, r.lastErr = r.cfg.Now(), fmt.Errorf("%w: %w", ErrUnavailable, err)
		return oauth2.Config{}, nil, r.lastErr
	}
	r.oauth = oauth2.Config{ClientID: r.cfg.ClientID, ClientSecret: r.cfg.ClientSecret, RedirectURL: r.cfg.RedirectURL,
		Endpoint: p.Endpoint(), Scopes: []string{gooidc.ScopeOpenID, "email", "profile"}}
	r.verifier = p.Verifier(&gooidc.Config{ClientID: r.cfg.ClientID, Now: r.cfg.Now})
	r.ready = true
	return r.oauth, r.verifier, nil
}

// BeginOption changes how a sign-in starts (ChooseAccount).
type BeginOption func(*beginOptions)

type beginOptions struct{ chooseAccount bool }

// ChooseAccount asks the provider to show its account chooser (Config.SwitchPrompt) instead of signing the
// person in again with the account it remembers: for switching accounts after a sign-out.
func ChooseAccount() BeginOption { return func(o *beginOptions) { o.chooseAccount = true } }

// Begin starts a sign-in: state, nonce and PKCE verifier (32 random bytes each, S256) and the provider
// URL to redirect to. returnTo must already be sanitised (SafeReturnPath).
func (r *RP) Begin(ctx context.Context, returnTo string, opts ...BeginOption) (string, LoginState, error) {
	var bo beginOptions
	for _, o := range opts {
		o(&bo)
	}
	oc, _, err := r.discover(ctx)
	if err != nil {
		return "", LoginState{}, err
	}
	st := LoginState{State: oauth2.GenerateVerifier(), Nonce: oauth2.GenerateVerifier(), Verifier: oauth2.GenerateVerifier(),
		ReturnTo: returnTo, Created: r.cfg.Now().UTC()}
	params := []oauth2.AuthCodeOption{gooidc.Nonce(st.Nonce), oauth2.S256ChallengeOption(st.Verifier)}
	if bo.chooseAccount {
		params = append(params, oauth2.SetAuthURLParam("prompt", r.cfg.SwitchPrompt))
	}
	return oc.AuthCodeURL(st.State, params...), st, nil
}

// Finish checks state (constant time), exchanges the code with the verifier and verifies the ID token:
// signature, issuer, audience, expiry and nonce.
func (r *RP) Finish(ctx context.Context, st LoginState, state, code string) (Identity, error) {
	if st.State == "" || code == "" || subtle.ConstantTimeCompare([]byte(state), []byte(st.State)) != 1 {
		return Identity{}, ErrInvalid
	}
	oc, verifier, err := r.discover(ctx)
	if err != nil {
		return Identity{}, err
	}
	tok, err := oc.Exchange(r.ctx(ctx), code, oauth2.VerifierOption(st.Verifier))
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) {
			return Identity{}, fmt.Errorf("%w: code exchange refused", ErrInvalid)
		}
		return Identity{}, fmt.Errorf("%w: token endpoint: %w", ErrUnavailable, err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return Identity{}, fmt.Errorf("%w: no id_token", ErrInvalid)
	}
	idt, err := verifier.Verify(r.ctx(ctx), raw)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(st.Nonce)) != 1 {
		return Identity{}, fmt.Errorf("%w: nonce mismatch", ErrInvalid)
	}
	var claims struct {
		Email    string          `json:"email"`
		Name     string          `json:"name"`
		Verified json.RawMessage `json:"email_verified"`
	}
	if err := idt.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	id := Identity{Issuer: idt.Issuer, Subject: idt.Subject, Email: claims.Email, Name: claims.Name}
	// Only a JSON true counts; missing, false, "true" as a string or anything else is unverified.
	id.EmailVerified = string(claims.Verified) == "true"
	if id.Name == "" {
		id.Name, _, _ = strings.Cut(id.Email, "@")
	}
	if len(id.Name) > 200 {
		id.Name = id.Name[:200]
	}
	return id, nil
}
