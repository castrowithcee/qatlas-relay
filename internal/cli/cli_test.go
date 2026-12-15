package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-relay/internal/version"
)

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestVersion(t *testing.T) {
	code, out, _ := run(t, "version")
	if code != 0 || out != "qrelay "+version.Version+"\n" {
		t.Fatalf("code %d, output %q", code, out)
	}
	code, out, _ = run(t, "--output", "json", "version")
	var got map[string]string
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || got["version"] != version.Version {
		t.Fatalf("code %d, output %q, err %v", code, out, err)
	}
}

func TestHelpListsTopics(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}} {
		code, out, _ := run(t, args...)
		if code != 0 || !strings.Contains(out, "about") || !strings.Contains(out, "manpage") {
			t.Fatalf("%q: code %d, output %q", args, code, out)
		}
	}
	code, out, _ := run(t, "help", "about")
	if code != 0 || !strings.Contains(out, "One program has two roles") {
		t.Fatalf("code %d, output %q", code, out)
	}
}

func TestManpage(t *testing.T) {
	code, out, errOut := run(t, "manpage")
	if code != 0 || !strings.Contains(out, `.TH "QRELAY" "1"`) || !strings.Contains(out, "One program has two roles") {
		t.Fatalf("code %d, output %.200q, stderr %q", code, out, errOut)
	}
	code, encoded, _ := run(t, "--output", "json", "manpage")
	var got map[string]string
	if err := json.Unmarshal([]byte(encoded), &got); code != 0 || err != nil || got["manpage"] != out {
		t.Fatalf("code %d, output %.200q, err %v", code, encoded, err)
	}
	dir := t.TempDir()
	if code, out, errOut := run(t, "manpage", "--dir", dir); code != 0 || out != "" {
		t.Fatalf("code %d, output %q, stderr %q", code, out, errOut)
	}
	page, err := os.ReadFile(filepath.Join(dir, "qrelay.1"))
	if err != nil || string(page) != out {
		t.Fatalf("page differs from standard output, err %v", err)
	}
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	if code, out, errOut := run(t, "nope"); code != 2 || out != "" || errOut == "" {
		t.Fatalf("code %d, output %q, stderr %q", code, out, errOut)
	}
}

func TestManpageTreeEscapesRoff(t *testing.T) {
	root := &cobra.Command{Use: "demo", Short: "Demo tool"}
	root.PersistentFlags().Bool("dry-run", false, "Do nothing")
	root.AddCommand(&cobra.Command{Use: "go", Short: ".starts with a dot \\ and 'x", Run: func(*cobra.Command, []string) {}})
	dir := t.TempDir()
	if err := manpageTree(root, dir); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "demo.1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`.TH "DEMO" "1"`, "demo go", `\-\-dry\-run`, `\&.starts with a dot \e and 'x`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("page lacks %q:\n%s", want, b)
		}
	}
}

func TestInteractiveOnlyWithoutCommand(t *testing.T) {
	calls := 0
	open := func() error { calls++; return nil }
	var out, errOut bytes.Buffer
	if code := RunWith(nil, &out, &errOut, open); code != 0 || calls != 1 || out.Len() != 0 {
		t.Fatalf("code %d, calls %d, output %q", code, calls, out.String())
	}
	if code := RunWith([]string{"version"}, &out, &errOut, open); code != 0 || calls != 1 {
		t.Fatalf("code %d, calls %d", code, calls)
	}
}
