// Package store implements the kit's store interfaces (allow-list and accounts, sessions, audit, OAuth
// and device requests) on the reference schema sqlitex.ReferenceSchema. Apps that keep the reference
// tables use it as is; others implement the interfaces on their own tables.
//
// Allowed imports: the standard library, sqlitex and the auth, audit and oauthas packages whose
// interfaces it implements.
package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Nyv3n/webmcp-kit/sqlitex"
)

// Stores bundles one implementation per interface.
type Stores struct {
	AllowList *AllowList
	Sessions  *Sessions
	Audit     *Audit
	OAuth     *OAuth
}

// New returns the stores over db (its schema must include sqlitex.ReferenceSchema).
func New(db *sqlitex.DB) *Stores {
	b := base{db: db}
	return &Stores{AllowList: &AllowList{b}, Sessions: &Sessions{b}, Audit: &Audit{b}, OAuth: &OAuth{b}}
}

type base struct{ db *sqlitex.DB }

type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// rd reads inside tx or from the read pool.
func (b base) rd(tx *sql.Tx) querier {
	if tx != nil {
		return tx
	}
	return b.db.R
}

// wr writes inside tx or on the writer connection.
func (b base) wr(tx *sql.Tx) querier {
	if tx != nil {
		return tx
	}
	return b.db.W
}

// InTx runs fn in a write transaction.
func (b base) InTx(ctx context.Context, fn func(*sql.Tx) error) error { return b.db.InTx(ctx, fn) }

func ms(t time.Time) int64 { return t.UnixMilli() }

func tm(v int64) time.Time { return time.UnixMilli(v).UTC() }

func msPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

func tmPtr(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := tm(v.Int64)
	return &t
}

func affected(res sql.Result, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
