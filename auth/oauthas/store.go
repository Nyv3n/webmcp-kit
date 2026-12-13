package oauthas

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ErrNotFound is returned by stores for unknown rows.
var ErrNotFound = errors.New("oauthas: not found")

// Client is a registered OAuth client: dynamic (RFC 7591) or static (declared by the app, used by the
// device grant, never evicted).
type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
	Static       bool
	CreatedAt    time.Time
	LastUsedAt   time.Time
}

// Code is an authorization code (stored by hash, single use).
type Code struct {
	Hash                                    [32]byte
	ClientID                                string
	AccountID                               int64
	RedirectURI, Challenge, Resource, Scope string
	ExpiresAt                               time.Time
}

// Grant is an approved agent: one client acting for one person on one resource.
type Grant struct {
	ID                  int64
	ClientID            string
	ClientName          string
	AccountID           int64
	Resource, Scope     string
	AccessHash          [32]byte
	AccessExpiresAt     time.Time
	RefreshHash         [32]byte
	PrevRefreshHash     *[32]byte
	RefreshExpiresAt    time.Time
	CreatedAt, LastUsed time.Time
	RevokedAt           *time.Time
}

// Consent is a remembered approval.
type Consent struct {
	ClientID  string
	AccountID int64
	Resource  string
	Scope     string
	CreatedAt time.Time
}

// Device request states.
const (
	DevicePending   = "pending"
	DeviceApproved  = "approved"
	DeviceDenied    = "denied"
	DeviceIssued    = "issued"
	DeviceExpired   = "expired"
	DeviceCancelled = "cancelled"
)

// DeviceRequest is one device authorization (RFC 8628).
type DeviceRequest struct {
	ID            int64
	DeviceHash    [32]byte
	UserCode      string
	ClientID      string
	Hints         map[string]any
	Status        string
	Decision      map[string]any
	ApprovedBy    *int64
	CredentialRef string
	Interval      time.Duration
	CreatedAt     time.Time
	ExpiresAt     time.Time
	LastPollAt    *time.Time
}

// Store persists clients, codes, grants, consents and device requests. Methods with a *sql.Tx run
// inside InTx; a nil tx is allowed where noted.
type Store interface {
	InTx(ctx context.Context, fn func(*sql.Tx) error) error

	UpsertStaticClient(ctx context.Context, c Client) error
	CreateClient(ctx context.Context, tx *sql.Tx, c Client) error
	Client(ctx context.Context, id string) (Client, error)
	TouchClient(ctx context.Context, id string, at time.Time) error
	CountDynamicClients(ctx context.Context, tx *sql.Tx) (int, error)
	// EvictClient deletes the least recently used dynamic client without an active grant; false when none.
	EvictClient(ctx context.Context, tx *sql.Tx, now time.Time) (bool, error)

	CreateCode(ctx context.Context, c Code) error
	// ConsumeCode deletes and returns the code (single use, also when it turns out to be expired).
	ConsumeCode(ctx context.Context, tx *sql.Tx, hash [32]byte) (Code, error)

	CreateGrant(ctx context.Context, tx *sql.Tx, g Grant) (int64, error)
	GrantByAccess(ctx context.Context, hash [32]byte) (Grant, error)
	GrantByRefresh(ctx context.Context, tx *sql.Tx, hash [32]byte) (Grant, error)
	GrantByPrevRefresh(ctx context.Context, tx *sql.Tx, hash [32]byte) (Grant, error)
	Grant(ctx context.Context, tx *sql.Tx, id int64) (Grant, error)
	// RotateGrant stores the grant's new token hashes and expiries and its previous refresh hash.
	RotateGrant(ctx context.Context, tx *sql.Tx, g Grant) error
	RevokeGrant(ctx context.Context, tx *sql.Tx, id int64, at time.Time) error
	TouchGrant(ctx context.Context, id int64, at time.Time) error
	// Grants lists active grants of accountID (0: everyone's), newest first, with client names.
	Grants(ctx context.Context, accountID int64, now time.Time) ([]Grant, error)
	SaveConsent(ctx context.Context, tx *sql.Tx, c Consent) error
	// RevokeAccount revokes the account's active grants and deletes its codes and consents.
	RevokeAccount(ctx context.Context, tx *sql.Tx, accountID int64, at time.Time) (int, error)

	CreateDevice(ctx context.Context, tx *sql.Tx, d DeviceRequest) (int64, error)
	CountPendingDevices(ctx context.Context, tx *sql.Tx, now time.Time) (int, error)
	DeviceByHash(ctx context.Context, tx *sql.Tx, hash [32]byte) (DeviceRequest, error)
	// DeviceByUserCode returns the newest request with that user code (tx may be nil).
	DeviceByUserCode(ctx context.Context, tx *sql.Tx, code string) (DeviceRequest, error)
	UpdateDevice(ctx context.Context, tx *sql.Tx, d DeviceRequest) error
	// CancelDevices cancels pending or approved, not yet issued requests approved by accountID.
	CancelDevices(ctx context.Context, tx *sql.Tx, accountID int64) (int, error)
	CountCancellableDevices(ctx context.Context, accountID int64) (int, error)

	// DeleteExpired drops expired codes and device requests one day past expiry.
	DeleteExpired(ctx context.Context, now time.Time) error
}
