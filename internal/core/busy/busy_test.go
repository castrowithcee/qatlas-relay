package busy_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
)

func marker(t *testing.T, dir string) *busy.Marker {
	t.Helper()
	m, err := busy.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func TestUpdateAndStreamsExcludeEachOther(t *testing.T) {
	client, server := t.TempDir(), t.TempDir()
	m := marker(t, client)
	marker(t, server)

	if !m.Enter() || !m.Enter() {
		t.Fatal("a stream was refused without an update")
	}
	m.Leave()
	if _, ok := busy.Hold(server, client); ok {
		t.Fatal("the update did not see the stream that still runs")
	}
	m.Leave()
	release, ok := busy.Hold(server, client)
	if !ok {
		t.Fatal("the update waits without a stream")
	}
	if m.Enter() {
		t.Fatal("a stream began during the update")
	}
	release()
	if !m.Enter() {
		t.Fatal("a stream was refused after the update")
	}
}

func TestHoldLeavesTheFolderAlone(t *testing.T) {
	dir := t.TempDir()
	release, ok := busy.Hold(dir, filepath.Join(dir, "missing"))
	if !ok {
		t.Fatal("a role that never ran keeps the update waiting")
	}
	release()
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Fatalf("left %v, err %v", left, err)
	}
}

// A service without rights can put anything in the place of the lock. That must only keep the update waiting.
func TestHoldFollowsNoLink(t *testing.T) {
	dir, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(elsewhere, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "streams.lock")
	if err := os.Symlink(elsewhere, lock); err != nil {
		t.Skip("no symbolic links here")
	}
	if _, ok := busy.Hold(dir); ok {
		t.Fatal("the update followed a link")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok := busy.Hold(dir); ok {
		t.Fatal("the update took a folder for the lock")
	}
}

// The service could link a file of someone else into its folder.
func TestHoldTakesNoFileWithSeveralNames(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows links only a file that the service may write to")
	}
	dir, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(elsewhere, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(elsewhere, filepath.Join(dir, "streams.lock")); err != nil {
		t.Fatal(err)
	}
	if _, ok := busy.Hold(dir); ok {
		t.Fatal("the update locked a file of someone else")
	}
}
