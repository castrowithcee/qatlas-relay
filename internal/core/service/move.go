package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/fileretry"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/userservice"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Moved is a client after its switch to another mode.
type Moved struct {
	Mode state.Mode
	// Program is what runs the client. Another says that this process is another copy, which a client of the signed-in
	// user does not answer.
	Program string
	Another bool
	// Left is why the state in the old place could not be deleted. It is not used any more.
	Left error
	// DisableLinger is the command that ends lingering, where the removed client of the user leaves it on.
	DisableLinger string
	// AtBoot says that the client of the user starts when the machine boots.
	AtBoot bool
}

// Step is a part of a switch that needs administrator rights. The switch runs as the signed-in user, who owns one side,
// and starts its own program with these rights for the other side.
type Step string

const (
	stepIn   Step = "in"   // set the service up with the state of the user
	stepOut  Step = "out"  // remove the service and hand its state out
	stepBack Step = "back" // set the service up again
	stepEnd  Step = "end"  // delete the state of the removed service
)

const (
	reportName = "report.json"
	handedName = "state"
)

// Switch makes the client of the signed-in user a service of the system, or the other way round. The machine stays the
// same one in its relay. Either the client runs in its new mode afterwards or in the old one, never in both. It needs
// confirmed, and asks for administrator rights on the terminal or, under Windows, in a window of the system.
func Switch(ctx context.Context, mode state.Mode, confirmed bool) (Moved, error) {
	if !confirmed {
		return Moved{}, &core.Error{Code: output.CodeConfirmationRequired, Message: "the client changes its mode only after a confirmation",
			NextStep: "Review the effects, then repeat this request with --yes."}
	}
	return thisHost().switchClient(ctx, mode)
}

func (h host) switchClient(ctx context.Context, mode state.Mode) (Moved, error) {
	m, err := h.user()
	if err != nil {
		return Moved{}, err
	}
	s, err := m.Status(ctx)
	if err != nil {
		return Moved{}, err
	}
	dir, err := state.UserDir()
	if err != nil {
		return Moved{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Moved{}, err
	}
	exchange, err := os.MkdirTemp(dir, "switch-")
	if err != nil {
		return Moved{}, err
	}
	defer os.RemoveAll(exchange)
	w := switching{host: h, m: m, before: s, exchange: exchange}
	if w.dir, err = state.Dir(state.RoleClient, state.ModeUser); err != nil {
		return Moved{}, err
	}
	var done Moved
	if mode == state.ModeSystem {
		done, err = w.toSystem(ctx)
	} else {
		done, err = w.toUser(ctx)
	}
	if err != nil {
		return Moved{}, err
	}
	own, err := h.executable()
	done.Mode, done.Another = mode, err != nil || !sameFile(own, done.Program)
	return done, nil
}

// switching is one switch, as the signed-in user sees it.
type switching struct {
	host
	m        userManager
	before   userservice.Status
	dir      string // state of the client of the user
	exchange string // folder for what the steps with administrator rights hand over
}

func (w switching) toSystem(ctx context.Context) (Moved, error) {
	if w.manager().condition(ctx, state.RoleClient) != NotInstalled {
		return Moved{}, switchRefused("the client already runs as a service of the system")
	}
	if there, err := state.Exists(w.dir); err != nil {
		return Moved{}, err
	} else if !there {
		return Moved{}, &core.Error{Code: output.CodeNotFound, Message: "the signed-in user has no client",
			NextStep: "Set the service up with: qrelay service install client --mode system"}
	}
	if !w.before.Running && w.userClientAnswers(ctx) {
		return Moved{}, switchRefused("a client that you started yourself still runs")
	}
	program := w.m.Paths().Program
	if there, err := exists(program); err != nil {
		return Moved{}, err
	} else if !there {
		if program, err = w.executable(); err != nil {
			return Moved{}, err
		}
	}
	// From here on it goes through or back, also when the person interrupts it.
	after := context.WithoutCancel(ctx)
	if w.before.Installed || w.before.Running {
		if err := w.exclusively(ctx, state.ModeUser, w.m.Paths().Program, func() error { return w.m.Remove(after) }); err != nil {
			return Moved{}, also(err, w.resume(after))
		}
	}
	err := ctx.Err()
	if err == nil {
		err = w.handIn(program)
	}
	if err != nil {
		return Moved{}, also(err, w.resume(after))
	}
	done := Moved{Program: w.manager().program(), Left: state.Erase(w.dir)}
	done.DisableLinger = w.lingerLeft(after)
	return done, nil
}

// lingerLeft is the command that ends lingering, where the switch removed a client of the user and left it on.
func (w switching) lingerLeft(ctx context.Context) string {
	if !w.before.Installed && !w.before.Running {
		return ""
	}
	return disableLinger(ctx, w.m)
}

// handIn sets the service up with the state of the user, which is marked before the service can start.
func (w switching) handIn(program string) error {
	system, err := state.Dir(state.RoleClient, state.ModeSystem)
	if err != nil {
		return err
	}
	if err := state.MarkMoved(w.dir, system); err != nil {
		return err
	}
	return w.asAdmin(program, stepIn, w.dir)
}

// resume brings the client of the user back to what it was before. It does not where the service is still there: both
// would run with the same key.
func (w switching) resume(ctx context.Context) error {
	if w.manager().condition(ctx, state.RoleClient) != NotInstalled {
		return errors.New("the service of the system is still set up, remove it with \"qrelay service remove client --mode system\", " +
			"then start your client with \"qrelay service install client --mode user\"")
	}
	err := state.UnmarkMoved(w.dir)
	if err == nil && w.before.Installed {
		err = w.m.Install(ctx)
	}
	if err == nil && w.before.Running {
		err = w.startUserClient(ctx, w.m)
	}
	if err != nil {
		return fmt.Errorf("the client of the signed-in user does not run again, start it with \"qrelay service install client --mode user\": %w", err)
	}
	return nil
}

func (w switching) toUser(ctx context.Context) (Moved, error) {
	if w.before.Installed || w.before.Running || w.userClientAnswers(ctx) {
		return Moved{}, switchRefused("the signed-in user already has a client that runs")
	}
	system := w.manager().program()
	if w.manager().condition(ctx, state.RoleClient) == NotInstalled {
		return Moved{}, &core.Error{Code: output.CodeNotFound, Message: "no client runs as a service of the system",
			NextStep: "Start a client of your own with: qrelay service install client --mode user"}
	}
	own := w.m.Paths().Program
	if err := copyProgram(system, own); err != nil {
		return Moved{}, err
	}
	// The folder belongs to the user, and so will the files in it.
	if err := os.Mkdir(filepath.Join(w.exchange, handedName), 0o700); err != nil {
		return Moved{}, err
	}
	after := context.WithoutCancel(ctx)
	if err := w.asAdmin(system, stepOut, w.dir); err != nil {
		return Moved{}, err
	}
	err, ended := ctx.Err(), true
	if err == nil {
		ended, err = w.takeOver(after)
	}
	if err != nil && !ended {
		return Moved{}, err
	}
	if err != nil {
		// The state of the service is still in its place.
		return Moved{}, also(err, w.asAdmin(system, stepBack, ""))
	}
	return Moved{Program: own, Left: w.asAdmin(system, stepEnd, ""), AtBoot: lingers(after, w.m)}, nil
}

// takeOver starts the client of the user with the state that the service handed out, or leaves neither of them. After a
// failure ended says that this client does not run, so the service may start again.
func (w switching) takeOver(ctx context.Context) (ended bool, err error) {
	if _, err := state.SetAside(w.dir); err != nil {
		return true, err
	}
	err = state.Copy(filepath.Join(w.exchange, handedName), w.dir)
	if err == nil {
		// Only the program that the client runs gets an answer from it.
		err = w.installAs(ctx, w.m.Paths().Program)
	}
	if err == nil {
		return false, nil
	}
	if removeErr := w.m.Remove(ctx); removeErr != nil {
		return false, also(err, removeErr)
	}
	return true, also(err, state.Erase(w.dir))
}

// also adds to err what went wrong while it was taken back. The code and the next step of err stay.
func also(err, more error) error {
	if more == nil {
		return err
	}
	told := core.Error{Code: output.CodeRuntime, NextStep: "See the clients of this machine with: qrelay status"}
	if e, ok := errors.AsType[*core.Error](err); ok {
		told = *e
	}
	told.Message = err.Error() + "; taking it back failed as well: " + more.Error()
	return &told
}

func switchRefused(message string) error {
	return &core.Error{Code: output.CodeInvalidRequest, Message: message, NextStep: "See the clients of this machine with: qrelay status"}
}

// asAdmin makes program do a step with administrator rights and returns what it reports.
func (h switching) asAdmin(program string, step Step, from string) error {
	report := filepath.Join(h.exchange, reportName)
	if err := os.RemoveAll(report); err != nil {
		return err
	}
	args := []string{"service", "move", string(step), h.exchange}
	if from != "" {
		args = append(args, from)
	}
	err := h.elevate(program, args...)
	if err == nil {
		return nil
	}
	var told core.Error
	if b, readErr := os.ReadFile(report); readErr == nil && json.Unmarshal(b, &told) == nil && told.Message != "" {
		return &told
	}
	return &core.Error{Code: output.CodePermission, Message: fmt.Sprintf("the step with administrator rights did not take place: %v", err),
		NextStep: "Repeat the command in a terminal and allow it there."}
}

// installAsUser sets the client up by calling program.
func installAsUser(ctx context.Context, program string) error {
	_, err := runCommand(ctx, program, "service", "install", "client", "--mode", string(state.ModeUser))
	return err
}

// Move does one step of a switch with administrator rights. Only Switch calls it. A failure is also written to the folder
// exchange, because Windows shows the person nothing of it.
func Move(ctx context.Context, step Step, exchange, from string) error {
	err := func() error {
		h, err := changeable()
		if err != nil {
			return err
		}
		return h.move(ctx, step, exchange, from)
	}()
	if err == nil {
		return nil
	}
	return errors.Join(err, report(exchange, err))
}

func report(exchange string, err error) error {
	told := core.Error{Code: output.CodeRuntime, Message: err.Error()}
	if e, ok := errors.AsType[*core.Error](err); ok {
		told = core.Error{Code: e.Code, Message: err.Error(), NextStep: e.NextStep}
	}
	b, err := json.Marshal(told)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(exchange)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.OpenFile(reportName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Chmod(0o644), f.Close())
}

func (h host) move(ctx context.Context, step Step, exchange, from string) error {
	const client = state.RoleClient
	dir, err := state.Dir(client, state.ModeSystem)
	if err != nil {
		return err
	}
	installed := h.manager().condition(ctx, client) != NotInstalled
	switch step {
	case stepIn:
		if installed {
			return switchRefused("the client already runs as a service of the system")
		}
		return h.moveIn(ctx, dir, from)
	case stepOut:
		if !installed {
			return switchRefused("no client runs as a service of the system")
		}
		_, err := h.remove(ctx, client)
		if err == nil {
			err = state.Copy(dir, filepath.Join(exchange, handedName))
		}
		if err == nil {
			err = state.MarkMoved(dir, from)
		}
		if err != nil {
			_, backErr := h.asInstalled().install(ctx, client)
			return also(err, backErr)
		}
		return nil
	case stepBack:
		// The switch made sure that the client of the user is gone.
		if err := state.UnmarkMoved(dir); err != nil {
			return err
		}
		_, err := h.asInstalled().install(ctx, client)
		return err
	case stepEnd:
		if installed {
			return switchRefused("the client runs as a service of the system")
		}
		return state.Erase(dir)
	}
	return &core.Error{Code: output.CodeUsage, Message: "unknown step \"" + string(step) + "\"", NextStep: "Use: qrelay service switch"}
}

// moveIn sets the service up with the state in from, or leaves nothing of it behind.
func (h host) moveIn(ctx context.Context, dir, from string) error {
	own, err := h.executable()
	if err != nil {
		return err
	}
	if h.goos == "linux" {
		// The other systems copy the program themselves.
		program := h.manager().program()
		if h.manager().condition(ctx, state.RoleServer) != NotInstalled {
			if same, err := sameContent(own, program); err != nil || !same {
				return errors.Join(&core.Error{Code: output.CodeInvalidRequest, Message: "the server of this machine runs another version of qrelay at " + program,
					NextStep: "Update both with \"qrelay update\" and \"" + AsAdmin(program) + " update\", then repeat the command."}, err)
			}
		} else if err := copyProgram(own, program); err != nil {
			return err
		}
		h = h.asInstalled()
	}
	taken := false
	h.beforeStart = func() error {
		if _, err := state.SetAside(dir); err != nil {
			return err
		}
		taken = true
		return state.Copy(from, dir)
	}
	_, err = h.install(ctx, state.RoleClient)
	if err == nil {
		return nil
	}
	var back error
	if h.manager().condition(ctx, state.RoleClient) != NotInstalled {
		_, back = h.remove(ctx, state.RoleClient)
	}
	if taken {
		back = errors.Join(back, state.Erase(dir))
	}
	return also(err, back)
}

// keptState refuses a client whose state went on in the other mode, where a switch was killed before it could delete the
// old one. The mark of a switch that did not get that far goes away.
func (h host) keptState(ctx context.Context, mode state.Mode) error {
	dir, err := state.Dir(state.RoleClient, mode)
	if err != nil {
		return err
	}
	to, err := state.MovedTo(dir)
	if err != nil || to == "" {
		return err
	}
	var there bool
	if mode == state.ModeUser {
		// The folder of the service is closed to the user.
		there = h.manager().condition(ctx, state.RoleClient) != NotInstalled
	} else if there, err = state.Exists(to); err != nil {
		return err
	}
	if !there {
		return state.UnmarkMoved(dir)
	}
	return &core.Error{Code: output.CodeInvalidRequest, Message: "this client was switched to another mode and goes on there, with the state in " + to,
		NextStep: "Use that one, or delete the outdated state in " + dir + "."}
}

// asInstalled is this host for a process that runs the program of the services or put it there itself.
func (h host) asInstalled() host {
	program := h.manager().program()
	h.executable = func() (string, error) { return program, nil }
	return h
}

// copyProgram puts the program at from to the path to, unless it is there already.
func copyProgram(from, to string) error {
	if same, err := sameContent(from, to); err != nil || same {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(to), ".qrelay-*.exe")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Chmod(0o755), out.Close()); err != nil {
		return err
	}
	// Windows does not replace a program that runs, but lets it be moved. The next start of qrelay deletes that one.
	old := to + ".old"
	if there, err := exists(to); err != nil {
		return err
	} else if there && filepath.Ext(to) == ".exe" {
		_ = os.Remove(old)
		if err := os.Rename(to, old); err != nil {
			return err
		}
	}
	return fileretry.Do(func() error { return os.Rename(out.Name(), to) }, fileretry.Options{Transient: fileretry.Transient})
}

func sameContent(a, b string) (bool, error) {
	if sameFile(a, b) {
		return true, nil
	}
	if there, err := exists(b); err != nil || !there {
		return false, err
	}
	x, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	y, err := os.ReadFile(b)
	return string(x) == string(y), err
}
