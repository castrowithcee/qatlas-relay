package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/userservice"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// userManager runs the client for the signed-in user from sign-in to sign-out.
type userManager interface {
	Paths() userservice.Paths
	Install(ctx context.Context) error
	Restart(ctx context.Context) error
	Remove(ctx context.Context) error
	Status(ctx context.Context) (userservice.Status, error)
	Linger(ctx context.Context) (bool, error)
	EnableLinger(ctx context.Context) error
}

// signedIn returns the manager of the user who runs this process.
func signedIn() (userManager, error) {
	if os.Getenv(state.RootEnv) != "" {
		return nil, &core.Error{Code: output.CodeInvalidRequest, Message: "a client cannot be set up while " + state.RootEnv + " is set",
			NextStep: "Unset " + state.RootEnv + "."}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	account, err := user.Current()
	if err != nil {
		return nil, err
	}
	// The system starts the client with the home of the account, so it would work with another state.
	if !sameFile(home, account.HomeDir) {
		return nil, &core.Error{Code: output.CodeInvalidRequest, Message: "the home folder of this process is " + home + ", but the one of your account is " + account.HomeDir,
			NextStep: "Repeat the command as the user whose client it is, without sudo."}
	}
	return userservice.New(userservice.Config{Program: program, Args: append(arguments(state.RoleClient), "--mode", string(state.ModeUser))})
}

// DefaultClientMode is the mode of the client that a person means who names none: the own one, except on a machine whose
// client runs as a service of the system.
func DefaultClientMode(ctx context.Context) state.Mode { return thisHost().defaultClientMode(ctx) }

func (h host) defaultClientMode(ctx context.Context) state.Mode {
	if h.manager().condition(ctx, state.RoleClient) == NotInstalled {
		return state.ModeUser
	}
	if m, err := h.user(); err == nil {
		if s, err := m.Status(ctx); err == nil && s.Installed {
			return state.ModeUser
		}
	}
	return state.ModeSystem
}

// InstallForUser sets the client up to run for the signed-in user from sign-in to sign-out, or from boot where the
// user lingers, or renews that, and starts it. It needs no administrator rights.
func InstallForUser(ctx context.Context) (Installed, error) { return thisHost().installForUser(ctx) }

func (h host) installForUser(ctx context.Context) (Installed, error) {
	m, err := h.user()
	if err != nil {
		return Installed{}, err
	}
	p := m.Paths()
	own, err := h.executable()
	if err != nil {
		return Installed{}, err
	}
	// Another copy could not manage the client: both ends of its channel have to be the same program.
	if !sameFile(own, p.Program) {
		return Installed{}, &core.Error{Code: output.CodeInvalidRequest,
			Message:  fmt.Sprintf("the client of the signed-in user runs %s, but this program is %s", p.Program, own),
			NextStep: "Install qrelay for your user with the command that \"qrelay help install\" shows."}
	}
	dir, err := state.Dir(state.RoleClient, state.ModeUser)
	if err != nil {
		return Installed{}, err
	}
	if err := h.keptState(ctx, state.ModeUser); err != nil {
		return Installed{}, err
	}
	if err := h.exclusively(ctx, state.ModeUser, p.Program, func() error { return h.setUpForUser(ctx, m) }); err != nil {
		return Installed{}, err
	}
	// Without the lock, because the client looks for an update right away.
	if err := h.awaitUserClient(ctx); err != nil {
		return Installed{}, err
	}
	start := AtSignIn
	if lingers(ctx, m) {
		start = AtBoot
	}
	return Installed{Name: program, Mode: state.ModeUser, Program: p.Program, Unit: p.Definition, State: dir, Start: start}, nil
}

// setUpForUser writes what starts the client at sign-in, and starts it.
func (h host) setUpForUser(ctx context.Context, m userManager) error {
	if s, err := m.Status(ctx); err == nil && !s.Running && h.userClientAnswers(ctx) {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "a client that you started yourself already runs",
			NextStep: "End it, then repeat the command."}
	}
	definition := m.Paths().Definition
	before, err := exists(definition)
	if err != nil {
		return err
	}
	if err := m.Install(ctx); err != nil {
		if !before && definition != "" {
			_ = os.Remove(definition)
		}
		e := userSetupFailed(err)
		if h.goos == "linux" {
			e.NextStep = "It needs the systemd of your user, which your sign-in starts. See: systemctl --user status"
		}
		return e
	}
	if err := h.startUserClient(ctx, m); err != nil {
		return userSetupFailed(err)
	}
	return nil
}

// startUserClient starts the client or starts it again.
func (h host) startUserClient(ctx context.Context, m userManager) error {
	if h.goos == "linux" {
		// systemd refuses the sixth start within ten seconds. It reports an error for a unit without starts.
		_, _ = h.run(ctx, "systemctl", "--user", "reset-failed", program+".service")
	}
	return m.Restart(ctx)
}

func (h host) awaitUserClient(ctx context.Context) error {
	for range 60 {
		// A client that found an update goes on as the new program, which does not answer this one. Nothing but a client
		// that runs replaces the program here.
		if h.userClientAnswers(ctx) || h.replaced() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(h.poll):
		}
	}
	return userSetupFailed(errors.New("it does not answer"))
}

func userSetupFailed(err error) *core.Error {
	return &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("set up the client for the signed-in user: %v", err),
		NextStep: "See why it does not run with: qrelay service run client --mode user"}
}

func (h host) userClientAnswers(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return control.Call(ctx, h.dial(state.RoleClient, state.ModeUser), control.OpStatus, nil, new(control.Status)) == nil
}

// RemoveForUser stops the client of the signed-in user and no longer starts it at sign-in. The state, with the key of
// the machine, stays; RemoveForUser returns its folder.
func RemoveForUser(ctx context.Context) (string, error) { return thisHost().removeForUser(ctx) }

func (h host) removeForUser(ctx context.Context) (string, error) {
	m, err := h.user()
	if err != nil {
		return "", err
	}
	dir, err := state.Dir(state.RoleClient, state.ModeUser)
	if err != nil {
		return "", err
	}
	return dir, h.exclusively(ctx, state.ModeUser, m.Paths().Program, func() error {
		if s, err := m.Status(ctx); err == nil && !s.Installed {
			return &core.Error{Code: output.CodeNotFound, Message: "no client is set up for the signed-in user",
				NextStep: "See the roles of this machine with: qrelay status"}
		}
		return m.Remove(ctx)
	})
}

// UserClientInstalled reports whether the client starts by itself for the signed-in user.
func UserClientInstalled(ctx context.Context) bool {
	_, s := thisHost().userClient(ctx, "")
	return s.Installed
}

// UserClientRuns reports whether the system runs the program at executable as the client of the signed-in user.
func UserClientRuns(ctx context.Context, executable string) bool {
	_, s := thisHost().userClient(ctx, executable)
	return s.Installed && s.Running
}

// RestartUserClient makes the client of the signed-in user take over an update of the program at executable. A stopped
// one stays stopped.
func RestartUserClient(ctx context.Context, executable string) error {
	return thisHost().restartUserClient(ctx, executable)
}

func (h host) restartUserClient(ctx context.Context, executable string) error {
	m, s := h.userClient(ctx, executable)
	if !s.Installed || !s.Running {
		return nil
	}
	if err := h.startUserClient(ctx, m); err != nil {
		return fmt.Errorf("restart the client of the signed-in user: %w", err)
	}
	return nil
}

// userClient returns the manager and what it says about the client. That is empty where it runs another program than the
// one at executable, if that is not empty.
func (h host) userClient(ctx context.Context, executable string) (userManager, userservice.Status) {
	m, err := h.user()
	if err != nil || executable != "" && !sameFile(executable, m.Paths().Program) {
		return nil, userservice.Status{}
	}
	s, err := m.Status(ctx)
	if err != nil {
		return nil, userservice.Status{}
	}
	return m, s
}

// askUserManager completes r, a role of the signed-in user that gave no answer or did, with what starts and runs it.
func (h host) askUserManager(ctx context.Context, r *RoleInfo) {
	r.Service, r.Start = Stopped, ByHand
	if r.Access == Manage {
		r.Service = Running
	}
	if r.Role != state.RoleClient {
		return
	}
	m, err := h.user()
	if err != nil {
		return
	}
	s, err := m.Status(ctx)
	switch {
	case err != nil:
		if there, lookErr := exists(m.Paths().Definition); there || lookErr != nil || m.Paths().Definition == "" {
			r.Start, r.Err = "", errors.Join(r.Err, err)
		}
		return
	}
	r.Lingers = lingers(ctx, m)
	switch {
	case !s.Installed:
	case r.Lingers:
		r.Start = AtBoot
	default:
		r.Start = AtSignIn
	}
	if s.Running {
		r.Service = Running
	}
}
