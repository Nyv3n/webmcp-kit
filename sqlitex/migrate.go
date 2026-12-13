package sqlitex

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
)

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations(fsys fs.FS) ([]migration, error) {
	if fsys == nil {
		return nil, nil
	}
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	out := make([]migration, 0, len(names))
	for i, name := range names {
		n, err := strconv.Atoi(path.Base(name)[:min(4, len(name))])
		if err != nil || n != i+1 || len(name) < 6 || name[4] != '_' {
			return nil, fmt.Errorf("sqlitex: migration %s must be named %04d_<name>.sql", name, i+1)
		}
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: n, name: name, sql: string(body)})
	}
	return out, nil
}

func countMigrations(fsys fs.FS) (int, error) {
	m, err := loadMigrations(fsys)
	return len(m), err
}

// migrate checks the file's identity and applies the pending migrations.
func (db *DB) migrate(ctx context.Context, o Options) error {
	migs, err := loadMigrations(o.Migrations)
	if err != nil {
		return err
	}
	id, version, tables, err := identity(ctx, db.W)
	if err != nil {
		return fmt.Errorf("sqlitex: read identity: %w", err)
	}
	fresh := id == 0 && tables == 0 && version == 0
	switch {
	case !fresh && id != o.AppID:
		return fmt.Errorf("%w: application_id is %d, expected %d; point the data directory at this app's own database", ErrForeign, id, o.AppID)
	case version > len(migs):
		return fmt.Errorf("%w: schema version %d, this version knows %d; run the newer version or restore a backup", ErrNewer, version, len(migs))
	}
	setID := func(tx *sql.Tx) error {
		if !fresh {
			return nil
		}
		_, err := tx.ExecContext(ctx, "PRAGMA application_id = "+strconv.FormatInt(int64(o.AppID), 10))
		return err
	}
	if len(migs) == 0 && fresh {
		return db.InTx(ctx, setID)
	}
	for _, m := range migs[version:] {
		err := db.InTx(ctx, func(tx *sql.Tx) error {
			if err := setID(tx); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, m.sql); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, "PRAGMA user_version = "+strconv.Itoa(m.version))
			return err
		})
		if err != nil {
			return fmt.Errorf("sqlitex: apply migration %s: %w", m.name, err)
		}
		fresh = false
	}
	return nil
}
