package state

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/sqlite"
)

// useRoot redirects every state path and the home into a temporary folder.
func useRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(RootEnv, root)
	home := filepath.Join(root, "home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return root
}

func mustOpen(t *testing.T, role Role, mode Mode) *Store {
	t.Helper()
	s, err := Open(role, mode)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func roleMigrations(t *testing.T, role Role) fstest.MapFS {
	t.Helper()
	dir := "migrations/" + string(role)
	entries, err := migrationFiles.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, e := range entries {
		b, err := migrationFiles.ReadFile(dir + "/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = &fstest.MapFile{Data: b}
	}
	return out
}

func backups(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return len(entries)
}

func TestSystemDir(t *testing.T) {
	cases := []struct {
		goos string
		role Role
		want string
	}{
		{"linux", RoleClient, "/var/lib/qrelay"},
		{"linux", RoleServer, "/var/lib/qrelay-server"},
		{"darwin", RoleClient, "/var/db/qrelay"},
		{"darwin", RoleServer, "/var/db/qrelay-server"},
		// Only Windows itself knows where its folders lie.
		{"windows", RoleClient, "/ProgramData/qrelay/state"},
		{"windows", RoleServer, "/ProgramData/qrelay-server/state"},
	}
	for _, c := range cases {
		if c.goos == "windows" && runtime.GOOS != "windows" {
			continue
		}
		got, err := systemDir(c.goos, c.role)
		if got = filepath.ToSlash(got[len(filepath.VolumeName(got)):]); err != nil || got != c.want {
			t.Errorf("%s %s: got %s, want %s, err %v", c.goos, c.role, got, c.want, err)
		}
	}
}

func TestDirRefusesUnknownNames(t *testing.T) {
	useRoot(t)
	if _, err := Dir("relay", ModeUser); err == nil {
		t.Error("unknown role accepted")
	}
	if _, err := Dir(RoleClient, "daemon"); err == nil {
		t.Error("unknown mode accepted")
	}
}

func TestOpenCreatesTheDatabaseOfEachRole(t *testing.T) {
	root := useRoot(t)
	seen := map[string]bool{}
	for _, role := range []Role{RoleClient, RoleServer} {
		for _, mode := range []Mode{ModeUser, ModeSystem} {
			s := mustOpen(t, role, mode)
			want, err := Dir(role, mode)
			if err != nil || s.Dir() != want || !strings.HasPrefix(want, root) || seen[want] {
				t.Fatalf("%s %s: folder %s, want its own %s below %s, err %v", role, mode, s.Dir(), want, root, err)
			}
			seen[want] = true
			var found Role
			var version int
			if err := s.SQL().QueryRow("SELECT role, (SELECT min(version) FROM schema_migrations) FROM metadata").
				Scan(&found, &version); err != nil || found != role || version != 1 {
				t.Fatalf("%s %s: role %q, first version %d, err %v", role, mode, found, version, err)
			}
		}
	}
}

func TestStateIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows uses an access list, which the kit sets and tests")
	}
	useRoot(t)
	s := mustOpen(t, RoleClient, ModeUser)
	for path, want := range map[string]fs.FileMode{
		s.Dir():                               0o700,
		filepath.Join(s.Dir(), dbFile):        0o600,
		filepath.Join(s.Dir(), dbFile+"-wal"): 0o600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %o, want %o", path, got, want)
		}
	}
}

func TestReopenChangesNothing(t *testing.T) {
	useRoot(t)
	read := func(s *Store) (n int, applied string) {
		if err := s.SQL().QueryRow("SELECT count(*), max(applied_at) FROM schema_migrations").Scan(&n, &applied); err != nil {
			t.Fatal(err)
		}
		return n, applied
	}
	s := mustOpen(t, RoleClient, ModeUser)
	n, applied := read(s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = mustOpen(t, RoleClient, ModeUser)
	if n2, applied2 := read(s); n2 != n || applied2 != applied {
		t.Fatalf("migrations %d at %s, before %d at %s", n2, applied2, n, applied)
	}
	if got := backups(t, s.Dir()); got != 0 {
		t.Fatalf("%d backups without a migration", got)
	}
}

func TestMigrationBacksUpFirst(t *testing.T) {
	useRoot(t)
	s := mustOpen(t, RoleServer, ModeSystem)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	newer := roleMigrations(t, RoleServer)
	newer[fmt.Sprintf("%04d_next.sql", len(newer)+1)] = &fstest.MapFile{Data: []byte("CREATE TABLE next (id INTEGER) STRICT;")}
	s, err := open(s.Dir(), RoleServer, newer)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := backups(t, s.Dir()); got != 1 {
		t.Fatalf("%d backups, want 1", got)
	}
}

func TestOpenRefusesTheOtherRole(t *testing.T) {
	useRoot(t)
	s := mustOpen(t, RoleClient, ModeUser)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_, err := open(s.Dir(), RoleServer, roleMigrations(t, RoleServer))
	var e *sqlite.Error
	if !errors.As(err, &e) || e.Code != output.CodeConfigInvalid {
		t.Fatalf("want a refusal as invalid configuration, got %v", err)
	}
}

func TestFirstOpensRace(t *testing.T) {
	useRoot(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s, err := Open(RoleClient, ModeUser)
			if err != nil {
				t.Error(err)
				return
			}
			_ = s.Close()
		})
	}
	wg.Wait()
}

func TestWriteRollsBackOnError(t *testing.T) {
	useRoot(t)
	s := mustOpen(t, RoleClient, ModeUser)
	if _, err := s.SQL().Exec("CREATE TABLE scratch (id INTEGER) STRICT"); err != nil {
		t.Fatal(err)
	}
	ctx, boom := context.Background(), errors.New("boom")
	insert := func(result error) func(Tx) error {
		return func(tx Tx) error {
			if _, err := tx.ExecContext(ctx, "INSERT INTO scratch VALUES (1)"); err != nil {
				return err
			}
			return result
		}
	}
	if err := s.Write(ctx, insert(boom)); !errors.Is(err, boom) {
		t.Fatalf("want the error of the callback, got %v", err)
	}
	if err := s.Write(ctx, insert(nil)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.SQL().QueryRow("SELECT count(*) FROM scratch").Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d rows, want only the committed one, err %v", n, err)
	}
}
