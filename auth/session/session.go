package session

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/Nyv3n/webmcp-kit/auth/allowlist"
	"github.com/Nyv3n/webmcp-kit/auth/token"
)

// touchEvery bounds how often last_seen is written.
const touchEvery = time.Minute

// ErrNotFound is returned by stores for an unknown session.
var ErrNotFound = errors.New("session: not found")

// Session is a server-side session; the cookie holds the session credential, the store its hash.
type Session struct {
	Hash                             [32]byte
	AccountID                        int64
	CreatedAt, LastSeenAt, ExpiresAt time.Time
}

// Store persists sessions.
type Store interface {
	Create(ctx context.Context, s Session) error
	Get(ctx context.Context, hash [32]byte) (Session, error) // ErrNotFound
	Touch(ctx context.Context, hash [32]byte, lastSeen, expires time.Time) error
	Delete(ctx context.Context, hash [32]byte) error
	DeleteForAccount(ctx context.Context, tx *sql.Tx, accountID int64) (int, error)
	CountForAccount(ctx context.Context, accountID int64) (int, error)
	DeleteExpired(ctx context.Context, now time.Time) (int, error)
}

// Options configure the manager.
type Options struct {
	// CookieName is the app's cookie name parameter ("<name>_session", "__Host-" prefixed on https).
	CookieName string
	// Secure: the public URL is https (cookies get Secure and the __Host- prefix).
	Secure bool
	// Idle and Max bound a session: expiry = min(last seen + Idle, created + Max). Max is also the
	// cookie's Max-Age.
	Idle, Max time.Duration
	Tokens    *token.Registry
	// Now is the clock (default time.Now).
	Now func() time.Time
}

// Manager starts, checks and ends sessions.
type Manager struct {
	s         Store
	o         Options
	name      string
	login     string
	signedOut string
}

// NewManager returns a manager.
func NewManager(s Store, o Options) *Manager {
	if o.Now == nil {
		o.Now = time.Now
	}
	m := &Manager{s: s, o: o}
	m.name, m.login = CookieNames(o.CookieName, o.Secure)
	m.signedOut = o.CookieName + "_signedout"
	if o.Secure {
		m.signedOut = "__Host-" + m.signedOut
	}
	return m
}

// LoginCookie returns the name of the login-state cookie.
func (m *Manager) LoginCookie() string { return m.login }

// SignedOutCookie returns the name of the cookie that marks a sign-out ("<name>_signedout", __Host- prefixed
// on https): the next sign-in then asks the provider for its account chooser.
func (m *Manager) SignedOutCookie() string { return m.signedOut }

// Secure reports whether cookies are set with Secure.
func (m *Manager) Secure() bool { return m.o.Secure }

// Start creates a session for accountID and sets the cookie.
func (m *Manager) Start(ctx context.Context, w http.ResponseWriter, accountID int64) (Session, error) {
	plain, hash, err := m.o.Tokens.New(token.KindSession)
	if err != nil {
		return Session{}, err
	}
	now := m.o.Now().UTC()
	s := Session{Hash: hash, AccountID: accountID, CreatedAt: now, LastSeenAt: now, ExpiresAt: m.expiry(now, now)}
	if err := m.s.Create(ctx, s); err != nil {
		return Session{}, err
	}
	m.set(w, m.name, plain, int(m.o.Max/time.Second))
	return s, nil
}

func (m *Manager) expiry(created, lastSeen time.Time) time.Time {
	idle, hard := lastSeen.Add(m.o.Idle), created.Add(m.o.Max)
	if idle.After(hard) {
		return hard
	}
	return idle
}

// HasCookie reports whether r carries a session cookie at all.
func (m *Manager) HasCookie(r *http.Request) bool {
	c, err := r.Cookie(m.name)
	return err == nil && c.Value != ""
}

// FromRequest returns the live session of r. An unknown, malformed or expired cookie is ok=false
// without error (callers expire the cookie with Clear). The session is touched at most once a minute.
func (m *Manager) FromRequest(r *http.Request) (Session, bool, error) {
	if !m.HasCookie(r) {
		return Session{}, false, nil
	}
	c, _ := r.Cookie(m.name)
	hash, err := m.o.Tokens.Require(c.Value, token.KindSession)
	if err != nil {
		return Session{}, false, nil //nolint:nilerr // a malformed cookie is no session
	}
	s, err := m.s.Get(r.Context(), hash)
	if errors.Is(err, ErrNotFound) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	now := m.o.Now().UTC()
	if !s.ExpiresAt.After(now) {
		return Session{}, false, nil
	}
	if now.Sub(s.LastSeenAt) >= touchEvery {
		s.LastSeenAt, s.ExpiresAt = now, m.expiry(s.CreatedAt, now)
		if err := m.s.Touch(r.Context(), hash, s.LastSeenAt, s.ExpiresAt); err != nil {
			return Session{}, false, err
		}
	}
	return s, true, nil
}

// End deletes the session of r and expires the cookie.
func (m *Manager) End(ctx context.Context, w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(m.name); err == nil {
		if hash, err := m.o.Tokens.Require(c.Value, token.KindSession); err == nil {
			if err := m.s.Delete(ctx, hash); err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
	}
	m.Clear(w)
	return nil
}

// Clear expires the session cookie.
func (m *Manager) Clear(w http.ResponseWriter) { m.set(w, m.name, "", -1) }

// Sweep deletes expired sessions (run it every few minutes).
func (m *Manager) Sweep(ctx context.Context) error {
	_, err := m.s.DeleteExpired(ctx, m.o.Now().UTC())
	return err
}

// RevokeHook ends a person's sessions when their access ends (kind "sessions").
func (m *Manager) RevokeHook() allowlist.RevokeHook { return hook{m} }

type hook struct{ m *Manager }

func (hook) Kind() string  { return "sessions" }
func (hook) Label() string { return "Sessions" }

func (h hook) Count(ctx context.Context, accountID int64) (int, []allowlist.Item, error) {
	n, err := h.m.s.CountForAccount(ctx, accountID)
	return n, nil, err
}

func (h hook) Revoke(ctx context.Context, tx *sql.Tx, accountID int64) (int, error) {
	return h.m.s.DeleteForAccount(ctx, tx, accountID)
}
