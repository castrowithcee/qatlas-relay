//go:build !windows

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// maxSystemUID is the highest user ID that Linux distributions give to system users.
const maxSystemUID = 999

// systemd manages the services under Linux.
type systemd struct{ host }

func (h systemd) usable() error {
	if ok, err := exists("/run/systemd/system"); err != nil || !ok {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "systemd does not run on this machine",
			NextStep: "Use a machine that systemd manages."}
	}
	return nil
}

// paths are the places of the service on this host, below the root of h.
func (h systemd) paths(role state.Role) sysservice.Paths {
	p := sysservice.ServicePaths(program, Name(role))
	return sysservice.Paths{Program: h.under(p.Program), Unit: h.under(p.Unit), Config: h.under(p.Config), State: h.under(p.State)}
}

func (h systemd) program() string { return h.paths(state.RoleClient).Program }

func (h systemd) systemctl(ctx context.Context, args ...string) error {
	_, err := h.run(ctx, "systemctl", args...)
	return err
}

// options make sysservice act on the same host.
func (h systemd) options() []sysservice.Option {
	return []sysservice.Option{sysservice.WithRoot(h.root), sysservice.WithRunner(h.systemctl)}
}

func (h systemd) install(ctx context.Context, role state.Role) (Installed, error) {
	name, p := Name(role), h.paths(role)
	if err := h.checkProgram(p.Program); err != nil {
		return Installed{}, err
	}
	if err := h.ensureUser(ctx, role); err != nil {
		return Installed{}, err
	}
	if role == state.RoleClient {
		if err := h.ensureUsersGroup(ctx); err != nil {
			return Installed{}, err
		}
	}
	text, err := unit(role)
	if err != nil {
		return Installed{}, err
	}
	if err := writeUnit(p.Unit, text); err != nil {
		return Installed{}, err
	}
	if err := h.setPort(ctx, role); err != nil {
		return Installed{}, setupFailed(role, err, "See which program holds port 443 with: ss -ltnp")
	}
	shadowed, err := sysservice.Shadowed(name, h.options()...)
	if err != nil {
		return Installed{}, err
	}
	if h.beforeStart != nil {
		if err := h.beforeStart(); err != nil {
			return Installed{}, err
		}
	}
	// restart instead of start, so a running service takes over the new unit and program.
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "--quiet", name}, {"restart", name}} {
		if args[0] == "restart" {
			h.forgetStarts(ctx, name)
		}
		if err := h.systemctl(ctx, args...); err != nil {
			return Installed{}, setupFailed(role, err, "Read the log of the service with: journalctl -u "+name)
		}
	}
	return Installed{Unit: p.Unit, State: p.State, Shadowed: shadowed}, nil
}

// socket is the unit that opens port 443 for the server.
func (h systemd) socket(role state.Role) string {
	return strings.TrimSuffix(h.paths(role).Unit, ".service") + ".socket"
}

// setPort gives the server port 443 or takes it away, as its configuration says.
func (h systemd) setPort(ctx context.Context, role state.Role) error {
	if role != state.RoleServer {
		return nil
	}
	config, err := server.LoadConfig(state.ModeSystem)
	if err != nil {
		return err
	}
	if !config.Direct {
		return h.dropPort(ctx, role)
	}
	text, err := unitFiles.ReadFile("units/" + Name(role) + ".socket")
	if err != nil {
		return err
	}
	there, err := exists(h.socket(role))
	if err != nil {
		return err
	}
	if err := writeUnit(h.socket(role), text); err != nil {
		return err
	}
	if err := h.systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	if !there {
		// A socket does not start while its service runs without it.
		if err := h.systemctl(ctx, "stop", Name(role)); err != nil {
			return err
		}
	}
	h.forgetStarts(ctx, Name(role)+".socket")
	return h.systemctl(ctx, "enable", "--quiet", "--now", Name(role)+".socket")
}

// forgetStarts makes systemd count the starts of a unit from zero. It refuses the sixth within ten seconds, which a
// setup that is changed and taken back reaches. A unit that systemd does not know yet has no starts and is an error.
func (h systemd) forgetStarts(ctx context.Context, unit string) {
	_ = h.systemctl(ctx, "reset-failed", unit)
}

// dropPort closes port 443. The service stops with it, because it holds the port as well.
func (h systemd) dropPort(ctx context.Context, role state.Role) error {
	if there, err := exists(h.socket(role)); err != nil || !there {
		return err
	}
	if err := h.systemctl(ctx, "stop", Name(role)+".socket", Name(role)); err != nil {
		return err
	}
	if err := h.systemctl(ctx, "disable", "--quiet", Name(role)+".socket"); err != nil {
		return err
	}
	return os.Remove(h.socket(role))
}

// checkProgram refuses to set up a service for another copy of the program than the one it would start.
func (h systemd) checkProgram(want string) error {
	own, err := h.executable()
	if err != nil {
		return err
	}
	if sameFile(own, want) {
		return nil
	}
	return &core.Error{Code: output.CodeInvalidRequest,
		Message:  fmt.Sprintf("a system service runs %s, but this program is %s", want, own),
		NextStep: "Install qrelay for the whole system and repeat the command with " + want + "."}
}

// ensureUser creates the unprivileged user of the service. It refuses the account of a person with that name.
func (h systemd) ensureUser(ctx context.Context, role state.Role) error {
	name := Name(role)
	u, err := h.lookup(name)
	if err == nil {
		if uid, err := strconv.Atoi(u.Uid); err != nil || uid == 0 || uid > maxSystemUID {
			return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("the user %s exists and is not a system user", name),
				NextStep: "Rename or remove this user, then repeat the command."}
		}
		return nil
	}
	var unknown user.UnknownUserError
	if !errors.As(err, &unknown) {
		return err
	}
	_, err = h.run(ctx, "useradd", "--system", "--user-group", "--no-create-home",
		"--home-dir", sysservice.ServicePaths(program, name).State, "--shell", "/usr/sbin/nologin", name)
	return err
}

// ensureUsersGroup creates the group of those who may connect through the client. The account of the service joins it,
// because only a member can give the channel to the group.
func (h systemd) ensureUsersGroup(ctx context.Context) error {
	if _, err := h.run(ctx, "groupadd", "--system", "--force", control.UsersGroup); err != nil {
		return err
	}
	_, err := h.run(ctx, "usermod", "--append", "--groups", control.UsersGroup, Name(state.RoleClient))
	return err
}

// writeUnit replaces the unit in one step, so systemd never reads half a file.
func writeUnit(path string, text []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(text)
	if err := errors.Join(err, f.Chmod(0o644), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (h systemd) remove(ctx context.Context, role state.Role) (string, error) {
	name, p := Name(role), h.paths(role)
	if err := h.dropPort(ctx, role); err != nil {
		return "", err
	}
	if err := h.systemctl(ctx, "disable", "--quiet", "--now", name); err != nil {
		return "", err
	}
	if err := os.Remove(p.Unit); err != nil {
		return "", err
	}
	if err := h.systemctl(ctx, "daemon-reload"); err != nil {
		return "", err
	}
	// Without a failure to forget this reports an error.
	_ = h.systemctl(ctx, "reset-failed", name)
	return p.State, nil
}

func (h systemd) condition(ctx context.Context, role state.Role) Condition {
	if ok, err := exists(h.paths(role).Unit); !ok && err == nil {
		return NotInstalled
	}
	out, err := h.run(ctx, "systemctl", "show", "--property=ActiveState,SubState", Name(role))
	if err != nil {
		return Unknown
	}
	return systemdCondition(out)
}

// systemdCondition reads the properties that systemctl show prints, one "key=value" per line.
func systemdCondition(show string) Condition {
	props := map[string]string{}
	for _, line := range strings.Split(show, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		props[key] = value
	}
	switch props["ActiveState"] {
	case "active":
		return Running
	case "activating", "reloading":
		// Between two attempts of a service that keeps failing.
		if strings.HasPrefix(props["SubState"], "auto-restart") {
			return Failed
		}
		return Starting
	case "failed":
		return Failed
	case "inactive", "deactivating":
		return Stopped
	}
	return Unknown
}

func (h systemd) companions(role state.Role) []selfupdate.Companion {
	return []selfupdate.Companion{sysservice.Companion(Name(role), h.options()...)}
}

func (h systemd) restart(ctx context.Context, role state.Role, result selfupdate.Result) error {
	// systemd reads the new unit before the look at the service, so one that starts in between starts with it.
	if slices.Contains(result.Companions, h.paths(role).Unit) {
		if err := h.systemctl(ctx, "daemon-reload"); err != nil {
			return fmt.Errorf("version %s is installed, but %w", result.Latest, err)
		}
	}
	if h.condition(ctx, role) == Stopped {
		return nil
	}
	result.Companions = nil
	return sysservice.Restart(ctx, Name(role), result, h.options()...)
}
