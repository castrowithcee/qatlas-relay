package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// host is the machine the package acts on; tests replace every part of it.
type host struct {
	goos       string
	root       string // prepended to every path, empty outside of tests
	run        func(ctx context.Context, name string, args ...string) (string, error)
	admin      func() bool
	executable func() (string, error)
	lookup     func(name string) (*user.User, error)
	endpoint   func(state.Role) localipc.ServiceEndpoint // channel of a service
	users      func() localipc.ServiceEndpoint           // channel for the users who do not manage the client
	lookupID   func(id string) (*user.User, error)
	groups     func(name string) (*user.Group, error)
	memberOf   func(u *user.User) ([]string, error) // IDs of the groups of u
	chown      func(dir *os.Root, name string, id int) error
	poll       time.Duration           // between two looks at a service that starts
	secure     func(path string) error // refuses a file that others than administrators can replace
	user       func() (userManager, error)
	installAs  func(ctx context.Context, program string) error // sets the client of the user up by calling program
	elevate    func(program string, args ...string) error      // runs program with administrator rights
	// beforeStart is called between the setup of a service and its start, if it is not nil.
	beforeStart func() error
	replaced    func() bool // whether the file of this process is another one by now
}

// manager is the service manager of the system.
type manager interface {
	// usable refuses a machine on which the service manager does not run.
	usable() error
	// install sets the service up or renews it, and starts it.
	install(ctx context.Context, role state.Role) (Installed, error)
	// remove removes an installed service and returns the folder of its state, which stays.
	remove(ctx context.Context, role state.Role) (string, error)
	condition(ctx context.Context, role state.Role) Condition
	// program is the file that the services start.
	program() string
	// companions are the files that an update replaces together with the program.
	companions(role state.Role) []selfupdate.Companion
	// restart makes a service take over an update; a stopped one stays stopped.
	restart(ctx context.Context, role state.Role, result selfupdate.Result) error

	// installUpdater sets up or renews the job with administrator rights that updates the program, and removeUpdater
	// removes it, if there is one.
	installUpdater(ctx context.Context) error
	removeUpdater(ctx context.Context) error
	hasUpdater(ctx context.Context) bool
	updaterCompanions() []selfupdate.Companion
	// renewUpdater makes the system take over new files of the job.
	renewUpdater(ctx context.Context) error
}

func thisHost() host {
	h := host{goos: runtime.GOOS, root: os.Getenv(state.RootEnv), run: runCommand, admin: isAdmin, executable: os.Executable,
		lookup: user.Lookup, lookupID: user.LookupId, endpoint: control.ServiceEndpoint, users: control.UsersEndpoint, groups: user.LookupGroup, memberOf: (*user.User).GroupIds, poll: 500 * time.Millisecond, secure: onlyAdminsChange, replaced: ownReplaced, user: signedIn, installAs: installAsUser, elevate: runElevated,
		chown: func(dir *os.Root, name string, id int) error { return dir.Lchown(name, id, id) }}
	if h.root != "" {
		h.endpoint = func(role state.Role) localipc.ServiceEndpoint {
			e := control.ServiceEndpoint(role)
			e.Dir = filepath.Join(h.root, e.Dir)
			return e
		}
		h.users = func() localipc.ServiceEndpoint {
			e := control.UsersEndpoint()
			e.Dir = filepath.Join(h.root, e.Dir)
			return e
		}
	}
	return h
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := bytes.TrimSpace(stderr.Bytes()); len(msg) > 0 {
			err = fmt.Errorf("%w: %s", err, msg)
		}
		return "", fmt.Errorf("%s %s: %w", name, args[0], err)
	}
	return stdout.String(), nil
}

// hasChannel says whether the services are managed over a local channel on this system.
func (h host) hasChannel() bool { return h.goos == "linux" }

// under returns the POSIX path p below the root of h.
func (h host) under(p string) string {
	if h.root == "" {
		return p
	}
	return filepath.Join(h.root, filepath.FromSlash(p))
}

func sameFile(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
