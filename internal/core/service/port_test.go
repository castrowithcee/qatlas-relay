//go:build !windows

package service

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// TestPort443ComesFromTheSocket sets a server up with port 443, again, and without it.
func TestPort443ComesFromTheSocket(t *testing.T) {
	f := newFakeHost(t)
	f.accounts["qrelay-server"] = "998"
	socket := systemd{f.host}.socket(state.RoleServer)
	set := func(direct bool) []string {
		t.Helper()
		config := server.DefaultConfig()
		config.Direct = direct
		if err := server.SaveConfig(state.ModeSystem, config); err != nil {
			t.Fatal(err)
		}
		if _, err := f.install(t.Context(), state.RoleServer); err != nil {
			t.Fatal(err)
		}
		return f.take()
	}
	const open, start = "systemctl enable --quiet --now qrelay-server.socket", "systemctl restart qrelay-server"
	calls := set(true)
	stop, opened, started := slices.Index(calls, "systemctl stop qrelay-server"), slices.Index(calls, open), slices.Index(calls, start)
	if stop < 0 || opened < stop || started < opened {
		t.Fatalf("calls %q", calls)
	}
	if text, err := os.ReadFile(socket); err != nil || !strings.Contains(string(text), "\nListenStream=443\n") {
		t.Fatalf("socket %q, err %v", text, err)
	}
	if calls = set(true); slices.Contains(calls, "systemctl stop qrelay-server") {
		t.Fatalf("a second setup stops the server: %q", calls)
	}
	// The service holds the port as well, so both stop in one step.
	const closed = "systemctl stop qrelay-server.socket qrelay-server"
	if calls = set(false); slices.Index(calls, closed) < 0 || slices.Index(calls, start) < slices.Index(calls, closed) {
		t.Fatalf("calls %q", calls)
	}
	if _, err := os.Stat(socket); !os.IsNotExist(err) {
		t.Fatalf("the socket is left: %v", err)
	}

	set(true)
	if _, err := f.remove(t.Context(), state.RoleServer); err != nil || !slices.Contains(f.take(), closed) {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(socket); !os.IsNotExist(err) {
		t.Fatalf("the socket is left: %v", err)
	}
}
