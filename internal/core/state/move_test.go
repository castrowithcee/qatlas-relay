package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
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

	if err := SetAside(to); err != nil {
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
