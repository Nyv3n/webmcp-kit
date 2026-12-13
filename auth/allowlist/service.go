package allowlist

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Nyv3n/webmcp-kit/audit"
	"github.com/Nyv3n/webmcp-kit/auth/oidc"
)

// Kit allow-list sources; apps register more through Options.Sources.
const (
	SourceAdmin     = "admin"
	SourceBootstrap = "bootstrap"
)

// Errors.
var (
	ErrLastAdmin     = errors.New("allowlist: the last active admin cannot lose admin rights")
	ErrAlreadyListed = errors.New("allowlist: the email is already on the allow-list")
	ErrNotFound      = errors.New("allowlist: not found")
	ErrEmailFormat   = errors.New("allowlist: not a plain email address")
	ErrSource        = errors.New("allowlist: unknown source")
	ErrNote          = errors.New("allowlist: note longer than 200 characters")
)

// Entry is an allow-list entry; Account is the account with that email, if it signed in once.
type Entry struct {
	Email, Source, AddedBy, Note string
	AddedAt                      time.Time
	Account                      *Account
}

// Account is a person who signed in at least once.
type Account struct {
	ID                                      int64
	Issuer, Subject, Email, Name            string
	Admin                                   bool
	CreatedAt                               time.Time
	LastLoginAt, DisabledAt, BindingResetAt *time.Time
}

// Store persists entries and accounts. Methods taking a *sql.Tx run inside InTx.
type Store interface {
	InTx(ctx context.Context, fn func(*sql.Tx) error) error
	List(ctx context.Context, q, cursor string) ([]Entry, string, error)
	Get(ctx context.Context, tx *sql.Tx, email string) (Entry, error) // ErrNotFound
	Add(ctx context.Context, tx *sql.Tx, e Entry) error               // ErrAlreadyListed
	Remove(ctx context.Context, tx *sql.Tx, email string) error
	AccountByEmail(ctx context.Context, tx *sql.Tx, email string) (Account, error) // ErrNotFound
	AccountByID(ctx context.Context, tx *sql.Tx, id int64) (Account, error)        // ErrNotFound; tx may be nil
	UpsertAccount(ctx context.Context, tx *sql.Tx, a Account) (Account, error)     // insert when ID is 0
	SetAdmin(ctx context.Context, tx *sql.Tx, id int64, admin bool) error
	SetDisabled(ctx context.Context, tx *sql.Tx, id int64, at *time.Time) error
	SetBindingReset(ctx context.Context, tx *sql.Tx, id int64, at *time.Time) error
	ActiveAdmins(ctx context.Context, tx *sql.Tx) (int, error)
}

// Options configure the service.
type Options struct {
	// AdminEmails bootstrap the allow-list: they are admitted (source bootstrap) and become admins on
	// first sign-in; removing an email later never demotes.
	AdminEmails []string
	// Sources are extra allow-list sources apps use (e.g. "member").
	Sources []string
	Audit   *audit.Log
	// Now is the clock (default time.Now).
	Now func() time.Time
}

// Actor is who changes the allow-list: a person (AccountID) or "breakglass"/"system" (AccountID 0).
type Actor struct {
	AccountID int64
	Label     string
}

// Refusal is an admission refusal; Reason is email-unverified, not-allow-listed, account-disabled or
// issuer-mismatch.
type Refusal struct{ Reason string }

func (r *Refusal) Error() string { return "allowlist: sign-in refused: " + r.Reason }

// Service decides admission and runs the removal cascade.
type Service struct {
	s      Store
	o      Options
	admins map[string]bool
	hooks  []RevokeHook
}

// New returns the service. hooks run in order on removal and disabling, inside the same transaction;
// the wiring passes the kit's hooks (sessions, agents, device requests) first, then the app's.
func New(s Store, o Options, hooks ...RevokeHook) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	admins := map[string]bool{}
	for _, e := range o.AdminEmails {
		if n, err := NormalizeEmail(e); err == nil {
			admins[n] = true
		}
	}
	return &Service{s: s, o: o, admins: admins, hooks: hooks}
}

func (s *Service) now() time.Time { return s.o.Now().UTC() }

func (s *Service) record(ctx context.Context, tx *sql.Tx, e audit.Entry) error {
	if s.o.Audit == nil {
		return nil
	}
	return s.o.Audit.Record(ctx, tx, e)
}

func actorEntry(a Actor, action, targetType, target string, detail map[string]any) audit.Entry {
	e := audit.Entry{Action: action, Outcome: audit.OK, Actor: a.Label, TargetType: targetType, Target: target, Detail: detail}
	if a.AccountID != 0 {
		id := a.AccountID
		e.ActorID = &id
	}
	return e
}

// Admit applies the admission rules to a verified identity, in order: email verified, on the allow-list
// (or an admin email), account not disabled, same issuer and subject (or a pending binding reset).
// Accepted identities get their account created or updated; refusals are *Refusal.
func (s *Service) Admit(ctx context.Context, id oidc.Identity) (Account, error) {
	if !id.EmailVerified {
		return Account{}, &Refusal{Reason: "email-unverified"}
	}
	email, err := NormalizeEmail(id.Email)
	if err != nil {
		return Account{}, &Refusal{Reason: "not-allow-listed"}
	}
	var acc Account
	err = s.s.InTx(ctx, func(tx *sql.Tx) error {
		now := s.now()
		if _, err := s.s.Get(ctx, tx, email); errors.Is(err, ErrNotFound) {
			if !s.admins[email] {
				return &Refusal{Reason: "not-allow-listed"}
			}
			if err := s.s.Add(ctx, tx, Entry{Email: email, Source: SourceBootstrap, AddedBy: "system", AddedAt: now}); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		existing, err := s.s.AccountByEmail(ctx, tx, email)
		switch {
		case errors.Is(err, ErrNotFound):
			acc = Account{Issuer: id.Issuer, Subject: id.Subject, Email: email, Name: id.Name, Admin: s.admins[email], CreatedAt: now, LastLoginAt: &now}
		case err != nil:
			return err
		default:
			acc = existing
			if acc.DisabledAt != nil {
				return &Refusal{Reason: "account-disabled"}
			}
			if acc.Issuer != id.Issuer || acc.Subject != id.Subject {
				if acc.BindingResetAt == nil {
					return &Refusal{Reason: "issuer-mismatch"}
				}
				acc.Issuer, acc.Subject, acc.BindingResetAt = id.Issuer, id.Subject, nil
				if err := s.record(ctx, tx, audit.Entry{Action: audit.AccountBinding, Outcome: audit.OK, Actor: email, ActorID: &acc.ID,
					TargetType: "account", Target: email, Detail: map[string]any{"issuer": id.Issuer}}); err != nil {
					return err
				}
			}
			acc.Name, acc.LastLoginAt = id.Name, &now
		}
		acc, err = s.s.UpsertAccount(ctx, tx, acc)
		return err
	})
	if err != nil {
		return Account{}, err
	}
	return acc, nil
}

// Account returns an account by id (ErrNotFound).
func (s *Service) Account(ctx context.Context, id int64) (Account, error) {
	return s.s.AccountByID(ctx, nil, id)
}

// List returns entries sorted by email, 100 per page; q filters by a substring of the email.
func (s *Service) List(ctx context.Context, q, cursor string) ([]Entry, string, error) {
	return s.s.List(ctx, strings.ToLower(strings.TrimSpace(q)), cursor)
}

// Add puts email on the allow-list with source (admin, or a registered app source).
func (s *Service) Add(ctx context.Context, actor Actor, email, note, source string) (Entry, error) {
	e, err := NormalizeEmail(email)
	if err != nil {
		return Entry{}, err
	}
	if source == "" {
		source = SourceAdmin
	}
	if source != SourceAdmin && !slices.Contains(s.o.Sources, source) {
		return Entry{}, ErrSource
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 200 {
		return Entry{}, ErrNote
	}
	entry := Entry{Email: e, Source: source, AddedBy: actor.Label, Note: note, AddedAt: s.now()}
	err = s.s.InTx(ctx, func(tx *sql.Tx) error {
		if err := s.s.Add(ctx, tx, entry); err != nil {
			return err
		}
		return s.record(ctx, tx, actorEntry(actor, audit.AllowlistAdd, "allowlist", e, map[string]any{"source": source}))
	})
	if err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// lastAdmin reports whether acc is the only active admin.
func (s *Service) lastAdmin(ctx context.Context, tx *sql.Tx, acc Account) (bool, error) {
	if !acc.Admin || acc.DisabledAt != nil {
		return false, nil
	}
	n, err := s.s.ActiveAdmins(ctx, tx)
	return n <= 1, err
}

// Remove deletes email from the allow-list and ends everything its account holds (cascade), in one
// transaction. Removing one's own entry is allowed. It returns the ended counts per kind.
func (s *Service) Remove(ctx context.Context, actor Actor, email string) (map[string]int, error) {
	e, err := NormalizeEmail(email)
	if err != nil {
		return nil, ErrNotFound
	}
	var ended map[string]int
	err = s.s.InTx(ctx, func(tx *sql.Tx) error {
		if _, err := s.s.Get(ctx, tx, e); err != nil {
			return err
		}
		ended = emptyCounts()
		acc, err := s.s.AccountByEmail(ctx, tx, e)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err == nil {
			if last, err := s.lastAdmin(ctx, tx, acc); err != nil {
				return err
			} else if last {
				return ErrLastAdmin
			}
		}
		if err := s.s.Remove(ctx, tx, e); err != nil {
			return err
		}
		if acc.ID != 0 {
			if ended, err = s.cascade(ctx, tx, acc.ID); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, actorEntry(actor, audit.AllowlistRemove, "allowlist", e, countsDetail(ended)))
	})
	if err != nil {
		return nil, err
	}
	return ended, nil
}

// SetAdmin grants or revokes admin rights (never the last active admin's).
func (s *Service) SetAdmin(ctx context.Context, actor Actor, id int64, admin bool) error {
	return s.s.InTx(ctx, func(tx *sql.Tx) error {
		acc, err := s.s.AccountByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if acc.Admin == admin {
			return nil
		}
		if !admin {
			if last, err := s.lastAdmin(ctx, tx, acc); err != nil {
				return err
			} else if last {
				return ErrLastAdmin
			}
		}
		if err := s.s.SetAdmin(ctx, tx, id, admin); err != nil {
			return err
		}
		action := audit.AdminGrant
		if !admin {
			action = audit.AdminRevoke
		}
		return s.record(ctx, tx, actorEntry(actor, action, "account", acc.Email, nil))
	})
}

// SetDisabled disables (running the cascade, keeping the entry) or enables an account.
func (s *Service) SetDisabled(ctx context.Context, actor Actor, id int64, disabled bool) (map[string]int, error) {
	ended := emptyCounts()
	err := s.s.InTx(ctx, func(tx *sql.Tx) error {
		acc, err := s.s.AccountByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if disabled == (acc.DisabledAt != nil) {
			return nil
		}
		action := audit.AccountEnable
		var at *time.Time
		if disabled {
			if last, err := s.lastAdmin(ctx, tx, acc); err != nil {
				return err
			} else if last {
				return ErrLastAdmin
			}
			now := s.now()
			at, action = &now, audit.AccountDisable
		}
		if err := s.s.SetDisabled(ctx, tx, id, at); err != nil {
			return err
		}
		if disabled {
			if ended, err = s.cascade(ctx, tx, id); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, actorEntry(actor, action, "account", acc.Email, countsDetail(ended)))
	})
	if err != nil {
		return nil, err
	}
	return ended, nil
}

// ResetBinding lets the account with email bind to a new issuer and subject at its next sign-in.
func (s *Service) ResetBinding(ctx context.Context, actor Actor, email string) error {
	e, err := NormalizeEmail(email)
	if err != nil {
		return ErrNotFound
	}
	return s.s.InTx(ctx, func(tx *sql.Tx) error {
		acc, err := s.s.AccountByEmail(ctx, tx, e)
		if err != nil {
			return err
		}
		now := s.now()
		if err := s.s.SetBindingReset(ctx, tx, acc.ID, &now); err != nil {
			return err
		}
		return s.record(ctx, tx, actorEntry(actor, audit.AccountBindingReset, "account", e, nil))
	})
}
