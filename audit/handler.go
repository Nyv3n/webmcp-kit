package audit

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Nyv3n/webmcp-kit/internal/problem"
)

type entryView struct {
	ID         int64          `json:"id"`
	At         string         `json:"at"`
	ActorID    *int64         `json:"actor_id"`
	Actor      string         `json:"actor"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type"`
	Target     string         `json:"target"`
	Outcome    Outcome        `json:"outcome"`
	RemoteAddr string         `json:"remote_addr"`
	RequestID  string         `json:"request_id"`
	Detail     map[string]any `json:"detail"`
}

// Handler serves GET /api/v1/audit?limit&action&outcome&actor&cursor for admins: newest first, at most
// 200 per page (default 50), times in ISO 8601, next_cursor null on the last page.
func Handler(l *Log) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			problem.Write(w, r, &problem.Error{Code: "method-not-allowed", Detail: "Use GET."})
			return
		}
		a, ok := ActorFrom(r.Context())
		switch {
		case !ok:
			problem.Write(w, r, &problem.Error{Code: "unauthorized", Detail: "Sign in to read the audit log."})
			return
		case !a.Admin:
			problem.Write(w, r, &problem.Error{Code: "forbidden", Rule: "admin-required", Detail: "Only admins can read the audit log."})
			return
		}
		q := r.URL.Query()
		f := Filter{Limit: 50, Action: q.Get("action"), Outcome: q.Get("outcome"), Actor: q.Get("actor"), Cursor: q.Get("cursor")}
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 200 {
				problem.Write(w, r, &problem.Error{Code: "invalid-input", Field: "limit", Rule: "range", Value: v,
					Detail: "limit must be a whole number from 1 to 200.", Suggestion: "50"})
				return
			}
			f.Limit = n
		}
		switch f.Outcome {
		case "", string(OK), string(Denied), string(Failed):
		default:
			problem.Write(w, r, &problem.Error{Code: "invalid-input", Field: "outcome", Rule: "enum", Value: f.Outcome,
				Detail: "outcome must be ok, denied or failed.", Suggestion: "denied"})
			return
		}
		if f.Action != "" && !actionFilterRe.MatchString(f.Action) {
			problem.Write(w, r, &problem.Error{Code: "invalid-input", Field: "action", Rule: "action-filter", Value: f.Action,
				Detail: "action matches part of an action name: up to 64 letters, _ and dots.", Suggestion: "signin"})
			return
		}
		if len(f.Actor) > 254 || len(f.Cursor) > 64 {
			problem.Write(w, r, &problem.Error{Code: "invalid-input", Detail: "actor or cursor is too long."})
			return
		}
		entries, next, err := l.store.List(r.Context(), f)
		if err != nil {
			problem.Write(w, r, err)
			return
		}
		items := make([]entryView, len(entries))
		for i, e := range entries {
			items[i] = entryView{ID: e.ID, At: e.At.UTC().Format(time.RFC3339), ActorID: e.ActorID, Actor: e.Actor,
				Action: e.Action, TargetType: e.TargetType, Target: e.Target, Outcome: e.Outcome,
				RemoteAddr: e.RemoteAddr, RequestID: e.RequestID, Detail: e.Detail}
			if items[i].Detail == nil {
				items[i].Detail = map[string]any{}
			}
		}
		var cursor *string
		if next != "" {
			cursor = &next
		}
		problem.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": cursor})
	})
}
