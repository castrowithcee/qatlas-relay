package service

import (
	"context"
	"errors"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakeHost is a host below a temporary folder that records the commands instead of running them.
type fakeHost struct {
	host
	calls []string
	show  string // answer of systemctl show
	fail  string // command that fails
	users map[string]string
}

func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("system services exist only under Linux so far")
	}
	root := t.TempDir()
	t.Setenv(state.RootEnv, root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	f := &fakeHost{show: "ActiveState=active\nSubState=running\n", users: map[string]string{}}
	f.host = host{root: root, euid: func() int { return 0 }, executable: func() (string, error) { return f.program(), nil },
		run: func(_ context.Context, name string, args ...string) (string, error) {
			if args[0] == "show" {
				return f.show, nil
			}
			call := strings.Join(append([]string{name}, args...), " ")
			f.calls = append(f.calls, call)
			if f.fail != "" && strings.HasPrefix(call, f.fail) {
				return "", errors.New("exit status 1")
			}
			return "", nil
		},
		lookup: func(name string) (*user.User, error) {
			if uid, ok := f.users[name]; ok {
				return &user.User{Uid: uid}, nil
			}
			return nil, user.UnknownUserError(name)
		}}
	if err := os.MkdirAll(filepath.Dir(f.program()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.program(), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fakeHost) program() string { return f.paths(state.RoleClient).Program }

func (f *fakeHost) take() []string {
	calls := f.calls
	f.calls = nil
	return calls
}

func wantCode(t *testing.T, err error, code output.Code) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Code != code || e.NextStep == "" {
		t.Fatalf("want the code %s with a next step, got %v", code, err)
	}
}

func TestUnitsPassTheRules(t *testing.T) {
	for _, role := range roles {
		text, err := unit(role)
		if err != nil {
			t.Fatal(err)
		}
		if err := sysservice.ValidateUnit(text, sysservice.UnitRules{Program: program, Service: Name(role)}); err != nil {
			t.Errorf("%s: %v", role, err)
		}
		// What confines the service beyond the rules of the kit.
		for _, line := range []string{"ProtectSystem=strict", "StateDirectoryMode=0700", "ProtectHome=yes", "PrivateDevices=yes",
			"CapabilityBoundingSet=", "RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX", "SystemCallFilter=@system-service",
			"ExecStart=/usr/local/bin/qrelay service run " + string(role)} {
			if !slices.Contains(strings.Split(string(text), "\n"), line) {
				t.Errorf("%s: the unit lacks %q", role, line)
			}
		}
		if strings.Contains(string(text), "ReadWritePaths") {
			t.Errorf("%s: the unit opens a folder beside the state", role)
		}
	}
}

func TestInstallAndRemove(t *testing.T) {
	for _, role := range roles {
		f, name := newFakeHost(t), Name(role)
		done, err := f.install(t.Context(), role)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{
			"useradd --system --user-group --no-create-home --home-dir /var/lib/" + name + " --shell /usr/sbin/nologin " + name,
			"systemctl daemon-reload", "systemctl enable --quiet " + name, "systemctl restart " + name}
		if got := f.take(); !slices.Equal(got, want) {
			t.Fatalf("commands %q, want %q", got, want)
		}
		text, _ := unit(role)
		if got, err := os.ReadFile(done.Unit); err != nil || string(got) != string(text) || done.Shadowed {
			t.Fatalf("unit %q, shadowed %v, err %v", got, done.Shadowed, err)
		}
		if left, _ := os.ReadDir(filepath.Dir(done.Unit)); len(left) != 1 {
			t.Fatalf("files beside the unit: %v", left)
		}

		f.users[name] = "998"
		if _, err := f.install(t.Context(), role); err != nil || strings.Contains(strings.Join(f.take(), ""), "useradd") {
			t.Fatalf("a second setup creates the user again, err %v", err)
		}

		dir, err := f.remove(t.Context(), role)
		if err != nil || dir != done.State {
			t.Fatalf("state %q, err %v", dir, err)
		}
		if got := f.take(); got[0] != "systemctl disable --quiet --now "+name || got[1] != "systemctl daemon-reload" {
			t.Fatalf("commands %q", got)
		}
		_, err = f.remove(t.Context(), role)
		wantCode(t, err, output.CodeNotFound)
	}
}

func TestInstallRefusals(t *testing.T) {
	f := newFakeHost(t)
	_, err := Install(t.Context(), state.RoleServer, false)
	wantCode(t, err, output.CodeConfirmationRequired)

	for _, uid := range []string{"0", "1000", "x"} {
		f.users[Name(state.RoleClient)] = uid
		_, err = f.install(t.Context(), state.RoleClient)
		wantCode(t, err, output.CodeInvalidRequest)
	}
	f.users = nil
	f.executable = func() (string, error) { return os.Executable() }
	_, err = f.install(t.Context(), state.RoleClient)
	wantCode(t, err, output.CodeInvalidRequest)
	if calls := f.take(); len(calls) != 0 {
		t.Fatalf("a refused setup ran %q", calls)
	}
}

func TestInstallNamesTheLogWhenTheServiceDoesNotStart(t *testing.T) {
	f := newFakeHost(t)
	f.fail = "systemctl restart"
	_, err := f.install(t.Context(), state.RoleClient)
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.NextStep, "journalctl -u qrelay") {
		t.Fatalf("got %v", err)
	}
}

func TestInstallReportsTheUnitOfTheAdministrator(t *testing.T) {
	f := newFakeHost(t)
	own := filepath.Join(f.root, "etc/systemd/system/qrelay.service")
	if err := errors.Join(os.MkdirAll(filepath.Dir(own), 0o755), os.WriteFile(own, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	if done, err := f.install(t.Context(), state.RoleClient); err != nil || !done.Shadowed {
		t.Fatalf("shadowed %v, err %v", done.Shadowed, err)
	}
}

func TestStatus(t *testing.T) {
	f := newFakeHost(t)
	status := func() []RoleInfo {
		t.Helper()
		infos, err := f.status(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return infos
	}
	if got := status(); len(got) != 0 {
		t.Fatalf("roles on a fresh machine: %+v", got)
	}
	// A service without a state, for example because it never came up.
	if _, err := f.install(t.Context(), state.RoleServer); err != nil {
		t.Fatal(err)
	}
	if got := status(); len(got) != 1 || got[0].Role != state.RoleServer || got[0].Mode != state.ModeSystem || got[0].Service != Running {
		t.Fatalf("got %+v", got)
	}
	for _, mode := range []state.Mode{state.ModeUser, state.ModeSystem} {
		s, err := state.Open(state.RoleClient, mode)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	got := status()
	if len(got) != 3 || got[0].Service != "" || got[1].Service != NotInstalled || got[2].Service != Running {
		t.Fatalf("got %+v", got)
	}
}

func TestConditionOf(t *testing.T) {
	for show, want := range map[string]Condition{
		"ActiveState=active\nSubState=running\n":            Running,
		"ActiveState=activating\nSubState=start\n":          Starting,
		"SubState=auto-restart\nActiveState=activating\n":   Failed,
		"ActiveState=failed\nSubState=failed\n":             Failed,
		"ActiveState=inactive\nSubState=dead\n":             Stopped,
		"ActiveState=deactivating\nSubState=stop-sigterm\n": Stopped,
		"": Unknown,
	} {
		if got := conditionOf(show); got != want {
			t.Errorf("%q: %s, want %s", show, got, want)
		}
	}
}

func TestUpdate(t *testing.T) {
	f := newFakeHost(t)
	if got := f.companions(f.program()); len(got) != 0 {
		t.Fatalf("units without a service: %v", got)
	}
	if _, err := f.install(t.Context(), state.RoleServer); err != nil {
		t.Fatal(err)
	}
	f.take()
	units := f.companions(f.program())
	if len(units) != 1 || units[0].Path != f.paths(state.RoleServer).Unit || units[0].Entry != sysservice.UnitEntry("qrelay-server") {
		t.Fatalf("got %+v", units)
	}

	written := selfupdate.Result{Latest: "v1.1.0", Updated: true, Companions: []string{units[0].Path}}
	restarted := []string{"systemctl daemon-reload", "systemctl restart qrelay-server"}
	if err := f.restart(t.Context(), f.program(), written); err != nil || !slices.Equal(f.calls, restarted) {
		t.Fatalf("commands %q, err %v", f.calls, err)
	}
	f.take()
	f.show = "ActiveState=inactive\nSubState=dead\n"
	if err := f.restart(t.Context(), f.program(), written); err != nil || !slices.Equal(f.calls, restarted[:1]) {
		t.Fatalf("a stopped service: commands %q, err %v", f.calls, err)
	}
	f.take()

	// The copy of a user is updated without touching the services.
	other := filepath.Join(t.TempDir(), "qrelay")
	if err := os.WriteFile(other, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := f.restart(t.Context(), other, written); err != nil || len(f.calls) != 0 || len(f.companions(other)) != 0 {
		t.Fatalf("commands %q, err %v", f.calls, err)
	}
}

func TestRunTellsTheServiceManager(t *testing.T) {
	newFakeHost(t)
	// The folder of t.TempDir can be too long for a socket.
	dir, err := os.MkdirTemp("", "notify")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "s")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: socket, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	t.Setenv("NOTIFY_SOCKET", socket)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, state.RoleClient)
		// Unblocks the read if Run ended without a message.
		_ = conn.Close()
	}()
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil || string(buf[:n]) != "READY=1" {
		t.Fatalf("message %q, read: %v", buf[:n], err)
	}
	if infos, err := state.Status(ctx); err != nil || len(infos) != 1 || infos[0].Mode != state.ModeSystem {
		t.Fatalf("got %+v, err %v", infos, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
