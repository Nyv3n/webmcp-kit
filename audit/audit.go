package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/Nyv3n/webmcp-kit/logx"
)

// Outcome is the result of an audited action.
type Outcome string

// Outcomes.
const (
	OK     Outcome = "ok"
	Denied Outcome = "denied"
	Failed Outcome = "failed"
)

// Shared action names. Apps add their own in the same "<area>.<verb>" form.
const (
	SigninOK            = "signin.ok"
	SigninRefused       = "signin.refused"
	Signout             = "signout"
	AllowlistAdd        = "allowlist.add"
	AllowlistRemove     = "allowlist.remove"
	AdminGrant          = "admin.grant"
	AdminRevoke         = "admin.revoke"
	AccountDisable      = "account.disable"
	AccountEnable       = "account.enable"
	AccountBindingReset = "account.binding_reset"
	AccountBinding      = "account.binding"
	AgentApprove        = "agent.approve"
	AgentDeny           = "agent.deny"
	AgentRevoke         = "agent.revoke"
	CredentialIssue     = "credential.issue"  //nolint:gosec // G101: an audit action name, not a credential
	CredentialRevoke    = "credential.revoke" //nolint:gosec // G101: an audit action name, not a credential
	DeviceApprove       = "device.approve"
	DeviceDeny          = "device.deny"
	BreakglassUse       = "breakglass.use"
	RateLimitHit        = "ratelimit.hit"
)

// MaxDetail bounds the JSON size of Entry.Detail; larger details are replaced by {"truncated": true}.
const MaxDetail = 4 << 10

// Entry is one audit record. Detail never holds secrets.
type Entry struct {
	ID         int64
	At         time.Time
	ActorID    *int64
	Actor      string
	Action     string
	TargetType string
	Target     string
	Outcome    Outcome
	RemoteAddr string
	RequestID  string
	Detail     map[string]any
}

// Filter selects entries for List, newest first. Action and Actor match any part of the stored value, ignoring case
// (so "alice" finds "user:alice@example.test"); Outcome matches exactly. Cursor is the opaque next_cursor of the
// previous page.
type Filter struct {
	Limit                          int
	Action, Outcome, Actor, Cursor string
}

// Store persists entries (append-only).
type Store interface {
	Append(ctx context.Context, tx *sql.Tx, e Entry) error
	List(ctx context.Context, f Filter) ([]Entry, string, error)
	DeleteBefore(ctx context.Context, t time.Time) (int64, error)
}

// Log records audit entries.
type Log struct {
	store Store
	log   *slog.Logger
	now   func() time.Time
}

// New returns a log over s; log receives a line for every entry that cannot be stored.
func New(s Store, log *slog.Logger) *Log {
	if log == nil {
		log = slog.Default()
	}
	return &Log{store: s, log: log, now: time.Now}
}

// Actor is who acts in a request: set by the HTTP chain after authentication.
type Actor struct {
	ID    *int64
	Label string // email, "breakglass", "agent:<grant id>", "system"
	Admin bool
}

type actorKey struct{}

// WithActor stores the authenticated actor in ctx.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom returns the actor stored by WithActor.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}

var actionRe = regexp.MustCompile(`^[a-z_]+(\.[a-z_]+)?$`)

// actionFilterRe is what an action filter may hold: part of an action name, as typed so far.
var actionFilterRe = regexp.MustCompile(`^[A-Za-z_.]{1,64}$`)

// Record appends e inside tx (nil: its own write). Empty fields are filled from ctx: request id and
// client address from the HTTP chain, actor from WithActor ("anonymous" without one), time now.
func (l *Log) Record(ctx context.Context, tx *sql.Tx, e Entry) error {
	if !actionRe.MatchString(e.Action) {
		return fmt.Errorf("audit: action %q must look like area.verb in lower case", e.Action)
	}
	switch e.Outcome {
	case OK, Denied, Failed:
	default:
		return fmt.Errorf("audit: outcome %q must be ok, denied or failed", e.Outcome)
	}
	id, client := logx.RequestFrom(ctx)
	if e.RequestID == "" {
		e.RequestID = id
	}
	if e.RemoteAddr == "" {
		e.RemoteAddr = client
	}
	if e.Actor == "" {
		if a, ok := ActorFrom(ctx); ok && a.Label != "" {
			e.Actor, e.ActorID = a.Label, a.ID
		} else {
			e.Actor = "anonymous"
		}
	}
	if e.At.IsZero() {
		e.At = l.now()
	}
	e.At = e.At.UTC()
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	if b, err := json.Marshal(e.Detail); err != nil || len(b) > MaxDetail {
		e.Detail = map[string]any{"truncated": true}
	}
	if err := l.store.Append(ctx, tx, e); err != nil {
		l.log.ErrorContext(ctx, "audit entry not stored", "action", e.Action, "error", err)
		return err
	}
	return nil
}

// List returns entries newest first.
func (l *Log) List(ctx context.Context, f Filter) ([]Entry, string, error) {
	return l.store.List(ctx, f)
}
