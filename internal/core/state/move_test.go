package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, path, text string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if text == "" && errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil || string(b) != text {
		t.Fatalf("%s: got %q, want %q, err %v", path, b, text, err)
	}
}

func TestMoveAState(t *testing.T) {
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "new")
	if err := Copy(from, to); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("copied nothing: %v", err)
	}
	write(t, filepath.Join(from, dbFile), "db")
	write(t, filepath.Join(from, dbFile+"-wal"), "wal")
	write(t, filepath.Join(from, "transitions", "log.json"), "log")
	write(t, filepath.Join(from, "backups", "old.db"), "backup")
	if err := Copy(from, to); err != nil {
		t.Fatal(err)
	}
	want(t, filepath.Join(to, dbFile), "db")
	want(t, filepath.Join(to, dbFile+"-wal"), "wal")
	want(t, filepath.Join(to, "transitions", "log.json"), "log")
	if err := Copy(from, to); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("replaced a state: %v", err)
	}

	if _, err := SetAside(to); err != nil {
		t.Fatal(err)
	}
	aside, _ := filepath.Glob(filepath.Join(to, replacedPrefix+"*", dbFile))
	if there, err := Exists(to); there || err != nil || len(aside) != 1 {
		t.Fatalf("there %v, aside %q, err %v", there, aside, err)
	}
	if err := errors.Join(Copy(from, to), Erase(to), Erase(from), Erase(filepath.Join(to, "none"))); err != nil {
		t.Fatal(err)
	}
	want(t, filepath.Join(from, "backups", "old.db"), "")
	want(t, filepath.Join(to, dbFile), "")
	want(t, aside[0], "db")
	if _, err := os.Lstat(from); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the empty folder stays: %v", err)
	}
}

func TestCopyFollowsNoLink(t *testing.T) {
	from, secret := t.TempDir(), filepath.Join(t.TempDir(), "secret")
	write(t, secret, "of someone else")
	if err := os.Symlink(secret, filepath.Join(from, dbFile)); err != nil {
		t.Skip(err)
	}
	to := t.TempDir()
	if err := Copy(from, to); err == nil {
		t.Fatal("a link was copied")
	}
	want(t, filepath.Join(to, dbFile), "")
}

// A state that an older release exported comes to the format of this one.
func TestUnpackAnOlderState(t *testing.T) {
	old := fstest.MapFS{}
	for _, name := range []string{"0001_metadata.sql", "0002_connection.sql"} {
		b, err := migrationFiles.ReadFile("migrations/server/" + name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: b}
	}
	from, err := open(t.TempDir(), RoleServer, old)
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	if _, err := from.SQL().Exec("INSERT INTO members (id, root, name) VALUES (x'01', x'01', 'Ada')"); err != nil {
		t.Fatal(err)
	}
	database, log, err := from.Snapshot()
	if err != nil || log != nil {
		t.Fatalf("log %q, err %v", log, err)
	}
	dir := t.TempDir()
	if err := Unpack(dir, database, nil); err != nil {
		t.Fatal(err)
	}
	to, err := OpenIn(dir, RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer to.Close()
	var name string
	if err := to.SQL().QueryRow("SELECT name FROM members").Scan(&name); err != nil || name != "Ada" {
		t.Fatalf("got %q, err %v", name, err)
	}
	if format, err := to.Format(t.Context()); err != nil || format <= 2 {
		t.Fatalf("format %d, err %v", format, err)
	}
}

func TestPutBackAState(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, dbFile), "old")
	write(t, filepath.Join(dir, "backups", "old.db"), "backup")
	aside, err := SetAside(dir)
	if err != nil || aside == "" {
		t.Fatalf("aside %q, err %v", aside, err)
	}
	write(t, filepath.Join(dir, dbFile), "new")
	if err := PutBack(dir, aside); err != nil {
		t.Fatal(err)
	}
	want(t, filepath.Join(dir, dbFile), "old")
	want(t, filepath.Join(dir, "backups", "old.db"), "backup")
	if _, err := os.Lstat(filepath.Join(dir, aside)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the folder stays: %v", err)
	}
}
