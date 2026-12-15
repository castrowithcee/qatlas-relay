package busy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
)

// The service can put a junction in the place of its folder and of the one above, for which it needs no rights.
func TestHoldFollowsNoJunction(t *testing.T) {
	elsewhere := t.TempDir()
	if err := os.Mkdir(filepath.Join(elsewhere, "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{elsewhere, filepath.Join(elsewhere, "state")} {
		marker(t, dir)
	}
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "plain"), 0o700); err != nil {
		t.Fatal(err)
	}
	for link, dir := range map[string]string{
		filepath.Join(base, "plain", "state"): filepath.Join(base, "plain", "state"),
		filepath.Join(base, "linked"):         filepath.Join(base, "linked", "state"),
	} {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, elsewhere).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if _, ok := busy.Hold(dir); ok {
			t.Errorf("the update followed the junction %s", link)
		}
	}
}

func TestProgramLockIsClosedToUsers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "install.lock")
	release, ok, err := busy.LockProgram(path, true)
	if !ok || err != nil {
		t.Fatalf("got %v, err %v", ok, err)
	}
	defer release()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Skipf("only an administrator reads the rules: %v", err)
	}
	if got := sd.String(); got != "D:P(A;;FA;;;SY)(A;;FA;;;BA)" {
		t.Fatalf("got %s", got)
	}
}
