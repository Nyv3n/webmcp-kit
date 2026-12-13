package httpx

import (
	"net/http"
	"strings"
)

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; " +
	"form-action 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'"

func setSecurityHeaders(h http.Header, requestID string, hosted bool) {
	h.Set("X-Request-ID", requestID)
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Permissions-Policy", "geolocation=(), camera=(), microphone=()")
	if hosted {
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}
}

// cacheHeaders sets the default caching per kind of answer; handlers may override it.
func (c *chain) cacheHeaders(h http.Header, r *http.Request) {
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/_kit/") || c.o.CacheAssets != nil && c.o.CacheAssets(r):
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	case c.o.CacheShell != nil && c.o.CacheShell(r):
		h.Set("Cache-Control", "no-cache")
	default:
		h.Set("Cache-Control", "no-store")
	}
}
