package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func TestStatus(t *testing.T) {
	root := t.TempDir()
	t.Setenv(state.RootEnv, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("USERPROFILE", filepath.Join(root, "home"))

	if code, out, _ := run(t, "status"); code != 0 || !strings.Contains(out, "No role is set up") {
		t.Fatalf("code %d, output %q", code, out)
	}
	if code, out, _ := run(t, "--output", "json", "status"); code != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatalf("code %d, output %q", code, out)
	}

	s, err := state.Open(state.RoleServer, state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if code, out, _ := run(t, "status"); code != 0 || !strings.Contains(out, "server") {
		t.Fatalf("code %d, output %q", code, out)
	}
	code, out, _ := run(t, "--output", "json", "status")
	var got []struct {
		Role, Mode, Database string
		Format               int
	}
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || len(got) != 1 ||
		got[0].Role != "server" || got[0].Mode != "user" || got[0].Format < 1 || got[0].Database == "" {
		t.Fatalf("code %d, output %q, err %v", code, out, err)
	}
}
