package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/Nyv3n/webmcp-kit/internal/problem"
)

// Problem is an RFC 9457 problem document: type (<public URL>/problems/<code>), title, status, detail,
// field, rule, value, suggestion, docs and request_id. 5xx answers carry only type, title, status and
// request_id.
type Problem = problem.Problem

// Error carries a problem code and the fields that tell the caller how to correct the request. Kit codes:
// invalid-input 422, bad-request 400, unauthorized 401, forbidden 403, not-found 404, conflict 409,
// gone 410, payload-too-large 413, unsupported-media-type 415, rate-limited 429, internal 500,
// unavailable 503. Any other error becomes a bare 500.
type Error = problem.Error

// RegisterProblem adds an app problem code.
func RegisterProblem(code string, status int, title string) { problem.Register(code, status, title) }

// WriteProblem writes err as application/problem+json with Cache-Control: no-store; 401 answers carry
// WWW-Authenticate. Unexpected errors are logged by the chain's access line, never shown.
func WriteProblem(w http.ResponseWriter, r *http.Request, err error) {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		err = tooLarge(mbe.Limit)
	}
	var e *Error
	if !errors.As(err, &e) || e.Code == "internal" {
		if l := loggerFrom(r.Context()); l != nil {
			l.ErrorContext(r.Context(), "request failed", "error", err)
		}
	}
	problem.Write(w, r, err)
}

// WriteJSON writes v as JSON with Cache-Control: no-store.
func WriteJSON(w http.ResponseWriter, status int, v any) { problem.WriteJSON(w, status, v) }

// DecodeJSON reads one JSON object from the body into v: Content-Type must be application/json
// (unsupported-media-type), the body must fit the chain's limit (payload-too-large) and contain no
// unknown fields or trailing data (invalid-input).
func DecodeJSON(r *http.Request, v any) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return &Error{Code: "unsupported-media-type", Detail: "Send the body as JSON.", Suggestion: "Content-Type: application/json"}
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return decodeError(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return tooLarge(mbe.Limit)
		}
		return &Error{Code: "invalid-input", Rule: "json", Detail: "The body must hold exactly one JSON object."}
	}
	return nil
}

func decodeError(err error) error {
	var mbe *http.MaxBytesError
	var ute *json.UnmarshalTypeError
	switch {
	case errors.As(err, &mbe):
		return tooLarge(mbe.Limit)
	case errors.As(err, &ute):
		return &Error{Code: "invalid-input", Field: ute.Field, Rule: "json-type",
			Detail: "The value of " + fieldName(ute.Field) + " must be of type " + ute.Type.String() + "."}
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		name := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return &Error{Code: "invalid-input", Field: name, Rule: "unknown-field", Value: name,
			Detail: "The field " + name + " is not part of this request; remove it."}
	}
	return &Error{Code: "invalid-input", Rule: "json", Detail: "The body is not valid JSON: " + err.Error() + "."}
}

func fieldName(f string) string {
	if f == "" {
		return "the body"
	}
	return f
}

func tooLarge(limit int64) error {
	return &Error{Code: "payload-too-large", Detail: "The body is larger than this endpoint accepts (" + itoa(limit) + " bytes)."}
}
