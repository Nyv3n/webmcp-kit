package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Nyv3n/webmcp-kit/auth/session"
)

// Sessions implements session.Store.
type Sessions struct{ base }

var _ session.Store = (*Sessions)(nil)

// Create stores a session.
func (s *Sessions) Create(ctx context.Context, x session.Session) error {
	_, err := s.db.W.ExecContext(ctx, `INSERT INTO session(hash, account_id, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		x.Hash[:], x.AccountID, ms(x.CreatedAt), ms(x.LastSeenAt), ms(x.ExpiresAt))
	return err
}

// Get returns a session by hash.
func (s *Sessions) Get(ctx context.Context, hash [32]byte) (session.Session, error) {
	x := session.Session{Hash: hash}
	var c, l, e int64
	err := s.db.R.QueryRowContext(ctx, `SELECT account_id, created_at, last_seen_at, expires_at FROM session WHERE hash = ?`, hash[:]).
		Scan(&x.AccountID, &c, &l, &e)
	if errors.Is(err, sql.ErrNoRows) {
		return x, session.ErrNotFound
	}
	x.CreatedAt, x.LastSeenAt, x.ExpiresAt = tm(c), tm(l), tm(e)
	return x, err
}

// Touch updates last_seen_at and expires_at.
func (s *Sessions) Touch(ctx context.Context, hash [32]byte, seen, expires time.Time) error {
	_, err := s.db.W.ExecContext(ctx, `UPDATE session SET last_seen_at = ?, expires_at = ? WHERE hash = ?`, ms(seen), ms(expires), hash[:])
	return err
}

// Delete removes one session.
func (s *Sessions) Delete(ctx context.Context, hash [32]byte) error {
	_, err := s.db.W.ExecContext(ctx, `DELETE FROM session WHERE hash = ?`, hash[:])
	return err
}

// DeleteForAccount removes every session of an account.
func (s *Sessions) DeleteForAccount(ctx context.Context, tx *sql.Tx, id int64) (int, error) {
	return affected(s.wr(tx).ExecContext(ctx, `DELETE FROM session WHERE account_id = ?`, id))
}

// CountForAccount counts an account's sessions.
func (s *Sessions) CountForAccount(ctx context.Context, id int64) (int, error) {
	var n int
	err := s.db.R.QueryRowContext(ctx, `SELECT count(*) FROM session WHERE account_id = ? AND expires_at > ?`, id, ms(time.Now())).Scan(&n)
	return n, err
}

// DeleteExpired removes sessions past expiry.
func (s *Sessions) DeleteExpired(ctx context.Context, now time.Time) (int, error) {
	return affected(s.db.W.ExecContext(ctx, `DELETE FROM session WHERE expires_at <= ?`, ms(now)))
}
