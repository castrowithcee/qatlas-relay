package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/update"
)

func TestAutoShowsAndSwitches(t *testing.T) {
	signer := releasetest.NewSigner(t)
	updateEnv(t, "v0.1.0", signer, signer, "v0.1.1")
	for _, c := range []struct {
		args []string
		on   bool
	}{{nil, true}, {[]string{"off"}, false}, {nil, false}, {[]string{"on"}, true}} {
		code, out, errOut := run(t, append([]string{"--output", "json", "update", "auto"}, c.args...)...)
		var got struct {
			Auto *bool `json:"auto_update"`
			Mode string
		}
		if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || got.Auto == nil || *got.Auto != c.on || got.Mode != "user" {
			t.Fatalf("%q: code %d, output %q, stderr %q", c.args, code, out, errOut)
		}
	}
	if code, out, _ := run(t, "update", "auto", "off"); code != 0 || !strings.Contains(out, "Automatic updates are off.") {
		t.Fatalf("code %d, output %q", code, out)
	}
	if code, _, _ := run(t, "update", "auto", "maybe"); code != 2 {
		t.Fatalf("code %d, want 2", code)
	}
	// The job is for the system, never for the program of a user.
	if code, _, errOut := run(t, "update", "auto", "run"); code == 0 || !strings.Contains(errOut, "only for the program of its services") {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
}

func TestStatusTellsAboutAnUpdate(t *testing.T) {
	root := t.TempDir()
	t.Setenv(state.RootEnv, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("USERPROFILE", filepath.Join(root, "home"))
	s, err := state.Open(state.RoleClient, state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	dir, err := state.UpdatesDir(state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := `{"installed":"v0.1.0","available":"v0.1.1","waiting_since":"2030-01-02T03:04:05Z"}`
	if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := run(t, "status"); code != 0 || !strings.Contains(out, "Release v0.1.1 is available. It waits since") {
		t.Fatalf("code %d, output %q", code, out)
	}
	code, out, _ := run(t, "--output", "json", "status")
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || len(got) != 1 || got[0]["update"] != "v0.1.1" ||
		got[0]["auto_update"] != true || got[0]["update_waiting_since"] != "2030-01-02T03:04:05Z" {
		t.Fatalf("code %d, output %q, err %v", code, out, err)
	}
}

func TestUpdatesText(t *testing.T) {
	now := time.Now()
	found := update.Record{Available: "v0.2.0"}
	for name, c := range map[string]struct {
		auto update.Auto
		want string
	}{
		"nothing":  {update.Auto{On: true, Installs: true}, ""},
		"soon":     {update.Auto{Record: found, On: true, Installs: true}, "installs itself once no connection runs"},
		"off":      {update.Auto{Record: found, Installs: true}, "Automatic updates are off. Install it with: qrelay update"},
		"waits":    {update.Auto{Record: update.Record{Available: "v0.2.0", WaitingSince: &now}, On: true, Installs: true}, "It waits since " + now.Format("2006-01-02 15:04")},
		"by hand":  {update.Auto{Record: found, On: true}, "Install it with: qrelay update"},
		"failed":   {update.Auto{Record: update.Record{Available: "v0.2.0", Problem: "bad signature"}, On: true, Installs: true}, "failed: bad signature"},
		"no job":   {update.Auto{On: true, Missing: true}, "is not set up"},
		"job, off": {update.Auto{Missing: true}, ""},
	} {
		c.auto.Mode = state.ModeUser
		if got := updatesText(c.auto); !strings.Contains(got, c.want) || c.want == "" && got != "" {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestNeededUpdateStandsOut(t *testing.T) {
	info := func(s client.Status) []service.RoleInfo {
		return []service.RoleInfo{{Info: state.Info{Role: state.RoleClient, Mode: state.ModeUser}, Connection: &s}}
	}
	for want, s := range map[string]client.Status{
		"UPDATE NEEDED: ":      {Phase: client.Waiting, Problem: &client.Problem{Reason: client.ClientTooOld, Release: "0.9.0"}},
		"UPDATE NEEDED SOON: ": {Phase: client.Connected, NeededRelease: "0.9.0"},
	} {
		var b strings.Builder
		if err := writeNeeded(&b, info(s)); err != nil || !strings.Contains(b.String(), want) ||
			!strings.Contains(b.String(), "It needs release 0.9.0 or newer.\nUpdate with: qrelay update\n") {
			t.Errorf("got %q, err %v", b.String(), err)
		}
	}
	var b strings.Builder
	if err := writeNeeded(&b, info(client.Status{Phase: client.Connected})); err != nil || b.Len() != 0 {
		t.Errorf("got %q, err %v", b.String(), err)
	}
}
