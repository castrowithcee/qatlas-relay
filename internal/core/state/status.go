package state

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Info describes a role that is set up on this machine.
type Info struct {
	Role     Role
	Mode     Mode
	Database string
	// Format is the version of the database format, the number of its newest migration. It is 0 with Err set.
	Format int
	// Err says why the database could not be read, for example because it belongs to the user of a service.
	Err error
}

// Status lists the roles whose database exists. It only reads: it neither creates nor migrates a database,
// because an older version may still be running on it.
func Status(ctx context.Context) ([]Info, error) {
	var infos []Info
	for _, role := range []Role{RoleClient, RoleServer} {
		for _, mode := range []Mode{ModeUser, ModeSystem} {
			dir, err := Dir(role, mode)
			if err != nil {
				return nil, err
			}
			info := Info{Role: role, Mode: mode, Database: filepath.Join(dir, dbFile)}
			_, err = os.Stat(info.Database)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err == nil {
				info.Format, err = readFormat(ctx, info.Database, role)
			}
			info.Err = err
			infos = append(infos, info)
		}
	}
	return infos, nil
}

func readFormat(ctx context.Context, path string, role Role) (int, error) {
	// SQLite reports a missing permission only as "unable to open database file".
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	_ = f.Close()
	db, err := sql.Open("sqlite", readOnlyURI(path))
	if err != nil {
		return 0, err
	}
	defer db.Close()
	if err := checkRole(ctx, db, role); err != nil {
		return 0, err
	}
	return formatOf(ctx, db)
}

// Format is the version of the database format, the number of its newest migration.
func (s *Store) Format(ctx context.Context) (int, error) { return formatOf(ctx, s.SQL()) }

func formatOf(ctx context.Context, db *sql.DB) (int, error) {
	var version int
	err := db.QueryRowContext(ctx, "SELECT max(version) FROM schema_migrations").Scan(&version)
	return version, err
}

func readOnlyURI(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro&_pragma=busy_timeout(5000)"}
	return u.String()
}
