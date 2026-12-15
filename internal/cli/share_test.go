package cli

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// userHome gives the test a home of its own, with a path that is short enough for a socket.
func userHome(t *testing.T) {
	t.Helper()
	home, err := os.MkdirTemp("", "qrelay")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_RUNTIME_DIR"} {
		t.Setenv(name, home)
	}
}

func TestShare(t *testing.T) {
	userHome(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx, state.RoleClient, state.ModeUser) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	testwait.Until(t, 20*time.Second, "the client to answer", func() bool {
		code, _, _ := run(t, "share", "list", "--mode", "user")
		return code == 0
	})

	for _, c := range []struct {
		args string
		code int
		want string
	}{
		{"share list", 0, "This machine shares nothing."},
		{"share add ssh 22", 0, "This machine shares ssh: localhost:22\n"},
		{"--output json share add web 127.0.0.1:80", 0, `"target":"127.0.0.1:80"`},
		{"share add ssh 23", 1, "already shared"},
		{"share add SSH 23", 1, "no name for a shared service"},
		{"share add db 192.0.2.1:5432", 1, "no address of this machine"},
		{"share change ssh 2222", 0, "ssh: localhost:2222"},
		{"share change db 22", 1, "no service is shared"},
		{"share remove web", 0, "does not share web any more"},
		{"share remove web", 1, "no service is shared"},
		{"share add ssh", 2, "accepts 2 arg"},
		{"right assign aaaaaaaa root", 1, "signed-in user alone"},
		{"share list --mode other", 2, "Use user or system."},
	} {
		code, out, errOut := run(t, strings.Fields(c.args)...)
		if code != c.code || !strings.Contains(out+errOut, c.want) {
			t.Errorf("%s: code %d, output %q, stderr %q", c.args, code, out, errOut)
		}
	}
	code, out, _ := run(t, "--output", "json", "share", "list")
	var got []map[string]string
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || len(got) != 1 ||
		got[0]["name"] != "ssh" || got[0]["target"] != "localhost:2222" {
		t.Fatalf("code %d, output %q, err %v", code, out, err)
	}
}

func TestShareNeedsTheClient(t *testing.T) {
	userHome(t)
	t.Setenv(state.RootEnv, t.TempDir())
	for _, args := range [][]string{{"share", "list"}, {"share", "add", "ssh", "22"}, {"share", "list", "--mode", "user"}} {
		if code, out, errOut := run(t, args...); code == 0 || out != "" || !strings.Contains(errOut, "client") {
			t.Errorf("%q: code %d, output %q, stderr %q", args, code, out, errOut)
		}
	}
}
