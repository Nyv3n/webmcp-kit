package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Nyv3n/webmcp-kit/auth/allowlist"
	"github.com/Nyv3n/webmcp-kit/httpx"
)

// AllowList serves the allow-list and account REST (admins and the admin token only).
func AllowList(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/allowlist", d.admin(d.listEntries))
	mux.HandleFunc("POST /api/v1/allowlist", d.admin(d.addEntry))
	mux.HandleFunc("GET /api/v1/allowlist/{email}/impact", d.admin(d.impact))
	mux.HandleFunc("DELETE /api/v1/allowlist/{email}", d.admin(d.removeEntry))
	mux.HandleFunc("POST /api/v1/allowlist/{email}/binding-reset", d.admin(d.bindingReset))
	mux.HandleFunc("PATCH /api/v1/accounts/{id}", d.admin(d.patchAccount))
	return mux
}

func (d Deps) admin(next func(http.ResponseWriter, *http.Request, httpx.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := httpx.PrincipalFrom(r.Context())
		switch {
		case !ok:
			httpx.WriteProblem(w, r, &httpx.Error{Code: "unauthorized", Detail: "Sign in first."})
		case !p.Admin:
			httpx.WriteProblem(w, r, &httpx.Error{Code: "forbidden", Rule: "admin-required", Detail: "Only admins manage who may sign in."})
		default:
			next(w, r, p)
		}
	}
}

func timeOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func accountJSON(a allowlist.Account) map[string]any {
	return map[string]any{"id": a.ID, "email": a.Email, "name": a.Name, "admin": a.Admin, "disabled": a.DisabledAt != nil,
		"last_login_at": timeOrNil(a.LastLoginAt)}
}

func entryJSON(e allowlist.Entry) map[string]any {
	var acc any
	if e.Account != nil {
		acc = accountJSON(*e.Account)
	}
	return map[string]any{"email": e.Email, "source": e.Source, "added_by": e.AddedBy, "added_at": e.AddedAt.UTC().Format(time.RFC3339),
		"note": e.Note, "account": acc}
}

// allowListError maps service errors to problems.
func allowListError(err error) error {
	switch {
	case errors.Is(err, allowlist.ErrEmailFormat):
		return &httpx.Error{Code: "invalid-input", Field: "email", Rule: "email-format",
			Detail: "email must be one plain address such as name@example.org.", Suggestion: "name@example.org"}
	case errors.Is(err, allowlist.ErrNote):
		return &httpx.Error{Code: "invalid-input", Field: "note", Rule: "length", Detail: "note must have at most 200 characters."}
	case errors.Is(err, allowlist.ErrSource):
		return &httpx.Error{Code: "invalid-input", Field: "source", Rule: "source", Detail: "source is not a known allow-list source."}
	case errors.Is(err, allowlist.ErrAlreadyListed):
		return &httpx.Error{Code: "conflict", Field: "email", Rule: "already-listed", Detail: "This email is already on the allow-list."}
	case errors.Is(err, allowlist.ErrNotFound):
		return &httpx.Error{Code: "not-found", Detail: "No such allow-list entry or account."}
	case errors.Is(err, allowlist.ErrLastAdmin):
		return &httpx.Error{Code: "conflict", Rule: "last-admin", Detail: "This is the last active admin.",
			Suggestion: "grant admin to someone else first"}
	}
	return err
}

func (d Deps) listEntries(w http.ResponseWriter, r *http.Request, _ httpx.Principal) {
	q := r.URL.Query()
	entries, next, err := d.Allow.List(r.Context(), q.Get("q"), q.Get("cursor"))
	if err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	items := make([]map[string]any, len(entries))
	for i, e := range entries {
		items[i] = entryJSON(e)
	}
	var nc any
	if next != "" {
		nc = next
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nc})
}

func (d Deps) addEntry(w http.ResponseWriter, r *http.Request, p httpx.Principal) {
	var body struct {
		Email string `json:"email"`
		Note  string `json:"note"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	e, err := d.Allow.Add(r.Context(), actor(p), body.Email, body.Note, allowlist.SourceAdmin)
	if err != nil {
		httpx.WriteProblem(w, r, allowListError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, entryJSON(e))
}

func (d Deps) impact(w http.ResponseWriter, r *http.Request, _ httpx.Principal) {
	imp, err := d.Allow.Impact(r.Context(), r.PathValue("email"))
	if err != nil {
		httpx.WriteProblem(w, r, allowListError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, imp)
}

func (d Deps) removeEntry(w http.ResponseWriter, r *http.Request, p httpx.Principal) {
	ended, err := d.Allow.Remove(r.Context(), actor(p), r.PathValue("email"))
	if err != nil {
		httpx.WriteProblem(w, r, allowListError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ended": ended})
}

func (d Deps) bindingReset(w http.ResponseWriter, r *http.Request, p httpx.Principal) {
	if err := d.Allow.ResetBinding(r.Context(), actor(p), r.PathValue("email")); err != nil {
		httpx.WriteProblem(w, r, allowListError(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) patchAccount(w http.ResponseWriter, r *http.Request, p httpx.Principal) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteProblem(w, r, allowListError(allowlist.ErrNotFound))
		return
	}
	var body struct {
		Admin    *bool `json:"admin"`
		Disabled *bool `json:"disabled"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	if _, err := d.Allow.Account(r.Context(), id); err != nil {
		httpx.WriteProblem(w, r, allowListError(err))
		return
	}
	if body.Admin != nil {
		if err := d.Allow.SetAdmin(r.Context(), actor(p), id, *body.Admin); err != nil {
			httpx.WriteProblem(w, r, allowListError(err))
			return
		}
	}
	if body.Disabled != nil {
		if _, err := d.Allow.SetDisabled(r.Context(), actor(p), id, *body.Disabled); err != nil {
			httpx.WriteProblem(w, r, allowListError(err))
			return
		}
	}
	acc, err := d.Allow.Account(r.Context(), id)
	if err != nil {
		httpx.WriteProblem(w, r, allowListError(err))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, accountJSON(acc))
}
