// Package state keeps the state of each role in its own SQLite database: where it lies, how it is opened and
// migrated, and which roles are set up on this machine.
//
// The scripts in migrations/<role> are numbered per role. A published script never changes; a change of the
// schema is a new script.
package state

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/sqlite"
)

//go:embed migrations
var migrationFiles embed.FS

// Store is the open database of one role.
type Store struct {
	db  *sqlite.DB
	dir string
}

// Open opens the database of a role and applies pending migrations, after a backup. It creates the folder and the
// file when missing, readable for the current user alone, so only the setup and the running role call it.
func Open(role Role, mode Mode) (*Store, error) {
	dir, err := Dir(role, mode)
	if err != nil {
		return nil, err
	}
	return OpenIn(dir, role)
}

// OpenIn is Open for a state that lies in another folder.
func OpenIn(dir string, role Role) (*Store, error) {
	migrations, err := fs.Sub(migrationFiles, "migrations/"+string(role))
	if err != nil {
		return nil, err
	}
	return open(dir, role, migrations)
}

func open(dir string, role Role, migrations fs.FS) (*Store, error) {
	path := filepath.Join(dir, dbFile)
	// Before the migrations, which would change a database of the other role.
	if err := checkExisting(path, role); err != nil {
		return nil, err
	}
	opts := sqlite.Options{Migrations: migrations, Label: string(role)}
	db, err := sqlite.Open(path, opts)
	// Two first calls can race for the same new folder; the loser finds it on the next try.
	for range 10 {
		if !errors.Is(err, fs.ErrExist) {
			break
		}
		db, err = sqlite.Open(path, opts)
	}
	if err != nil {
		return nil, err
	}
	if err := checkRole(context.Background(), db.SQL(), role); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Store{db: db, dir: dir}, nil
}

// checkExisting refuses a database that says it belongs to the other role. Whatever cannot be read is left to Open.
func checkExisting(path string, role Role) error {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	db, err := sql.Open("sqlite", readOnlyURI(path))
	if err != nil {
		return nil
	}
	defer db.Close()
	var refused *sqlite.Error
	if err := checkRole(context.Background(), db, role); errors.As(err, &refused) {
		return err
	}
	return nil
}

// checkRole refuses a database that belongs to the other role, for example after a file was copied by hand.
func checkRole(ctx context.Context, db *sql.DB, role Role) error {
	var found Role
	if err := db.QueryRowContext(ctx, "SELECT role FROM metadata").Scan(&found); err != nil {
		return fmt.Errorf("read the role of the %s database: %w", role, err)
	}
	if found != role {
		return &sqlite.Error{Code: output.CodeConfigInvalid,
			Message: fmt.Sprintf("the %s database holds the state of the role %s", role, found)}
	}
	return nil
}

// Dir is the folder of the database; other files of the role go beside it.
func (s *Store) Dir() string { return s.dir }

// SQL returns the handle for reads.
func (s *Store) SQL() *sql.DB { return s.db.SQL() }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Tx is the part of a write transaction that callers use.
type Tx interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Write runs fn in a transaction and commits when fn returns nil. BEGIN IMMEDIATE takes the write lock up front,
// so a transaction that reads first waits for other writers instead of failing with SQLITE_BUSY.
func (s *Store) Write(ctx context.Context, fn func(Tx) error) (err error) {
	conn, err := s.SQL().Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			// Roll back even when ctx is cancelled or fn panics, before the connection returns to the pool.
			_, rbErr := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK")
			err = errors.Join(err, rbErr)
		}
	}()
	if err := fn(conn); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	done = true
	return nil
}
