package oauthas

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/httpx"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func (s *Server) resultPage(w http.ResponseWriter, status int, title, message string) {
	if p := s.o.Device.ResultPage; p != nil {
		p(w, status, title, message)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(title + ": " + message + "\n"))
}

// liveRequest returns the pending, unexpired request with user code raw.
func (s *Server) liveRequest(r *http.Request, raw string) (DeviceRequest, bool, error) {
	code := normalizeUserCode(raw)
	if code == "" {
		return DeviceRequest{}, false, ErrNotFound
	}
	req, err := s.s.DeviceByUserCode(r.Context(), nil, code)
	if err != nil {
		return req, false, err
	}
	return req, req.Status == DevicePending && s.now().Before(req.ExpiresAt), nil
}

// devicePage is GET /device: known pending code → the SPA's approval screen.
func (s *Server) devicePage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.caller(r); !ok {
		http.Redirect(w, r, "/auth/login?return_to="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
		return
	}
	raw := r.URL.Query().Get("code")
	if raw == "" {
		http.Redirect(w, r, "/#/device", http.StatusFound)
		return
	}
	req, live, err := s.liveRequest(r, raw)
	switch {
	case errors.Is(err, ErrNotFound):
		s.resultPage(w, http.StatusNotFound, "Code not found", "This code is not known. Check it, or start the script again.")
	case err != nil:
		httpx.WriteProblem(w, r, err)
	case !live:
		s.resultPage(w, http.StatusGone, "Code expired", "This code has expired or was already used; start the script again.")
	default:
		http.Redirect(w, r, "/#/device?code="+req.UserCode, http.StatusFound)
	}
}

var deviceNotFound = &httpx.Error{Code: "not-found", Detail: "No pending request has this code; it may have expired.",
	Suggestion: "start the script again to get a new code"}

func (s *Server) deviceInfo(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.person(w, r); !ok {
		return
	}
	req, live, err := s.liveRequest(r, r.PathValue("code"))
	if errors.Is(err, ErrNotFound) || err == nil && !live {
		httpx.WriteProblem(w, r, deviceNotFound)
		return
	}
	if err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	name := req.ClientID
	if c, ok := s.staticClient(req.ClientID); ok {
		name = c.Name
	}
	form := s.o.Device.Form
	if form == nil {
		form = Schema{}
	}
	hints := req.Hints
	if hints == nil {
		hints = map[string]any{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user_code": req.UserCode, "client_name": name, "hints": hints,
		"expires_at": req.ExpiresAt.Format(time.RFC3339), "status": req.Status, "form": form})
}

func (s *Server) deviceDecision(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := s.person(w, r)
		if !ok {
			return
		}
		req, live, err := s.liveRequest(r, r.PathValue("code"))
		if errors.Is(err, ErrNotFound) || err == nil && !live {
			httpx.WriteProblem(w, r, deviceNotFound)
			return
		}
		if err != nil {
			httpx.WriteProblem(w, r, err)
			return
		}
		action := audit.DeviceDeny
		if approve {
			var values map[string]any
			if err := httpx.DecodeJSON(r, &values); err != nil {
				httpx.WriteProblem(w, r, err)
				return
			}
			form, fe := s.o.Device.Form.Validate(values)
			if fe != nil {
				httpx.WriteProblem(w, r, &httpx.Error{Code: "invalid-input", Field: fe.Field, Rule: fe.Rule, Detail: fe.Detail})
				return
			}
			if s.o.Device.Approve != nil {
				if err := s.o.Device.Approve(r.Context(), c, req, form); err != nil {
					httpx.WriteProblem(w, r, err)
					return
				}
			}
			id := c.AccountID
			req.Status, req.Decision, req.ApprovedBy, action = DeviceApproved, form, &id, audit.DeviceApprove
		} else {
			req.Status = DeviceDenied
		}
		if err := s.s.UpdateDevice(r.Context(), nil, req); err != nil {
			httpx.WriteProblem(w, r, err)
			return
		}
		s.record(r.Context(), actorEntry(c, action, "device", req.UserCode, audit.OK, map[string]any{"client_id": req.ClientID}))
		w.WriteHeader(http.StatusNoContent)
	}
}
