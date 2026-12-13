package httpx

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Nyv3n/webmcp-kit/internal/problem"
)

// Health serves liveness (any path not ending in /readyz: always {"status":"ok"}) and readiness
// (/readyz: every probe must pass within 2 s, else 503 problem unavailable without detail). Mount it at
// GET /api/v1/healthz and GET /api/v1/readyz.
func Health(ready ...func(context.Context) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/readyz") {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			for _, probe := range ready {
				if err := probe(ctx); err != nil {
					if l := loggerFrom(r.Context()); l != nil {
						l.WarnContext(r.Context(), "readiness probe failed", "error", err)
					}
					problem.Write(w, r, &Error{Code: "unavailable"})
					return
				}
			}
		}
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}
