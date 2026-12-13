package logx

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// New returns a JSON logger writing one line per record to w. Every string value, including the
// message, passes through redact (nil: no redaction).
func New(w io.Writer, level slog.Level, redact *Redactor) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if redact == nil {
				return a
			}
			if a.Value.Kind() == slog.KindString {
				return slog.String(a.Key, redact.String(a.Value.String()))
			}
			if a.Value.Kind() == slog.KindAny {
				if err, ok := a.Value.Any().(error); ok {
					return slog.String(a.Key, redact.String(err.Error()))
				}
			}
			return a
		},
	}))
}

type requestKey struct{}

type requestInfo struct{ id, client string }

// WithRequest stores the request id and client address in ctx (the HTTP chain does this first).
func WithRequest(ctx context.Context, id, client string) context.Context {
	return context.WithValue(ctx, requestKey{}, requestInfo{id, client})
}

// RequestFrom returns the request id and client address stored by WithRequest.
func RequestFrom(ctx context.Context) (id, client string) {
	ri, _ := ctx.Value(requestKey{}).(requestInfo)
	return ri.id, ri.client
}

// redactedQuery lists query parameters whose values never reach the log.
var redactedQuery = []string{"t", "code", "token", "state"}

// StatusWriter records status and size; Unwrap keeps http.ResponseController working.
type StatusWriter struct {
	http.ResponseWriter
	Status int
	Bytes  int64
}

// WriteHeader records the first status.
func (w *StatusWriter) WriteHeader(code int) {
	if w.Status == 0 {
		w.Status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write counts bytes.
func (w *StatusWriter) Write(b []byte) (int, error) {
	if w.Status == 0 {
		w.Status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.Bytes += int64(n)
	return n, err
}

// Unwrap returns the wrapped writer.
func (w *StatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// AccessLog logs one line per request: method, path, query (sensitive values replaced), status, bytes,
// duration_ms, request_id and client.
func AccessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw, ok := w.(*StatusWriter)
			if !ok {
				sw = &StatusWriter{ResponseWriter: w}
			}
			defer func() {
				id, client := RequestFrom(r.Context())
				attrs := []any{"method", r.Method, "path", r.URL.Path, "status", sw.Status, "bytes", sw.Bytes,
					"duration_ms", time.Since(start).Milliseconds(), "request_id", id, "client", client}
				if r.URL.RawQuery != "" {
					attrs = append(attrs, "query", safeQuery(r.URL.RawQuery))
				}
				log.InfoContext(r.Context(), "http", attrs...)
			}()
			next.ServeHTTP(sw, r)
		})
	}
}

func safeQuery(raw string) string {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return "(unparsable)"
	}
	for _, k := range redactedQuery {
		if vs, ok := q[k]; ok {
			for i := range vs {
				vs[i] = "REDACTED"
			}
		}
	}
	return q.Encode()
}
