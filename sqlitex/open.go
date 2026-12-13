package sqlitex

import (
	"context"
	"database/sql"
	_ "embed" // ReferenceSchema
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go)
)

// ReferenceSchema is the kit's auth, OAuth, device and audit schema. Apps include it in their baseline
// migration or implement the store interfaces on their own tables.
//
//go:embed schema/0001_auth.sql
var ReferenceSchema string

// Options configure Open and Check.
type Options struct {
	// AppID is the app's PRAGMA application_id, written when the file is created.
	AppID int32
	// Migrations holds NNNN_name.sql files at its root, numbered from 0001 without gaps.
	Migrations fs.FS
	// ReadConns is the size of the read-only pool (default 4).
	ReadConns int
	// BusyTimeout is how long a statement waits for a lock (default 5 s).
	BusyTimeout time.Duration
}

// Errors of Open; the messages name the found and expected values.
var (
	ErrForeign = errors.New("sqlitex: the database belongs to another application")
	ErrNewer   = errors.New("sqlitex: the database was written by a newer version")
)

// DB is one writer connection (SQLite serialises writes; one connection avoids lock upgrades) and a
// read-only pool for concurrent reads under WAL.
type DB struct {
	W, R *sql.DB
}

func dsn(path string, o Options, readOnly bool) string {
	busy := o.BusyTimeout
	if busy <= 0 {
		busy = 5 * time.Second
	}
	p := path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)" +
		"&_pragma=busy_timeout(" + strconv.FormatInt(busy.Milliseconds(), 10) + ")&_txlock=immediate"
	if readOnly {
		p += "&_pragma=query_only(1)"
	}
	return p
}

// Open opens or creates the database at path, checks its application id and schema version and applies
// pending migrations, each in its own transaction together with the user_version bump.
//
// An existing file is inspected read-only first: a database Open refuses (another app's, or a newer
// schema) is left exactly as it was; only an accepted one is switched to WAL and migrated.
func Open(ctx context.Context, path string, o Options) (*DB, error) {
	if err := precheck(ctx, path, o); err != nil {
		return nil, err
	}
	w, err := sql.Open("sqlite", dsn(path, o, false))
	if err != nil {
		return nil, fmt.Errorf("sqlitex: open %s: %w", path, err)
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	w.SetConnMaxLifetime(0)
	if err := w.PingContext(ctx); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("sqlitex: open %s: %w", path, err)
	}
	db := &DB{W: w}
	if err := db.migrate(ctx, o); err != nil {
		_ = w.Close()
		return nil, err
	}
	n := o.ReadConns
	if n <= 0 {
		n = 4
	}
	r, err := sql.Open("sqlite", dsn(path, o, true))
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(n)
	r.SetMaxIdleConns(n)
	if err := r.PingContext(ctx); err != nil {
		_ = w.Close()
		_ = r.Close()
		return nil, err
	}
	db.R = r
	return db, nil
}

// Close closes both pools.
func (db *DB) Close() error {
	var errs []error
	if db.R != nil {
		errs = append(errs, db.R.Close())
	}
	if db.W != nil {
		errs = append(errs, db.W.Close())
	}
	return errors.Join(errs...)
}

// Ping checks both pools (readiness).
func (db *DB) Ping(ctx context.Context) error {
	return errors.Join(db.W.PingContext(ctx), db.R.PingContext(ctx))
}

// InTx runs fn in a write transaction (BEGIN IMMEDIATE); an error or panic rolls it back.
func (db *DB) InTx(ctx context.Context, fn func(*sql.Tx) error) (err error) {
	tx, err := db.W.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// State is the result of Check.
type State string

// States of Check.
const (
	StateEmpty   State = "empty"
	StateCurrent State = "current"
	StateOlder   State = "older"
	StateForeign State = "foreign"
	StateNewer   State = "newer"
)

// Check inspects the database at path without changing it (for check-config).
func Check(ctx context.Context, path string, o Options) (State, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return StateEmpty, nil
	} else if err != nil {
		return "", err
	}
	latest, err := countMigrations(o.Migrations)
	if err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=query_only(1)")
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	id, version, tables, err := identity(ctx, db)
	if err != nil {
		return "", err
	}
	switch {
	case id == 0 && tables == 0:
		return StateEmpty, nil
	case id != o.AppID:
		return StateForeign, nil
	case version > latest:
		return StateNewer, nil
	case version < latest:
		return StateOlder, nil
	}
	return StateCurrent, nil
}

// precheck reads the identity of an existing file without the WAL and other write pragmas, so a refused
// file is never touched.
func precheck(ctx context.Context, path string, o Options) error {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("sqlitex: open %s: %w", path, err)
	}
	latest, err := countMigrations(o.Migrations)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=query_only(1)")
	if err != nil {
		return fmt.Errorf("sqlitex: open %s: %w", path, err)
	}
	defer func() { _ = db.Close() }()
	id, version, tables, err := identity(ctx, db)
	if err != nil {
		return fmt.Errorf("sqlitex: read identity: %w", err)
	}
	return refuse(id, version, tables, o.AppID, latest)
}

// refuse names why a database with this identity cannot be opened by an app with appID that knows
// latest migrations, or returns nil.
func refuse(id int32, version, tables int, appID int32, latest int) error {
	fresh := id == 0 && tables == 0 && version == 0
	switch {
	case !fresh && id != appID:
		return fmt.Errorf("%w: application_id is %d, expected %d; point the data directory at this app's own database", ErrForeign, id, appID)
	case version > latest:
		return fmt.Errorf("%w: schema version %d, this version knows %d; run the newer version or restore a backup", ErrNewer, version, latest)
	}
	return nil
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func identity(ctx context.Context, q querier) (id int32, version, tables int, err error) {
	if err = q.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id); err != nil {
		return
	}
	if err = q.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return
	}
	err = q.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&tables)
	return
}
