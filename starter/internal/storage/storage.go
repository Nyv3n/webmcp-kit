// Package storage opens the app's SQLite database: the kit's reference schema as migration 0001 and the
// app's own migrations from migrations/ after it.
package storage

import (
	"context"
	"embed"
	"io/fs"
	"path/filepath"
	"testing/fstest"

	"github.com/Nyv3n/webmcp-kit/sqlitex"
)

// AppID marks the database file as this app's (PRAGMA application_id); choose a new value per app.
const AppID = 0x61707031 // "app1"

// File is the database file name in the data directory.
const File = "appslug.db"

//go:embed migrations/*.sql
var migrations embed.FS

// Options are the database options with every migration in order.
func Options() (sqlitex.Options, error) {
	m := fstest.MapFS{"0001_auth.sql": {Data: []byte(sqlitex.ReferenceSchema)}}
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return sqlitex.Options{}, err
	}
	for _, f := range files {
		data, err := migrations.ReadFile(f)
		if err != nil {
			return sqlitex.Options{}, err
		}
		m[filepath.Base(f)] = &fstest.MapFile{Data: data}
	}
	return sqlitex.Options{AppID: AppID, Migrations: m}, nil
}

// Open opens (and migrates) the database in dataDir.
func Open(ctx context.Context, dataDir string) (*sqlitex.DB, error) {
	o, err := Options()
	if err != nil {
		return nil, err
	}
	return sqlitex.Open(ctx, filepath.Join(dataDir, File), o)
}

// Check reports the state of the database in dataDir without changing it (for check-config).
func Check(ctx context.Context, dataDir string) (sqlitex.State, error) {
	o, err := Options()
	if err != nil {
		return "", err
	}
	return sqlitex.Check(ctx, filepath.Join(dataDir, File), o)
}
