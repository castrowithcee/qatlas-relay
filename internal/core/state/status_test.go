package state

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func status(t *testing.T) []Info {
	t.Helper()
	infos, err := Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return infos
}

func TestStatusWithoutRoleCreatesNothing(t *testing.T) {
	root := useRoot(t)
	if got := status(t); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("status wrote %v, err %v", entries, err)
	}
}

func TestStatusListsRoles(t *testing.T) {
	useRoot(t)
	// One database stays open like that of a running role, the other is closed.
	open := mustOpen(t, RoleClient, ModeUser)
	closed := mustOpen(t, RoleServer, ModeSystem)
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	got := status(t)
	want := []Info{
		{Role: RoleClient, Mode: ModeUser, Database: filepath.Join(open.Dir(), dbFile), Format: len(roleMigrations(t, RoleClient))},
		{Role: RoleServer, Mode: ModeSystem, Database: filepath.Join(closed.Dir(), dbFile), Format: len(roleMigrations(t, RoleServer))},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestStatusReportsADamagedDatabase(t *testing.T) {
	useRoot(t)
	s := mustOpen(t, RoleClient, ModeUser)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), dbFile), []byte("this is no database, only some text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := status(t); len(got) != 1 || got[0].Err == nil || got[0].Format != 0 {
		t.Fatalf("got %+v", got)
	}
}
