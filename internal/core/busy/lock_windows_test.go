package busy_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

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
