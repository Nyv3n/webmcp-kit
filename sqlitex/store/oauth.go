package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Nyv3n/webmcp-kit/auth/oauthas"
)

// OAuth implements oauthas.Store.
type OAuth struct{ base }

var _ oauthas.Store = (*OAuth)(nil)

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return oauthas.ErrNotFound
	}
	return err
}

// UpsertStaticClient creates or renames a static client.
func (s *OAuth) UpsertStaticClient(ctx context.Context, c oauthas.Client) error {
	_, err := s.db.W.ExecContext(ctx, `INSERT INTO oauth_client(id, name, redirect_uris, static, created_at, last_used_at) VALUES (?, ?, '[]', 1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, static = 1`, c.ID, c.Name, ms(c.CreatedAt), ms(c.CreatedAt))
	return err
}

// CreateClient inserts a dynamic client.
func (s *OAuth) CreateClient(ctx context.Context, tx *sql.Tx, c oauthas.Client) error {
	uris, err := json.Marshal(c.RedirectURIs)
	if err != nil {
		return err
	}
	_, err = s.wr(tx).ExecContext(ctx, `INSERT INTO oauth_client(id, name, redirect_uris, static, created_at, last_used_at) VALUES (?, ?, ?, 0, ?, ?)`,
		c.ID, c.Name, string(uris), ms(c.CreatedAt), ms(c.LastUsedAt))
	return err
}

// Client returns a client.
func (s *OAuth) Client(ctx context.Context, id string) (oauthas.Client, error) {
	c := oauthas.Client{ID: id}
	var uris string
	var created, used int64
	err := s.db.R.QueryRowContext(ctx, `SELECT name, redirect_uris, static, created_at, last_used_at FROM oauth_client WHERE id = ?`, id).
		Scan(&c.Name, &uris, &c.Static, &created, &used)
	if err != nil {
		return c, notFound(err)
	}
	c.CreatedAt, c.LastUsedAt = tm(created), tm(used)
	return c, json.Unmarshal([]byte(uris), &c.RedirectURIs)
}

// TouchClient records use.
func (s *OAuth) TouchClient(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.W.ExecContext(ctx, `UPDATE oauth_client SET last_used_at = ? WHERE id = ?`, ms(at), id)
	return err
}

// CountDynamicClients counts registered clients.
func (s *OAuth) CountDynamicClients(ctx context.Context, tx *sql.Tx) (int, error) {
	var n int
	err := s.rd(tx).QueryRowContext(ctx, `SELECT count(*) FROM oauth_client WHERE static = 0`).Scan(&n)
	return n, err
}

// EvictClient deletes the least recently used dynamic client without an active grant.
func (s *OAuth) EvictClient(ctx context.Context, tx *sql.Tx, now time.Time) (bool, error) {
	n, err := affected(s.wr(tx).ExecContext(ctx, `DELETE FROM oauth_client WHERE id = (
		SELECT c.id FROM oauth_client c WHERE c.static = 0 AND NOT EXISTS (
			SELECT 1 FROM oauth_grant g WHERE g.client_id = c.id AND g.revoked_at IS NULL AND g.refresh_expires_at > ?)
		ORDER BY c.last_used_at LIMIT 1)`, ms(now)))
	return n > 0, err
}

// CreateCode stores an authorization code.
func (s *OAuth) CreateCode(ctx context.Context, c oauthas.Code) error {
	_, err := s.db.W.ExecContext(ctx, `INSERT INTO oauth_code(hash, client_id, account_id, redirect_uri, challenge, resource, scope, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, c.Hash[:], c.ClientID, c.AccountID, c.RedirectURI, c.Challenge, c.Resource, c.Scope, ms(c.ExpiresAt))
	return err
}

// ConsumeCode deletes and returns a code.
func (s *OAuth) ConsumeCode(ctx context.Context, tx *sql.Tx, hash [32]byte) (oauthas.Code, error) {
	c := oauthas.Code{Hash: hash}
	var exp int64
	err := s.wr(tx).QueryRowContext(ctx, `DELETE FROM oauth_code WHERE hash = ?
		RETURNING client_id, account_id, redirect_uri, challenge, resource, scope, expires_at`, hash[:]).
		Scan(&c.ClientID, &c.AccountID, &c.RedirectURI, &c.Challenge, &c.Resource, &c.Scope, &exp)
	c.ExpiresAt = tm(exp)
	return c, notFound(err)
}

const grantCols = `g.id, g.client_id, c.name, g.account_id, g.resource, g.scope, g.access_hash, g.access_expires_at, g.refresh_hash,
	g.prev_refresh_hash, g.refresh_expires_at, g.created_at, g.last_used_at, g.revoked_at`

func scanGrant(sc scanner) (oauthas.Grant, error) {
	var g oauthas.Grant
	var access, refresh, prev []byte
	var ae, re, created, used int64
	var revoked sql.NullInt64
	err := sc.Scan(&g.ID, &g.ClientID, &g.ClientName, &g.AccountID, &g.Resource, &g.Scope, &access, &ae, &refresh, &prev, &re, &created, &used, &revoked)
	if err != nil {
		return g, notFound(err)
	}
	copy(g.AccessHash[:], access)
	copy(g.RefreshHash[:], refresh)
	if len(prev) == 32 {
		var p [32]byte
		copy(p[:], prev)
		g.PrevRefreshHash = &p
	}
	g.AccessExpiresAt, g.RefreshExpiresAt, g.CreatedAt, g.LastUsed, g.RevokedAt = tm(ae), tm(re), tm(created), tm(used), tmPtr(revoked)
	return g, nil
}

func (s *OAuth) grantWhere(ctx context.Context, q querier, where string, arg any) (oauthas.Grant, error) {
	return scanGrant(q.QueryRowContext(ctx, `SELECT `+grantCols+` FROM oauth_grant g JOIN oauth_client c ON c.id = g.client_id WHERE `+where, arg))
}

func hashArg(h *[32]byte) any {
	if h == nil {
		return nil
	}
	return h[:]
}

// CreateGrant inserts a grant.
func (s *OAuth) CreateGrant(ctx context.Context, tx *sql.Tx, g oauthas.Grant) (int64, error) {
	res, err := s.wr(tx).ExecContext(ctx, `INSERT INTO oauth_grant(client_id, account_id, resource, scope, access_hash, access_expires_at,
		refresh_hash, refresh_expires_at, created_at, last_used_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.ClientID, g.AccountID, g.Resource, g.Scope, g.AccessHash[:], ms(g.AccessExpiresAt), g.RefreshHash[:], ms(g.RefreshExpiresAt),
		ms(g.CreatedAt), ms(g.LastUsed))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GrantByAccess finds a grant by access hash.
func (s *OAuth) GrantByAccess(ctx context.Context, hash [32]byte) (oauthas.Grant, error) {
	return s.grantWhere(ctx, s.db.R, `g.access_hash = ?`, hash[:])
}

// GrantByRefresh finds a grant by its current refresh hash.
func (s *OAuth) GrantByRefresh(ctx context.Context, tx *sql.Tx, hash [32]byte) (oauthas.Grant, error) {
	return s.grantWhere(ctx, s.rd(tx), `g.refresh_hash = ?`, hash[:])
}

// GrantByPrevRefresh finds a grant by its previous refresh hash (reuse detection).
func (s *OAuth) GrantByPrevRefresh(ctx context.Context, tx *sql.Tx, hash [32]byte) (oauthas.Grant, error) {
	return s.grantWhere(ctx, s.rd(tx), `g.prev_refresh_hash = ?`, hash[:])
}

// Grant returns a grant by id.
func (s *OAuth) Grant(ctx context.Context, tx *sql.Tx, id int64) (oauthas.Grant, error) {
	return s.grantWhere(ctx, s.rd(tx), `g.id = ?`, id)
}

// RotateGrant stores new token hashes.
func (s *OAuth) RotateGrant(ctx context.Context, tx *sql.Tx, g oauthas.Grant) error {
	_, err := s.wr(tx).ExecContext(ctx, `UPDATE oauth_grant SET access_hash = ?, access_expires_at = ?, refresh_hash = ?, prev_refresh_hash = ?,
		refresh_expires_at = ?, last_used_at = ? WHERE id = ?`, g.AccessHash[:], ms(g.AccessExpiresAt), g.RefreshHash[:],
		hashArg(g.PrevRefreshHash), ms(g.RefreshExpiresAt), ms(g.LastUsed), g.ID)
	return err
}

// RevokeGrant revokes a grant and drops its token hashes.
func (s *OAuth) RevokeGrant(ctx context.Context, tx *sql.Tx, id int64, at time.Time) error {
	_, err := s.wr(tx).ExecContext(ctx, `UPDATE oauth_grant SET revoked_at = coalesce(revoked_at, ?), access_hash = NULL, refresh_hash = NULL
		WHERE id = ?`, ms(at), id)
	return err
}

// TouchGrant records use.
func (s *OAuth) TouchGrant(ctx context.Context, id int64, at time.Time) error {
	_, err := s.db.W.ExecContext(ctx, `UPDATE oauth_grant SET last_used_at = ? WHERE id = ?`, ms(at), id)
	return err
}

// Grants lists active grants.
func (s *OAuth) Grants(ctx context.Context, accountID int64, now time.Time) ([]oauthas.Grant, error) {
	rows, err := s.db.R.QueryContext(ctx, `SELECT `+grantCols+` FROM oauth_grant g JOIN oauth_client c ON c.id = g.client_id
		WHERE g.revoked_at IS NULL AND g.refresh_expires_at > ? AND (? = 0 OR g.account_id = ?) ORDER BY g.id DESC LIMIT 500`,
		ms(now), accountID, accountID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []oauthas.Grant
	for rows.Next() {
		g, err := scanGrant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SaveConsent stores a consent.
func (s *OAuth) SaveConsent(ctx context.Context, tx *sql.Tx, c oauthas.Consent) error {
	_, err := s.wr(tx).ExecContext(ctx, `INSERT INTO oauth_consent(client_id, account_id, resource, scope, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (client_id, account_id, resource) DO UPDATE SET scope = excluded.scope, created_at = excluded.created_at`,
		c.ClientID, c.AccountID, c.Resource, c.Scope, ms(c.CreatedAt))
	return err
}

// RevokeAccount revokes an account's grants and drops its codes and consents.
func (s *OAuth) RevokeAccount(ctx context.Context, tx *sql.Tx, accountID int64, at time.Time) (int, error) {
	q := s.wr(tx)
	n, err := affected(q.ExecContext(ctx, `UPDATE oauth_grant SET revoked_at = ?, access_hash = NULL, refresh_hash = NULL
		WHERE account_id = ? AND revoked_at IS NULL`, ms(at), accountID))
	if err != nil {
		return 0, err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM oauth_code WHERE account_id = ?`, accountID); err != nil {
		return 0, err
	}
	_, err = q.ExecContext(ctx, `DELETE FROM oauth_consent WHERE account_id = ?`, accountID)
	return n, err
}

func jsonText(m map[string]any) (any, error) {
	if m == nil {
		return nil, nil
	}
	b, err := json.Marshal(m)
	return string(b), err
}

// CreateDevice inserts a device request.
func (s *OAuth) CreateDevice(ctx context.Context, tx *sql.Tx, d oauthas.DeviceRequest) (int64, error) {
	hints, err := json.Marshal(d.Hints)
	if err != nil {
		return 0, err
	}
	if d.Hints == nil {
		hints = []byte("{}")
	}
	res, err := s.wr(tx).ExecContext(ctx, `INSERT INTO device_request(device_hash, user_code, client_id, hints, status, interval_s, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, d.DeviceHash[:], d.UserCode, d.ClientID, string(hints), d.Status,
		int64(d.Interval/time.Second), ms(d.CreatedAt), ms(d.ExpiresAt))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// CountPendingDevices counts live pending requests.
func (s *OAuth) CountPendingDevices(ctx context.Context, tx *sql.Tx, now time.Time) (int, error) {
	var n int
	err := s.rd(tx).QueryRowContext(ctx, `SELECT count(*) FROM device_request WHERE status = 'pending' AND expires_at > ?`, ms(now)).Scan(&n)
	return n, err
}

const deviceCols = `id, device_hash, user_code, client_id, hints, status, decision, approved_by, coalesce(credential_ref, ''), interval_s,
	created_at, expires_at, last_poll_at`

func scanDevice(sc scanner) (oauthas.DeviceRequest, error) {
	var d oauthas.DeviceRequest
	var hash []byte
	var hints string
	var decision sql.NullString
	var approver, poll sql.NullInt64
	var interval, created, exp int64
	err := sc.Scan(&d.ID, &hash, &d.UserCode, &d.ClientID, &hints, &d.Status, &decision, &approver, &d.CredentialRef, &interval, &created, &exp, &poll)
	if err != nil {
		return d, notFound(err)
	}
	copy(d.DeviceHash[:], hash)
	_ = json.Unmarshal([]byte(hints), &d.Hints)
	if decision.Valid {
		_ = json.Unmarshal([]byte(decision.String), &d.Decision)
	}
	if approver.Valid {
		v := approver.Int64
		d.ApprovedBy = &v
	}
	d.Interval, d.CreatedAt, d.ExpiresAt, d.LastPollAt = time.Duration(interval)*time.Second, tm(created), tm(exp), tmPtr(poll)
	return d, nil
}

// DeviceByHash finds a request by device code hash.
func (s *OAuth) DeviceByHash(ctx context.Context, tx *sql.Tx, hash [32]byte) (oauthas.DeviceRequest, error) {
	return scanDevice(s.rd(tx).QueryRowContext(ctx, `SELECT `+deviceCols+` FROM device_request WHERE device_hash = ?`, hash[:]))
}

// DeviceByUserCode finds the newest request with a user code.
func (s *OAuth) DeviceByUserCode(ctx context.Context, tx *sql.Tx, code string) (oauthas.DeviceRequest, error) {
	return scanDevice(s.rd(tx).QueryRowContext(ctx, `SELECT `+deviceCols+` FROM device_request WHERE user_code = ? ORDER BY id DESC LIMIT 1`, code))
}

// UpdateDevice stores the mutable fields of a request.
func (s *OAuth) UpdateDevice(ctx context.Context, tx *sql.Tx, d oauthas.DeviceRequest) error {
	decision, err := jsonText(d.Decision)
	if err != nil {
		return err
	}
	var approver, ref any
	if d.ApprovedBy != nil {
		approver = *d.ApprovedBy
	}
	if d.CredentialRef != "" {
		ref = d.CredentialRef
	}
	_, err = s.wr(tx).ExecContext(ctx, `UPDATE device_request SET status = ?, decision = ?, approved_by = ?, credential_ref = ?, interval_s = ?,
		last_poll_at = ? WHERE id = ?`, d.Status, decision, approver, ref, int64(d.Interval/time.Second), msPtr(d.LastPollAt), d.ID)
	return err
}

// CancelDevices cancels requests approved by an account and not yet issued.
func (s *OAuth) CancelDevices(ctx context.Context, tx *sql.Tx, accountID int64) (int, error) {
	return affected(s.wr(tx).ExecContext(ctx, `UPDATE device_request SET status = 'cancelled' WHERE approved_by = ? AND status = 'approved'`, accountID))
}

// CountCancellableDevices counts what CancelDevices would cancel.
func (s *OAuth) CountCancellableDevices(ctx context.Context, accountID int64) (int, error) {
	var n int
	err := s.db.R.QueryRowContext(ctx, `SELECT count(*) FROM device_request WHERE approved_by = ? AND status = 'approved'`, accountID).Scan(&n)
	return n, err
}

// DeleteExpired drops expired codes and old device requests.
func (s *OAuth) DeleteExpired(ctx context.Context, now time.Time) error {
	if _, err := s.db.W.ExecContext(ctx, `DELETE FROM oauth_code WHERE expires_at <= ?`, ms(now)); err != nil {
		return err
	}
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM device_request WHERE expires_at <= ?`, ms(now.Add(-24*time.Hour)))
	return err
}
