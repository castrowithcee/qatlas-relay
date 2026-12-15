package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// typing makes the standard input hold text until the test ends.
func typing(t *testing.T, text string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = f
	t.Cleanup(func() {
		os.Stdin = old
		_ = f.Close()
	})
}

// testMove takes the running server of the signed-in user to another home.
func testMove(t *testing.T, says func(string, ...string)) {
	const password = "a long enough password"
	file := filepath.Join(t.TempDir(), "relay.export")
	typing(t, "short\n")
	says("fewer than 12", "server", "export", file, "--password-stdin")
	typing(t, password+"\r\n")
	if got := object(t, "server", "export", file, "--password-stdin"); got["file"] != file || got["bytes"] == 0 {
		t.Fatalf("got %v", got)
	}
	typing(t, password)
	says("exists already", "server", "export", file, "--password-stdin")
	typing(t, password)
	says("the server runs", "server", "import", file, "--mode", "user", "--password-stdin")

	t.Run("import", func(t *testing.T) {
		userHome(t)
		t.Setenv(state.RootEnv, t.TempDir())
		importing := func(want, password string, more ...string) {
			t.Helper()
			typing(t, password)
			args := append([]string{"server", "import", file, "--mode", "user", "--password-stdin"}, more...)
			if _, out, errOut := run(t, args...); !strings.Contains(out+errOut, want) || strings.Contains(out+errOut, password) {
				t.Errorf("%q: output %q, stderr %q", args, out, errOut)
			}
		}
		importing("does not open this export", "another long password")
		if infos, err := state.Status(t.Context()); err != nil || len(infos) != 0 {
			t.Fatalf("a wrong password left %+v, err %v", infos, err)
		}
		importing("The server of the export is in place", password)
		importing("--replace", password)
		importing("The server of the export is in place", password, "--replace")

		applied := fakeServer(t)
		typing(t, password)
		if code, _, errOut := run(t, "server", "import", file, "--password-stdin"); code == 0 || len(*applied) != 0 {
			t.Fatalf("code %d, stderr %q without a confirmation", code, errOut)
		}
		typing(t, password)
		code, _, errOut := run(t, "server", "import", file, "--password-stdin", "--domain", "moved.example", "--yes")
		if code != 0 || len(*applied) != 1 || (*applied)[0].Import == nil || (*applied)[0].Config.Domain != "moved.example" {
			t.Fatalf("code %d, stderr %q, applied %+v", code, errOut, *applied)
		}
	})
}
