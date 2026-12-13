package csrf

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/Nyv3n/webmcp-kit/internal/problem"
)

// KeyInfo is the HKDF info of the CSRF key derived from the secret key (secretbox.Box.Derive).
const KeyInfo = "webmcp-kit/csrf"

// Guard checks cookie-authenticated requests that change state: the Origin header must equal the
// public origin exactly, and X-CSRF-Token must equal base64url(HMAC-SHA256(key, session hash)). The
// token is derived, never stored, and changes with the session.
type Guard struct {
	origin       string
	key          []byte
	isCookieAuth func(*http.Request) bool
	sessionHash  func(*http.Request) ([32]byte, bool)
}

// New returns a guard. isCookieAuth says whether a request is authenticated by the session cookie
// (bearer and query-token requests are not); sessionHash returns that session's hash.
func New(publicOrigin string, key []byte, isCookieAuth func(*http.Request) bool, sessionHash func(*http.Request) ([32]byte, bool)) *Guard {
	return &Guard{origin: strings.TrimSuffix(publicOrigin, "/"), key: append([]byte(nil), key...),
		isCookieAuth: isCookieAuth, sessionHash: sessionHash}
}

// Token returns the CSRF token of a session.
func (g *Guard) Token(sessionHash [32]byte) string {
	m := hmac.New(sha256.New, g.key)
	m.Write(sessionHash[:])
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func unsafeMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// Middleware refuses cookie requests with POST, PUT, PATCH or DELETE that fail a check: 403 forbidden
// with rule csrf-origin or csrf-token.
func (g *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !unsafeMethod(r.Method) || g.isCookieAuth == nil || !g.isCookieAuth(r) {
			next.ServeHTTP(w, r)
			return
		}
		if o := r.Header.Get("Origin"); subtle.ConstantTimeCompare([]byte(o), []byte(g.origin)) != 1 {
			problem.Write(w, r, &problem.Error{Code: "forbidden", Rule: "csrf-origin", Value: o,
				Detail: "The request did not come from this app's own pages.", Suggestion: "send the request from " + g.origin})
			return
		}
		h, ok := g.sessionHash(r)
		got := r.Header.Get("X-CSRF-Token")
		if !ok || got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(g.Token(h))) != 1 {
			problem.Write(w, r, &problem.Error{Code: "forbidden", Rule: "csrf-token",
				Detail: "The X-CSRF-Token header is missing or does not belong to this session.", Suggestion: "reload the page to get a fresh token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
