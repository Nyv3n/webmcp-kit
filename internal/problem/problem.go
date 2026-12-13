// Package problem writes RFC 9457 problem answers for every kit package. httpx re-exports it; auth
// packages that may not import httpx (csrf, audit) use it directly.
//
// Allowed imports: the standard library and logx.
package problem

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/Nyv3n/webmcp-kit/logx"
)

// Problem is an RFC 9457 problem document with the fields that let a caller correct its request.
type Problem struct {
	Type       string `json:"type"`
	Title      string `json:"title"`
	Status     int    `json:"status"`
	Detail     string `json:"detail,omitempty"`
	Field      string `json:"field,omitempty"`
	Rule       string `json:"rule,omitempty"`
	Value      string `json:"value,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
	Docs       string `json:"docs,omitempty"`
	RequestID  string `json:"request_id,omitempty"`
}

// Error is an error with a problem code; WriteProblem turns it into a problem answer. Value is shown to
// the caller, so it must never carry a secret.
type Error struct {
	Code, Detail, Field, Rule, Value, Suggestion string
}

func (e *Error) Error() string {
	if e.Rule != "" {
		return e.Code + " (" + e.Rule + "): " + e.Detail
	}
	return e.Code + ": " + e.Detail
}

type info struct {
	status int
	title  string
}

var (
	mu    sync.RWMutex
	codes = map[string]info{
		"invalid-input":          {http.StatusUnprocessableEntity, "Invalid input"},
		"bad-request":            {http.StatusBadRequest, "Bad request"},
		"unauthorized":           {http.StatusUnauthorized, "Unauthorized"},
		"forbidden":              {http.StatusForbidden, "Forbidden"},
		"not-found":              {http.StatusNotFound, "Not found"},
		"method-not-allowed":     {http.StatusMethodNotAllowed, "Method not allowed"},
		"conflict":               {http.StatusConflict, "Conflict"},
		"gone":                   {http.StatusGone, "Gone"},
		"payload-too-large":      {http.StatusRequestEntityTooLarge, "Payload too large"},
		"unsupported-media-type": {http.StatusUnsupportedMediaType, "Unsupported media type"},
		"rate-limited":           {http.StatusTooManyRequests, "Too many requests"},
		"internal":               {http.StatusInternalServerError, "Internal error"},
		"unavailable":            {http.StatusServiceUnavailable, "Service unavailable"},
	}
	realm = "app"
)

// Register adds or replaces a problem code.
func Register(code string, status int, title string) {
	mu.Lock()
	defer mu.Unlock()
	codes[code] = info{status, title}
}

// SetRealm sets the realm of WWW-Authenticate on 401 answers (the app's name).
func SetRealm(r string) {
	mu.Lock()
	defer mu.Unlock()
	realm = r
}

type baseKey struct{}

// WithBase stores the public URL used to build problem types.
func WithBase(ctx context.Context, base string) context.Context {
	return context.WithValue(ctx, baseKey{}, base)
}

// From converts err to a problem; anything that is not an *Error becomes a bare 500.
func From(ctx context.Context, err error) Problem {
	var e *Error
	if !errors.As(err, &e) {
		e = &Error{Code: "internal"}
	}
	mu.RLock()
	in, ok := codes[e.Code]
	mu.RUnlock()
	if !ok {
		e = &Error{Code: "internal"}
		in = codes["internal"]
	}
	base, _ := ctx.Value(baseKey{}).(string)
	id, _ := logx.RequestFrom(ctx)
	p := Problem{Type: base + "/problems/" + e.Code, Title: in.title, Status: in.status, RequestID: id}
	if in.status >= 500 {
		return p // 500 answers carry type, title, status and request id only
	}
	p.Detail, p.Field, p.Rule, p.Value, p.Suggestion = e.Detail, e.Field, e.Rule, e.Value, e.Suggestion
	return p
}

// Write writes err as application/problem+json with Cache-Control: no-store.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	p := From(r.Context(), err)
	h := w.Header()
	if p.Status == http.StatusUnauthorized && h.Get("WWW-Authenticate") == "" {
		mu.RLock()
		h.Set("WWW-Authenticate", `Bearer realm="`+realm+`"`)
		mu.RUnlock()
	}
	h.Set("Content-Type", "application/problem+json")
	h.Set("Cache-Control", "no-store")
	h.Del("Content-Length")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// WriteJSON writes v as JSON with Cache-Control: no-store.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
