package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Installed describes a service after its setup.
type Installed struct {
	Name string
	Mode state.Mode
	// Program is the file that the service starts, and Copied says that it is a copy of the running program, which
	// has its own updates.
	Program string
	Copied  bool
	Unit    string // file that defines the service, empty under Windows
	State   string // folder of the state
	// Group is the local group whose members manage the service, and Join the command that adds the person who asks. Both
	// are empty for the client of the signed-in user.
	Group, Join string
	// Shadowed says that a unit of the administrator in /etc/systemd/system overrides the installed one.
	Shadowed bool
	// Updater is the job that keeps the program up to date. It is empty where NoUpdater says why there is none.
	Updater   string
	NoUpdater string
	// Start says what starts the client of the signed-in user, and AdminCommand the command that lets it start at
	// boot, where the system did not let the user do that.
	Start        Start
	AdminCommand string
}

// Install sets up the service of a role, or brings an existing one up to the files of this program, and starts
// it. It needs administrator rights. The server relays the connections of other people, so it needs confirmed; the
// client ignores it.
func Install(ctx context.Context, role state.Role, confirmed bool) (Installed, error) {
	if err := Supported(role); err != nil {
		return Installed{}, err
	}
	if role == state.RoleServer && !confirmed {
		return Installed{}, &core.Error{Code: output.CodeConfirmationRequired,
			Message:  "the server role is set up only after a confirmation",
			NextStep: "Review the effects, then repeat this request with --yes."}
	}
	h, err := changeable()
	if err != nil {
		return Installed{}, err
	}
	if role == state.RoleClient {
		if err := h.keptState(ctx, state.ModeSystem); err != nil {
			return Installed{}, err
		}
	}
	return h.install(ctx, role)
}

// Remove stops the service of a role and removes it. The state, with the keys of the machine, stays closed to
// everyone else; Remove returns its folder.
func Remove(ctx context.Context, role state.Role) (string, error) {
	h, err := changeable()
	if err != nil {
		return "", err
	}
	return h.remove(ctx, role)
}

// Changeable reports why the service of a role cannot be set up or removed on this machine by the person who asks,
// or nil.
func Changeable(role state.Role) error {
	if err := Supported(role); err != nil {
		return err
	}
	_, err := changeable()
	return err
}

// IsInstalled reports whether the service of a role is set up.
func IsInstalled(ctx context.Context, role state.Role) bool {
	return thisHost().manager().condition(ctx, role) != NotInstalled
}

// changeable returns this host if a service can be set up or removed on it.
func changeable() (host, error) {
	h := thisHost()
	if h.root != "" {
		return host{}, &core.Error{Code: output.CodeInvalidRequest, Message: "a service cannot be changed while " + state.RootEnv + " is set",
			NextStep: "Unset " + state.RootEnv + "."}
	}
	if !h.admin() {
		return host{}, &core.Error{Code: output.CodePermission, Message: "a system service needs administrator rights",
			NextStep: adminStep}
	}
	return h, h.manager().usable()
}

func (h host) install(ctx context.Context, role state.Role) (done Installed, err error) {
	err = h.exclusively(ctx, state.ModeSystem, h.manager().program(), func() error {
		done, err = h.setUp(ctx, role)
		return err
	})
	return done, err
}

func (h host) setUp(ctx context.Context, role state.Role) (Installed, error) {
	m := h.manager()
	done, err := m.install(ctx, role)
	if err != nil {
		return Installed{}, err
	}
	done.Name, done.Mode, done.Program = Name(role), state.ModeSystem, m.program()
	if own, err := h.executable(); err == nil {
		done.Copied = !sameFile(own, done.Program)
	}
	done.Group, done.Join = control.Access(role)
	done.NoUpdater, err = h.installUpdater(ctx)
	if err != nil {
		return Installed{}, err
	}
	if done.NoUpdater == "" {
		done.Updater = UpdaterName
	}
	return done, nil
}

func (h host) remove(ctx context.Context, role state.Role) (dir string, err error) {
	err = h.exclusively(ctx, state.ModeSystem, h.manager().program(), func() error {
		if m := h.manager(); m.condition(ctx, role) == NotInstalled {
			err = &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("the service %s is not set up", Name(role)),
				NextStep: "See the roles of this machine with: qrelay status"}
		} else {
			dir, err = m.remove(ctx, role)
		}
		// The job also goes where something failed after the last service was gone.
		return errors.Join(err, h.removeUpdater(ctx))
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// settled is how often in a row a new service has to be found running. Neither launchd nor Windows tells when a
// service is ready, and one that fails at its start runs for a moment, too.
const settled = 4

// awaitRunning waits until the service of a role keeps running.
func (h host) awaitRunning(ctx context.Context, role state.Role) error {
	m, inRow := h.manager(), 0
	for range 60 {
		if inRow++; m.condition(ctx, role) != Running {
			inRow = 0
		}
		if inRow == settled {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(h.poll):
		}
	}
	return errors.New("the service does not keep running")
}

// setupFailed names the service and where to look for the cause.
func setupFailed(role state.Role, err error, look string) error {
	return &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("set up the service %s: %v", Name(role), err),
		NextStep: look}
}
