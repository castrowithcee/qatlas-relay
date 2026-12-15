package busy_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
)

func TestOnlyOneProcessReplacesAProgram(t *testing.T) {
	path := filepath.Join(t.TempDir(), "install.lock")
	release, ok, err := busy.LockProgram(path, false)
	if !ok || err != nil {
		t.Fatalf("got %v, err %v", ok, err)
	}
	if _, ok, err := busy.LockProgram(path, false); ok || err != nil {
		t.Fatalf("a second one got the lock, err %v", err)
	}
	release()
	release, ok, err = busy.LockProgram(path, false)
	if !ok || err != nil {
		t.Fatalf("the lock is still held, err %v", err)
	}
	release()
	// Who can open the file can lock it.
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("got %v, err %v", info.Mode(), err)
	}
}
