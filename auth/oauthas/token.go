package oauthas

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/allowlist"
	"github.com/Nyv3n/webmcp-kit/auth/token"
	"github.com/Nyv3n/webmcp-kit/httpx"
)

const (
	formLimit   = 16 << 10
	grantDevice = "urn:ietf:params:oauth:grant-type:device_code"
	touchEvery  = time.Minute
)

func (s *Server) tokenEndpoint(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, formLimit)
	if err := r.ParseForm(); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			httpx.WriteProblem(w, r, err)
			return
		}
		oauthError(w, http.StatusBadRequest, "invalid_request", "The body must be a form (application/x-www-form-urlencoded).")
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.codeGrant(w, r)
	case "refresh_token":
		s.refreshGrant(w, r)
	case grantDevice:
		if s.o.Device == nil {
			oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "The device grant is not offered.")
			return
		}
		s.devicePoll(w, r)
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type",
			"grant_type must be authorization_code, refresh_token or "+grantDevice+".")
	}
}

func (s *Server) issuePair(g *Grant, now time.Time) (access, refresh string, err error) {
	access, g.AccessHash, err = s.o.Tokens.New(token.KindOAuthAccess)
	if err != nil {
		return "", "", err
	}
	refresh, g.RefreshHash, err = s.o.Tokens.New(token.KindOAuthRefresh)
	g.AccessExpiresAt, g.RefreshExpiresAt, g.LastUsed = now.Add(s.o.AccessTTL), now.Add(s.o.RefreshTTL), now
	return access, refresh, err
}

func (s *Server) writeTokens(w http.ResponseWriter, access, refresh, scope string) {
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"access_token": access, "token_type": "Bearer",
		"expires_in": int(s.o.AccessTTL / time.Second), "refresh_token": refresh, "scope": scope})
}

func (s *Server) codeGrant(w http.ResponseWriter, r *http.Request) {
	f := r.PostForm
	hash, err := s.o.Tokens.Require(f.Get("code"), token.KindOAuthCode)
	if err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_grant", "The code is malformed.")
		return
	}
	// Consumed before any check: a code works at most once, even after a failed attempt.
	c, err := s.s.ConsumeCode(r.Context(), nil, hash)
	now := s.now()
	sum := sha256.Sum256([]byte(f.Get("code_verifier")))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	switch {
	case errors.Is(err, ErrNotFound):
		oauthError(w, http.StatusBadRequest, "invalid_grant", "The code is unknown or was already used.")
		return
	case err != nil:
		httpx.WriteProblem(w, r, err)
		return
	case !now.Before(c.ExpiresAt):
		oauthError(w, http.StatusBadRequest, "invalid_grant", "The code has expired; codes live 120 seconds.")
		return
	case c.ClientID != f.Get("client_id") || c.RedirectURI != f.Get("redirect_uri"):
		oauthError(w, http.StatusBadRequest, "invalid_grant", "client_id and redirect_uri must match the authorization request.")
		return
	case subtle.ConstantTimeCompare([]byte(challenge), []byte(c.Challenge)) != 1:
		oauthError(w, http.StatusBadRequest, "invalid_grant", "code_verifier does not match the code_challenge.")
		return
	case f.Get("resource") != "" && f.Get("resource") != c.Resource:
		oauthError(w, http.StatusBadRequest, "invalid_target", "resource must match the authorization request.")
		return
	}
	g := Grant{ClientID: c.ClientID, AccountID: c.AccountID, Resource: c.Resource, Scope: c.Scope, CreatedAt: now}
	access, refresh, err := s.issuePair(&g, now)
	if err == nil {
		_, err = s.s.CreateGrant(r.Context(), nil, g)
	}
	if err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	_ = s.s.TouchClient(r.Context(), c.ClientID, now)
	s.writeTokens(w, access, refresh, g.Scope)
}

func (s *Server) refreshGrant(w http.ResponseWriter, r *http.Request) {
	f := r.PostForm
	hash, err := s.o.Tokens.Require(f.Get("refresh_token"), token.KindOAuthRefresh)
	if err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_grant", "The refresh token is malformed.")
		return
	}
	now := s.now()
	var access, refresh, scope, failure string
	err = s.s.InTx(r.Context(), func(tx *sql.Tx) error {
		g, err := s.s.GrantByRefresh(r.Context(), tx, hash)
		if errors.Is(err, ErrNotFound) {
			// A rotated-out refresh token was presented: someone holds a copy, so the grant ends.
			old, err := s.s.GrantByPrevRefresh(r.Context(), tx, hash)
			if err == nil && old.RevokedAt == nil {
				if err := s.s.RevokeGrant(r.Context(), tx, old.ID, now); err != nil {
					return err
				}
				failure = "The refresh token was already used; the grant is revoked. Authorize again."
				return s.recordTx(r.Context(), tx, audit.Entry{Action: audit.AgentRevoke, Outcome: audit.Denied,
					Actor: "agent:" + strconv.FormatInt(old.ID, 10), TargetType: "grant", Target: strconv.FormatInt(old.ID, 10),
					Detail: map[string]any{"reason": "refresh-reuse"}})
			}
			failure = "The refresh token is unknown or revoked."
			return nil
		}
		if err != nil {
			return err
		}
		if g.RevokedAt != nil || !now.Before(g.RefreshExpiresAt) || (f.Get("client_id") != "" && f.Get("client_id") != g.ClientID) {
			failure = "The refresh token is expired, revoked or belongs to another client."
			return nil
		}
		prev := g.RefreshHash
		g.PrevRefreshHash = &prev
		if access, refresh, err = s.issuePair(&g, now); err != nil {
			return err
		}
		scope = g.Scope
		return s.s.RotateGrant(r.Context(), tx, g)
	})
	switch {
	case err != nil:
		httpx.WriteProblem(w, r, err)
	case failure != "":
		oauthError(w, http.StatusBadRequest, "invalid_grant", failure)
	default:
		s.writeTokens(w, access, refresh, scope)
	}
}

func (s *Server) recordTx(ctx context.Context, tx *sql.Tx, e audit.Entry) error {
	if s.o.Audit == nil {
		return nil
	}
	return s.o.Audit.Record(ctx, tx, e)
}

// revoke implements RFC 7009: always 200.
func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, formLimit)
	if err := r.ParseForm(); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			httpx.WriteProblem(w, r, err)
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	kind, hash, err := s.o.Tokens.Parse(r.PostForm.Get("token"))
	if err == nil {
		var g Grant
		switch kind {
		case token.KindOAuthAccess:
			g, err = s.s.GrantByAccess(r.Context(), hash)
		case token.KindOAuthRefresh:
			g, err = s.s.GrantByRefresh(r.Context(), nil, hash)
		default:
			err = ErrNotFound
		}
		if err == nil && g.RevokedAt == nil {
			if s.s.RevokeGrant(r.Context(), nil, g.ID, s.now()) == nil {
				id := strconv.FormatInt(g.ID, 10)
				s.record(r.Context(), audit.Entry{Action: audit.AgentRevoke, Outcome: audit.OK, Actor: "agent:" + id,
					TargetType: "grant", Target: id, Detail: map[string]any{"via": "revocation"}})
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

// Verify checks an access token for the resource at resourcePath: token.ErrMalformed or
// token.ErrWrongKind for format problems (no lookup made), ErrInvalidToken otherwise.
func (s *Server) Verify(ctx context.Context, bearer, resourcePath string) (Principal, error) {
	hash, err := s.o.Tokens.Require(bearer, token.KindOAuthAccess)
	if err != nil {
		return Principal{}, err
	}
	g, err := s.s.GrantByAccess(ctx, hash)
	if errors.Is(err, ErrNotFound) {
		return Principal{}, ErrInvalidToken
	}
	if err != nil {
		return Principal{}, err
	}
	now := s.now()
	if g.RevokedAt != nil || !now.Before(g.AccessExpiresAt) || g.Resource != s.o.Issuer+resourcePath {
		return Principal{}, ErrInvalidToken
	}
	if _, ok := s.resourceAt(resourcePath); !ok { // the resource is gone (e.g. its project was deleted)
		return Principal{}, ErrInvalidToken
	}
	if now.Sub(g.LastUsed) >= touchEvery {
		_ = s.s.TouchGrant(ctx, g.ID, now)
	}
	return Principal{AccountID: g.AccountID, GrantID: g.ID, Scope: g.Scope, Resource: g.Resource}, nil
}

func (s *Server) listAgents(w http.ResponseWriter, r *http.Request) {
	c, ok := s.caller(r)
	if !ok {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "unauthorized", Detail: "Sign in first."})
		return
	}
	gs, err := s.s.Grants(r.Context(), c.AccountID, s.now())
	if err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(gs))
	for _, g := range gs {
		items = append(items, map[string]any{"id": g.ID, "client_name": g.ClientName, "resource": g.Resource, "scope": g.Scope,
			"created_at": g.CreatedAt.Format(time.RFC3339), "last_used_at": g.LastUsed.Format(time.RFC3339)})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) deleteAgent(w http.ResponseWriter, r *http.Request) {
	c, ok := s.caller(r)
	if !ok {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "unauthorized", Detail: "Sign in first."})
		return
	}
	notFound := &httpx.Error{Code: "not-found", Detail: "No such agent.", Suggestion: "list your agents with GET /api/v1/agents"}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteProblem(w, r, notFound)
		return
	}
	g, err := s.s.Grant(r.Context(), nil, id)
	if errors.Is(err, ErrNotFound) || err == nil && (g.RevokedAt != nil || g.AccountID != c.AccountID && !c.Admin) {
		httpx.WriteProblem(w, r, notFound)
		return
	}
	if err == nil {
		err = s.s.RevokeGrant(r.Context(), nil, id, s.now())
	}
	if err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	s.record(r.Context(), actorEntry(c, audit.AgentRevoke, "grant", strconv.FormatInt(id, 10), audit.OK, map[string]any{"client": g.ClientName}))
	w.WriteHeader(http.StatusNoContent)
}

// RevokeHooks end a person's agents (grants, codes, consents) and cancel device requests they approved
// that were not issued yet; kinds "agents" and "device_requests".
func (s *Server) RevokeHooks() []allowlist.RevokeHook {
	return []allowlist.RevokeHook{agentsHook{s}, devicesHook{s}}
}

type agentsHook struct{ s *Server }

func (agentsHook) Kind() string  { return allowlist.KindAgents }
func (agentsHook) Label() string { return "Agents" }

func (h agentsHook) Count(ctx context.Context, accountID int64) (int, []allowlist.Item, error) {
	gs, err := h.s.s.Grants(ctx, accountID, h.s.now())
	if err != nil {
		return 0, nil, err
	}
	items := make([]allowlist.Item, len(gs))
	for i, g := range gs {
		items[i] = allowlist.Item{Name: g.ClientName, Hint: g.Scope}
	}
	return len(gs), items, nil
}

func (h agentsHook) Revoke(ctx context.Context, tx *sql.Tx, accountID int64) (int, error) {
	return h.s.s.RevokeAccount(ctx, tx, accountID, h.s.now())
}

type devicesHook struct{ s *Server }

func (devicesHook) Kind() string  { return allowlist.KindDeviceRequests }
func (devicesHook) Label() string { return "Device requests" }

func (h devicesHook) Count(ctx context.Context, accountID int64) (int, []allowlist.Item, error) {
	n, err := h.s.s.CountCancellableDevices(ctx, accountID)
	return n, nil, err
}

func (h devicesHook) Revoke(ctx context.Context, tx *sql.Tx, accountID int64) (int, error) {
	return h.s.s.CancelDevices(ctx, tx, accountID)
}
