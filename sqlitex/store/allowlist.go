package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Nyv3n/webmcp-kit/auth/allowlist"
)

// AllowList implements allowlist.Store.
type AllowList struct{ base }

var _ allowlist.Store = (*AllowList)(nil)

const pageSize = 100

const accountCols = `a.id, a.issuer, a.subject, a.email, a.name, a.admin, a.created_at, a.last_login_at, a.disabled_at, a.binding_reset_at`

type scanner interface{ Scan(dest ...any) error }

func scanAccount(s scanner) (allowlist.Account, error) {
	var a allowlist.Account
	var created int64
	var last, disabled, reset sql.NullInt64
	err := s.Scan(&a.ID, &a.Issuer, &a.Subject, &a.Email, &a.Name, &a.Admin, &created, &last, &disabled, &reset)
	if errors.Is(err, sql.ErrNoRows) {
		return a, allowlist.ErrNotFound
	}
	a.CreatedAt, a.LastLoginAt, a.DisabledAt, a.BindingResetAt = tm(created), tmPtr(last), tmPtr(disabled), tmPtr(reset)
	return a, err
}

// List returns entries with their accounts, sorted by email; cursor is the last email of the previous page.
func (s *AllowList) List(ctx context.Context, q, cursor string) ([]allowlist.Entry, string, error) {
	rows, err := s.db.R.QueryContext(ctx, `SELECT e.email, e.source, e.added_by, e.added_at, coalesce(e.note, ''),
		a.id IS NOT NULL, coalesce(a.id, 0), coalesce(a.issuer, ''), coalesce(a.subject, ''), coalesce(a.email, ''),
		coalesce(a.name, ''), coalesce(a.admin, 0), coalesce(a.created_at, 0), a.last_login_at, a.disabled_at, a.binding_reset_at
		FROM allowlist_entry e LEFT JOIN account a ON a.email = e.email
		WHERE e.email > ? AND instr(e.email, ?) > 0 ORDER BY e.email LIMIT ?`, cursor, q, pageSize+1)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	var out []allowlist.Entry
	for rows.Next() {
		var e allowlist.Entry
		var added int64
		var has bool
		var a allowlist.Account
		var created int64
		var last, disabled, reset sql.NullInt64
		if err := rows.Scan(&e.Email, &e.Source, &e.AddedBy, &added, &e.Note, &has, &a.ID, &a.Issuer, &a.Subject, &a.Email,
			&a.Name, &a.Admin, &created, &last, &disabled, &reset); err != nil {
			return nil, "", err
		}
		e.AddedAt = tm(added)
		if has {
			a.CreatedAt, a.LastLoginAt, a.DisabledAt, a.BindingResetAt = tm(created), tmPtr(last), tmPtr(disabled), tmPtr(reset)
			e.Account = &a
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > pageSize {
		out = out[:pageSize]
		next = out[pageSize-1].Email
	}
	return out, next, nil
}

// Get returns one entry.
func (s *AllowList) Get(ctx context.Context, tx *sql.Tx, email string) (allowlist.Entry, error) {
	var e allowlist.Entry
	var added int64
	err := s.rd(tx).QueryRowContext(ctx, `SELECT email, source, added_by, added_at, coalesce(note, '') FROM allowlist_entry WHERE email = ?`,
		email).Scan(&e.Email, &e.Source, &e.AddedBy, &added, &e.Note)
	if errors.Is(err, sql.ErrNoRows) {
		return e, allowlist.ErrNotFound
	}
	e.AddedAt = tm(added)
	return e, err
}

// Add inserts an entry.
func (s *AllowList) Add(ctx context.Context, tx *sql.Tx, e allowlist.Entry) error {
	var note any
	if e.Note != "" {
		note = e.Note
	}
	_, err := s.wr(tx).ExecContext(ctx, `INSERT INTO allowlist_entry(email, source, added_by, added_at, note) VALUES (?, ?, ?, ?, ?)`,
		e.Email, e.Source, e.AddedBy, ms(e.AddedAt), note)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return allowlist.ErrAlreadyListed
	}
	return err
}

// Remove deletes an entry.
func (s *AllowList) Remove(ctx context.Context, tx *sql.Tx, email string) error {
	n, err := affected(s.wr(tx).ExecContext(ctx, `DELETE FROM allowlist_entry WHERE email = ?`, email))
	if err == nil && n == 0 {
		return allowlist.ErrNotFound
	}
	return err
}

// AccountByEmail returns the account with email.
func (s *AllowList) AccountByEmail(ctx context.Context, tx *sql.Tx, email string) (allowlist.Account, error) {
	return scanAccount(s.rd(tx).QueryRowContext(ctx, `SELECT `+accountCols+` FROM account a WHERE a.email = ?`, email))
}

// AccountByID returns the account with id.
func (s *AllowList) AccountByID(ctx context.Context, tx *sql.Tx, id int64) (allowlist.Account, error) {
	return scanAccount(s.rd(tx).QueryRowContext(ctx, `SELECT `+accountCols+` FROM account a WHERE a.id = ?`, id))
}

// UpsertAccount inserts (ID 0) or updates an account.
func (s *AllowList) UpsertAccount(ctx context.Context, tx *sql.Tx, a allowlist.Account) (allowlist.Account, error) {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	if a.ID == 0 {
		res, err := s.wr(tx).ExecContext(ctx, `INSERT INTO account(issuer, subject, email, name, admin, created_at, last_login_at, disabled_at, binding_reset_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.Issuer, a.Subject, a.Email, a.Name, a.Admin, ms(a.CreatedAt),
			msPtr(a.LastLoginAt), msPtr(a.DisabledAt), msPtr(a.BindingResetAt))
		if err != nil {
			return a, err
		}
		a.ID, err = res.LastInsertId()
		return a, err
	}
	_, err := s.wr(tx).ExecContext(ctx, `UPDATE account SET issuer = ?, subject = ?, email = ?, name = ?, admin = ?, last_login_at = ?,
		disabled_at = ?, binding_reset_at = ? WHERE id = ?`, a.Issuer, a.Subject, a.Email, a.Name, a.Admin,
		msPtr(a.LastLoginAt), msPtr(a.DisabledAt), msPtr(a.BindingResetAt), a.ID)
	return a, err
}

func (s *AllowList) set(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	n, err := affected(s.wr(tx).ExecContext(ctx, query, args...))
	if err == nil && n == 0 {
		return allowlist.ErrNotFound
	}
	return err
}

// SetAdmin sets the admin flag.
func (s *AllowList) SetAdmin(ctx context.Context, tx *sql.Tx, id int64, admin bool) error {
	return s.set(ctx, tx, `UPDATE account SET admin = ? WHERE id = ?`, admin, id)
}

// SetDisabled sets or clears disabled_at.
func (s *AllowList) SetDisabled(ctx context.Context, tx *sql.Tx, id int64, at *time.Time) error {
	return s.set(ctx, tx, `UPDATE account SET disabled_at = ? WHERE id = ?`, msPtr(at), id)
}

// SetBindingReset sets or clears binding_reset_at.
func (s *AllowList) SetBindingReset(ctx context.Context, tx *sql.Tx, id int64, at *time.Time) error {
	return s.set(ctx, tx, `UPDATE account SET binding_reset_at = ? WHERE id = ?`, msPtr(at), id)
}

// ActiveAdmins counts admins that are not disabled.
func (s *AllowList) ActiveAdmins(ctx context.Context, tx *sql.Tx) (int, error) {
	var n int
	err := s.rd(tx).QueryRowContext(ctx, `SELECT count(*) FROM account WHERE admin = 1 AND disabled_at IS NULL`).Scan(&n)
	return n, err
}
