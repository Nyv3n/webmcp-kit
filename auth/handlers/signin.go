package handlers

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/allowlist"
	"github.com/Nyv3n/webmcp-kit/auth/oidc"
	"github.com/Nyv3n/webmcp-kit/httpx"
)

// SignIn serves GET /auth/login, GET /auth/callback and POST /auth/logout.
func SignIn(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/login", d.login)
	mux.HandleFunc("GET /auth/callback", d.callback)
	mux.HandleFunc("POST /auth/logout", d.logout)
	return mux
}

func retry(returnTo string) string { return "/auth/login?return_to=" + url.QueryEscape(returnTo) }

// chooseRetry is the retry link that asks the provider for its account chooser (after "Access not granted").
func chooseRetry(returnTo string) string {
	return "/auth/login?account=choose&return_to=" + url.QueryEscape(returnTo)
}

// signedOutMaxAge is how long a sign-out asks the next sign-in for the account chooser.
const signedOutMaxAge = 30 * 24 * 3600

func (d Deps) refuse(w http.ResponseWriter, r *http.Request, status int, title, message, retryTo, reason string,
	outcome audit.Outcome, detail map[string]any) {
	if detail == nil {
		detail = map[string]any{}
	}
	detail["reason"] = reason
	e := audit.Entry{Action: audit.SigninRefused, Outcome: outcome, TargetType: "signin", Target: reason, Detail: detail}
	if email, ok := detail["email"].(string); ok && email != "" {
		e.Actor = email
	}
	if d.Audit != nil {
		_ = d.Audit.Record(r.Context(), nil, e)
	}
	link := ""
	switch {
	case strings.HasPrefix(retryTo, "/auth/login?"):
		link = retryTo // a complete sign-in link (chooseRetry)
	case retryTo != "":
		link = retry(retryTo)
	}
	d.Pages.SignInResult(w, status, title, message, link)
}

func (d Deps) login(w http.ResponseWriter, r *http.Request) {
	returnTo := oidc.SafeReturnPath(r.URL.Query().Get("return_to"))
	// The provider's account chooser after a sign-out (marker cookie) or when asked for ("Use another account"),
	// so a person can switch accounts instead of being signed in again with the one the provider remembers.
	var opts []oidc.BeginOption
	_, signedOut := r.Cookie(d.Sessions.SignedOutCookie())
	if r.URL.Query().Get("account") == "choose" || signedOut == nil {
		opts = append(opts, oidc.ChooseAccount())
	}
	authURL, st, err := d.RP.Begin(r.Context(), returnTo, opts...)
	if err != nil {
		d.logError(r, "sign-in start failed", err)
		d.refuse(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable",
			"The identity provider cannot be reached right now. Try again in a moment.", returnTo, "provider-unavailable", audit.Failed, nil)
		return
	}
	sealed, err := oidc.SealState(d.Box, st)
	if err != nil {
		d.refuse(w, r, http.StatusInternalServerError, "Sign-in failed", "Something went wrong on our side. Try again.", returnTo,
			"internal", audit.Failed, nil)
		return
	}
	d.Sessions.SetCookie(w, d.Sessions.LoginCookie(), sealed, int(oidc.StateMaxAge.Seconds()))
	http.Redirect(w, r, authURL, http.StatusFound) //nolint:gosec // G710: the configured provider's authorization endpoint
}

func (d Deps) logError(r *http.Request, msg string, err error) {
	if d.Log != nil {
		d.Log.WarnContext(r.Context(), msg, "error", err)
	}
}

func (d Deps) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d.Sessions.SetCookie(w, d.Sessions.LoginCookie(), "", -1)
	var st oidc.LoginState
	stateErr := errors.New("missing login cookie")
	if c, err := r.Cookie(d.Sessions.LoginCookie()); err == nil {
		st, stateErr = oidc.OpenState(d.Box, c.Value, oidc.StateMaxAge)
	}
	returnTo := "/"
	if stateErr == nil {
		returnTo = st.ReturnTo
	}
	if pe := q.Get("error"); pe != "" {
		if len(pe) > 100 {
			pe = pe[:100]
		}
		d.refuse(w, r, http.StatusUnauthorized, "Sign-in cancelled", "The identity provider did not sign you in.", returnTo,
			"provider-error", audit.Denied, map[string]any{"error": pe})
		return
	}
	if stateErr != nil || q.Get("state") == "" || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(st.State)) != 1 {
		d.refuse(w, r, http.StatusBadRequest, "Sign-in expired", "The sign-in took too long or was started elsewhere. Start again.",
			returnTo, "state-invalid", audit.Denied, nil)
		return
	}
	id, err := d.RP.Finish(r.Context(), st, q.Get("state"), q.Get("code"))
	switch {
	case errors.Is(err, oidc.ErrUnavailable):
		d.logError(r, "sign-in exchange failed", err)
		d.refuse(w, r, http.StatusServiceUnavailable, "Sign-in is unavailable",
			"The identity provider cannot be reached right now. Try again in a moment.", returnTo, "provider-unavailable", audit.Failed, nil)
		return
	case errors.Is(err, oidc.ErrInvalid):
		d.logError(r, "sign-in answer rejected", err)
		d.refuse(w, r, http.StatusBadRequest, "Sign-in failed", "The identity provider's answer could not be verified. Try again.",
			returnTo, "token-invalid", audit.Failed, nil)
		return
	case err != nil:
		d.logError(r, "sign-in failed", err)
		d.refuse(w, r, http.StatusInternalServerError, "Sign-in failed", "Something went wrong on our side. Try again.", returnTo,
			"internal", audit.Failed, nil)
		return
	}
	email := strings.ToLower(strings.TrimSpace(id.Email))
	acc, err := d.Allow.Admit(r.Context(), id)
	var ref *allowlist.Refusal
	if errors.As(err, &ref) {
		msg := "Ask an admin to add " + email + "."
		if ref.Reason == "issuer-mismatch" {
			msg = "Ask an admin to reset your sign-in."
		}
		d.refuse(w, r, http.StatusForbidden, "Access not granted", msg, chooseRetry("/"), ref.Reason, audit.Denied, map[string]any{"email": email})
		return
	}
	if err == nil {
		_, err = d.Sessions.Start(r.Context(), w, acc.ID)
	}
	if err != nil {
		d.logError(r, "sign-in failed", err)
		d.refuse(w, r, http.StatusInternalServerError, "Sign-in failed", "Something went wrong on our side. Try again.", returnTo,
			"internal", audit.Failed, map[string]any{"email": email})
		return
	}
	d.Sessions.SetCookie(w, d.Sessions.SignedOutCookie(), "", -1)
	if d.Audit != nil {
		accID := acc.ID
		_ = d.Audit.Record(r.Context(), nil, audit.Entry{Action: audit.SigninOK, Outcome: audit.OK, Actor: acc.Email, ActorID: &accID,
			TargetType: "account", Target: acc.Email})
	}
	http.Redirect(w, r, strings.TrimSuffix(d.PublicURL, "/")+returnTo, http.StatusFound)
}

func (d Deps) logout(w http.ResponseWriter, r *http.Request) {
	p, ok := httpx.PrincipalFrom(r.Context())
	if !ok || p.Kind != httpx.KindPerson {
		httpx.WriteProblem(w, r, &httpx.Error{Code: "unauthorized", Detail: "There is no session to end."})
		return
	}
	if err := d.Sessions.End(r.Context(), w, r); err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	d.Sessions.SetCookie(w, d.Sessions.SignedOutCookie(), "1", signedOutMaxAge)
	if d.Audit != nil {
		id := p.AccountID
		_ = d.Audit.Record(r.Context(), nil, audit.Entry{Action: audit.Signout, Outcome: audit.OK, Actor: p.Email, ActorID: &id,
			TargetType: "account", Target: p.Email})
	}
	w.WriteHeader(http.StatusNoContent)
}

// Me serves GET /api/v1/me: the account, the CSRF token and the app's extra fields.
func Me(d Deps, extra func(r *http.Request, acc allowlist.Account) map[string]any) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := httpx.PrincipalFrom(r.Context())
		if !ok {
			httpx.WriteProblem(w, r, &httpx.Error{Code: "unauthorized", Detail: "Sign in first."})
			return
		}
		if p.AccountID == 0 {
			httpx.WriteProblem(w, r, &httpx.Error{Code: "forbidden", Rule: "person-required", Detail: "The admin token has no account."})
			return
		}
		acc, err := d.Allow.Account(r.Context(), p.AccountID)
		if err != nil {
			httpx.WriteProblem(w, r, err)
			return
		}
		out := map[string]any{}
		if extra != nil {
			for k, v := range extra(r, acc) {
				out[k] = v
			}
		}
		out["account"] = map[string]any{"id": acc.ID, "email": acc.Email, "name": acc.Name, "admin": acc.Admin}
		if p.Kind == httpx.KindPerson && d.CSRF != nil {
			out["csrf_token"] = d.CSRF.Token(p.SessionHash)
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	})
}
