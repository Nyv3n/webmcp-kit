package sqlitex

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Backup writes a consistent copy of db to target (VACUUM INTO) and checks it with
// PRAGMA integrity_check. target must not exist.
func Backup(ctx context.Context, db *DB, target string) error {
	if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("sqlitex: backup target %s already exists", target)
	}
	if _, err := db.W.ExecContext(ctx, "VACUUM INTO ?", target); err != nil {
		return fmt.Errorf("sqlitex: backup: %w", err)
	}
	c, err := sql.Open("sqlite", target+"?_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	var res string
	if err := c.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&res); err != nil {
		return fmt.Errorf("sqlitex: backup check: %w", err)
	}
	if res != "ok" {
		return fmt.Errorf("sqlitex: backup %s failed the integrity check: %s", target, res)
	}
	return nil
}
