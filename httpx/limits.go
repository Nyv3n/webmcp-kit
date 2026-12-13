package httpx

import (
	"mime"
	"net/http"
	"strings"

	"github.com/Nyv3n/webmcp-kit/internal/problem"
)

// Kit body limits.
const (
	DefaultJSONLimit     = 256 << 10
	DefaultFormLimit     = 16 << 10
	RegisterLimit        = 64 << 10
	DeviceAuthorizeLimit = 4 << 10
)

func withLimitDefaults(l Limits) Limits {
	if l.JSON <= 0 {
		l.JSON = DefaultJSONLimit
	}
	if l.Form <= 0 {
		l.Form = DefaultFormLimit
	}
	per := map[string]int64{"/oauth/register": RegisterLimit, "/oauth/device/authorize": DeviceAuthorizeLimit}
	for k, v := range l.PerRoute {
		per[k] = v
	}
	l.PerRoute = per
	return l
}

func (c *chain) limitFor(r *http.Request) int64 {
	best, limit := -1, int64(0)
	for pre, v := range c.limits.PerRoute {
		if strings.HasPrefix(r.URL.Path, pre) && len(pre) > best {
			best, limit = len(pre), v
		}
	}
	if best >= 0 {
		return limit
	}
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "application/x-www-form-urlencoded" || mt == "multipart/form-data" {
		return c.limits.Form
	}
	return c.limits.JSON
}

// limitBody refuses a declared length over the limit and caps the body reader otherwise.
func (c *chain) limitBody(w http.ResponseWriter, r *http.Request) bool {
	if r.Body == nil || r.Body == http.NoBody {
		return true
	}
	limit := c.limitFor(r)
	if r.ContentLength > limit {
		problem.Write(w, r, tooLarge(limit))
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	return true
}
