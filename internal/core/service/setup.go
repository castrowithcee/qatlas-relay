package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// maxSystemUID is the highest user ID that Linux distributions give to system users.
const maxSystemUID = 999

// Installed describes a service after its setup.
type Installed struct {
	Name  string
	Unit  string
	State string // folder of the state
	// Shadowed says that a unit of the administrator in /etc/systemd/system overrides the installed one.
	Shadowed bool
}

// Install sets up the service of a role, or brings an existing one up to the files of this program, and starts
// it. It needs root. The server relays the connections of other people, so it needs confirmed; the client ignores it.
func Install(ctx context.Context, role state.Role, confirmed bool) (Installed, error) {
	if role == state.RoleServer && !confirmed {
		return Installed{}, &core.Error{Code: output.CodeConfirmationRequired,
			Message:  "the server role is set up only after a confirmation",
			NextStep: "Review the effects, then repeat this request with --yes."}
	}
	h, err := changeable()
	if err != nil {
		return Installed{}, err
	}
	return h.install(ctx, role)
}

// Remove stops the service of a role and removes its unit. The state, with the keys of the machine, and the user
// that owns it stay; Remove returns the folder of the state.
func Remove(ctx context.Context, role state.Role) (string, error) {
	h, err := changeable()
	if err != nil {
		return "", err
	}
	return h.remove(ctx, role)
}

// Changeable reports why no service can be set up or removed on this machine by the person who asks, or nil.
func Changeable() error {
	_, err := changeable()
	return err
}

// IsInstalled reports whether the service of a role is set up.
func IsInstalled(role state.Role) bool { return thisHost().installed(role) }

// changeable returns this host if a service can be set up or removed on it.
func changeable() (host, error) {
	if err := supported(); err != nil {
		return host{}, err
	}
	h := thisHost()
	if h.root != "" {
		return host{}, &core.Error{Code: output.CodeInvalidRequest, Message: "a service cannot be changed while " + state.RootEnv + " is set",
			NextStep: "Unset " + state.RootEnv + "."}
	}
	if h.euid() != 0 {
		return host{}, &core.Error{Code: output.CodePermission, Message: "a system service needs administrator rights",
			NextStep: "Repeat the command with sudo."}
	}
	if ok, err := exists("/run/systemd/system"); err != nil || !ok {
		return host{}, &core.Error{Code: output.CodeInvalidRequest, Message: "systemd does not run on this machine",
			NextStep: "Use a machine that systemd manages."}
	}
	return h, nil
}

func (h host) install(ctx context.Context, role state.Role) (Installed, error) {
	name, p := Name(role), h.paths(role)
	if err := h.checkProgram(p.Program); err != nil {
		return Installed{}, err
	}
	if err := h.ensureUser(ctx, role); err != nil {
		return Installed{}, err
	}
	text, err := unit(role)
	if err != nil {
		return Installed{}, err
	}
	if err := writeUnit(p.Unit, text); err != nil {
		return Installed{}, err
	}
	shadowed, err := sysservice.Shadowed(name, h.options()...)
	if err != nil {
		return Installed{}, err
	}
	// restart instead of start, so a running service takes over the new unit and program.
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "--quiet", name}, {"restart", name}} {
		if err := h.systemctl(ctx, args...); err != nil {
			return Installed{}, &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("set up the service %s: %v", name, err),
				NextStep: "Read the log of the service with: journalctl -u " + name}
		}
	}
	return Installed{Name: name, Unit: p.Unit, State: p.State, Shadowed: shadowed}, nil
}

// checkProgram refuses to set up a service for another copy of the program than the one it would start.
func (h host) checkProgram(want string) error {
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

func sameFile(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

// ensureUser creates the unprivileged user of the service. It refuses the account of a person with that name.
func (h host) ensureUser(ctx context.Context, role state.Role) error {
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

func (h host) remove(ctx context.Context, role state.Role) (string, error) {
	name, p := Name(role), h.paths(role)
	ok, err := exists(p.Unit)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("the service %s is not set up", name),
			NextStep: "See the roles of this machine with: qrelay status"}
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
