package oauthas

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/token"
	"github.com/Nyv3n/webmcp-kit/httpx"
)

const deviceLimit = 4 << 10

// DeviceOptions configure the device authorization grant (RFC 8628) for the app's static clients.
type DeviceOptions struct {
	// TTL of a request (default 600 s), poll Interval (default 5 s), PendingCap of live pending requests
	// (default 1,000).
	TTL, Interval time.Duration
	PendingCap    int
	// Hints are the fields a script may send with the request (shown to the approver).
	Hints Schema
	// Form is what the approving person enters (e.g. a label or a lifetime).
	Form Schema
	// Approve may refuse an approval with an *httpx.Error (optional).
	Approve func(ctx context.Context, approver Caller, req DeviceRequest, form map[string]any) error
	// Issue mints the app credential on the first poll after approval, inside the request's transaction.
	// It returns the credential (shown once), its lifetime and extra answer fields.
	Issue func(ctx context.Context, tx *sql.Tx, req DeviceRequest) (credential string, ttl time.Duration, extra map[string]any, err error)
	// ResultPage renders GET /device outcomes (templates.Renderer.DeviceResult); default plain text.
	ResultPage func(w http.ResponseWriter, status int, title, message string)
}

// hintScope is the hint key that keeps the requested scope.
const hintScope = "scope"

func (s *Server) deviceAuthorize(w http.ResponseWriter, r *http.Request) {
	d := s.o.Device
	r.Body = http.MaxBytesReader(w, r.Body, deviceLimit)
	if err := r.ParseForm(); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			httpx.WriteProblem(w, r, err)
			return
		}
		oauthError(w, http.StatusBadRequest, "invalid_request", "The body must be a form (application/x-www-form-urlencoded).")
		return
	}
	f := r.PostForm
	sc, ok := s.staticClient(f.Get("client_id"))
	if !ok {
		oauthError(w, http.StatusUnauthorized, "invalid_client", "client_id must be one of the app's script clients.")
		return
	}
	scopes := strings.Fields(f.Get("scope"))
	if len(scopes) == 0 {
		scopes = sc.Scopes
	}
	for _, x := range scopes {
		if !slices.Contains(sc.Scopes, x) {
			oauthError(w, http.StatusBadRequest, "invalid_scope", "scope "+x+" is not offered to this client; offered: "+strings.Join(sc.Scopes, " ")+".")
			return
		}
	}
	raw := map[string]string{}
	for k, v := range f {
		if k == "client_id" || k == "scope" {
			continue
		}
		if len(v) != 1 {
			oauthError(w, http.StatusBadRequest, "invalid_request", "The hint "+k+" must appear once.")
			return
		}
		raw[k] = v[0]
	}
	hints, fe := d.Hints.parseForm(raw)
	if fe != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", fe.Detail)
		return
	}
	if len(scopes) > 0 {
		hints[hintScope] = strings.Join(scopes, " ")
	}
	plain, hash, err := s.o.Tokens.New(token.KindDeviceCode)
	if err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	now := s.now()
	var code string
	full := false
	err = s.s.InTx(r.Context(), func(tx *sql.Tx) error {
		n, err := s.s.CountPendingDevices(r.Context(), tx, now)
		if err != nil {
			return err
		}
		if n >= d.PendingCap {
			full = true
			return nil
		}
		for range 5 {
			if code, err = newUserCode(); err != nil {
				return err
			}
			if old, err := s.s.DeviceByUserCode(r.Context(), tx, code); errors.Is(err, ErrNotFound) || err == nil && old.Status != DevicePending {
				break
			}
		}
		_, err = s.s.CreateDevice(r.Context(), tx, DeviceRequest{DeviceHash: hash, UserCode: code, ClientID: sc.ID, Hints: hints,
			Status: DevicePending, Interval: d.Interval, CreatedAt: now, ExpiresAt: now.Add(d.TTL)})
		return err
	})
	if err != nil {
		httpx.WriteProblem(w, r, err)
		return
	}
	if full {
		oauthError(w, http.StatusBadRequest, "slow_down", "Too many sign-in requests are waiting; try again in a minute.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"device_code": plain, "user_code": code, "verification_uri": s.o.Issuer + "/device",
		"verification_uri_complete": s.o.Issuer + "/device?code=" + code,
		"expires_in":                int(d.TTL / time.Second), "interval": int(d.Interval / time.Second),
	})
}

// devicePoll answers the device_code grant; state changes commit even when the answer is an error.
func (s *Server) devicePoll(w http.ResponseWriter, r *http.Request) {
	d := s.o.Device
	f := r.PostForm
	hash, err := s.o.Tokens.Require(f.Get("device_code"), token.KindDeviceCode)
	if err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_grant", "The device_code is malformed.")
		return
	}
	now := s.now()
	var failure, desc string
	var answer map[string]any
	err = s.s.InTx(r.Context(), func(tx *sql.Tx) error {
		req, err := s.s.DeviceByHash(r.Context(), tx, hash)
		if errors.Is(err, ErrNotFound) || err == nil && req.ClientID != f.Get("client_id") {
			failure, desc = "invalid_grant", "The device_code is unknown or belongs to another client."
			return nil
		}
		if err != nil {
			return err
		}
		live := req.Status == DevicePending || req.Status == DeviceApproved
		if live && !now.Before(req.ExpiresAt) {
			req.Status = DeviceExpired
			failure, desc = "expired_token", "The request has expired; start again."
			return s.s.UpdateDevice(r.Context(), tx, req)
		}
		switch req.Status {
		case DevicePending:
			last := req.LastPollAt
			req.LastPollAt = &now
			if last != nil && now.Sub(*last) < req.Interval {
				req.Interval += 5 * time.Second
				failure, desc = "slow_down", "Polled too soon; wait the interval (raised by 5 seconds)."
			} else {
				failure, desc = "authorization_pending", "Waiting for a person to approve the code."
			}
			return s.s.UpdateDevice(r.Context(), tx, req)
		case DeviceDenied:
			failure, desc = "access_denied", "The request was denied."
			return nil
		case DeviceApproved:
		default:
			failure, desc = "expired_token", "The request has expired, was cancelled or was already used; start again."
			return nil
		}
		cred, ttl, extra, err := d.Issue(r.Context(), tx, req)
		if err != nil {
			return err
		}
		req.Status, req.CredentialRef, req.LastPollAt = DeviceIssued, token.Hint(cred), &now
		if err := s.s.UpdateDevice(r.Context(), tx, req); err != nil {
			return err
		}
		e := audit.Entry{Action: audit.CredentialIssue, Outcome: audit.OK, ActorID: req.ApprovedBy, TargetType: "credential",
			Target: token.Hint(cred), Detail: map[string]any{"via": "device", "client_id": req.ClientID}}
		if req.ApprovedBy != nil {
			e.Actor = "account:" + itoa(*req.ApprovedBy)
		}
		if err := s.recordTx(r.Context(), tx, e); err != nil {
			return err
		}
		answer = map[string]any{}
		maps.Copy(answer, extra)
		answer["access_token"], answer["token_type"], answer["expires_in"] = cred, "Bearer", int(ttl/time.Second)
		if sc, ok := req.Hints[hintScope].(string); ok {
			answer["scope"] = sc
		}
		return nil
	})
	switch {
	case err != nil:
		httpx.WriteProblem(w, r, err)
	case failure != "":
		oauthError(w, http.StatusBadRequest, failure, desc)
	default:
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, answer)
	}
}
