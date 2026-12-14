package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/Nyv3n/webmcp-kit/auth/allowlist"
	"github.com/Nyv3n/webmcp-kit/auth/oauthas"
	"github.com/Nyv3n/webmcp-kit/auth/token"
	"github.com/Nyv3n/webmcp-kit/httpx"
	"github.com/Nyv3n/webmcp-kit/sqlitex"
)

// ScriptTTL is how long a script credential from the device grant stays valid.
const ScriptTTL = 30 * 24 * time.Hour

// scriptCredentials issues, authenticates and revokes the app's own credential kind.
type scriptCredentials struct {
	db     *sqlitex.DB
	tokens *token.Registry
	allow  *allowlist.Service
	now    func() time.Time
}

func (c *scriptCredentials) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// issue mints the credential of an approved device request, inside the request's transaction.
func (c *scriptCredentials) issue(ctx context.Context, tx *sql.Tx, req oauthas.DeviceRequest) (string, time.Duration, map[string]any, error) {
	if req.ApprovedBy == nil {
		return "", 0, nil, errors.New("app: device request without approver")
	}
	label, _ := req.Decision["label"].(string)
	plain, err := c.insert(ctx, tx, *req.ApprovedBy, label)
	return plain, ScriptTTL, map[string]any{"label": label}, err
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (c *scriptCredentials) insert(ctx context.Context, q execer, accountID int64, label string) (string, error) {
	plain, hash, err := c.tokens.New(ScriptKind)
	if err != nil {
		return "", err
	}
	now := c.clock()
	_, err = q.ExecContext(ctx, `INSERT INTO script_credential(hash, account_id, name, hint, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		hash[:], accountID, label, token.Hint(plain), now.UnixMilli(), now.Add(ScriptTTL).UnixMilli())
	return plain, err
}

// Issue creates a script credential for accountID outside a device request (tests, admin tools).
func (a *App) Issue(ctx context.Context, accountID int64, label string) (string, error) {
	c := &scriptCredentials{db: a.DB, tokens: a.Tokens}
	return c.insert(ctx, a.DB.W, accountID, label)
}

// bearer authenticates script credentials on /api/v1; kit kinds are never accepted there.
func (c *scriptCredentials) bearer(r *http.Request, kind token.Kind, hash [32]byte) (httpx.Principal, error) {
	if kind != ScriptKind {
		return nil, &httpx.Error{Code: "unauthorized", Rule: "token-format", Detail: "This credential is not accepted here."}
	}
	var accountID int64
	err := c.db.R.QueryRowContext(r.Context(), `SELECT account_id FROM script_credential WHERE hash = ? AND expires_at > ?`,
		hash[:], c.clock().UnixMilli()).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &httpx.Error{Code: "unauthorized", Detail: "The credential is unknown, expired or revoked."}
	}
	if err != nil {
		return nil, err
	}
	acc, err := c.allow.Account(r.Context(), accountID)
	if err != nil || acc.DisabledAt != nil {
		return nil, &httpx.Error{Code: "unauthorized", Detail: "The credential's owner can no longer sign in."}
	}
	return &httpx.Caller{Kind: httpx.KindApp, AccountID: acc.ID, Email: acc.Email, Name: acc.Name, Admin: acc.Admin}, nil
}

// Kind, Label, Count and Revoke make the credentials part of the allow-list cascade: removing a person
// ends their script credentials in the same transaction.
func (*scriptCredentials) Kind() string  { return string(ScriptKind) }
func (*scriptCredentials) Label() string { return "Script credentials" }

func (c *scriptCredentials) Count(ctx context.Context, accountID int64) (int, []allowlist.Item, error) {
	rows, err := c.db.R.QueryContext(ctx, `SELECT name, hint FROM script_credential WHERE account_id = ? ORDER BY name`, accountID)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = rows.Close() }()
	var items []allowlist.Item
	for rows.Next() {
		var it allowlist.Item
		if err := rows.Scan(&it.Name, &it.Hint); err != nil {
			return 0, nil, err
		}
		items = append(items, it)
	}
	return len(items), items, rows.Err()
}

func (*scriptCredentials) Revoke(ctx context.Context, tx *sql.Tx, accountID int64) (int, error) {
	res, err := tx.ExecContext(ctx, `DELETE FROM script_credential WHERE account_id = ?`, accountID)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
