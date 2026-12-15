//go:build !windows

package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice/launchd"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// notLoaded is the exit status of launchctl print for a service that launchd does not know.
const notLoaded = 113

// daemons manages the services under macOS.
type daemons struct{ host }

func (h daemons) usable() error { return nil }

func daemon(role state.Role) launchd.Daemon {
	return launchd.Daemon{Program: program, Service: Name(role), Args: arguments(role)}
}

func (h daemons) paths(role state.Role) launchd.Paths {
	p := launchd.ServicePaths(program, Name(role))
	return launchd.Paths{Program: h.under(p.Program), Plist: h.under(p.Plist), Config: h.under(p.Config), State: h.under(p.State)}
}

func (h daemons) program() string { return h.paths(state.RoleClient).Program }

// options make launchd act on the same host.
func (h daemons) options() []launchd.Option {
	return []launchd.Option{launchd.WithRoot(h.root),
		launchd.WithRunner(func(ctx context.Context, name string, args ...string) ([]byte, error) {
			out, err := h.run(ctx, name, args...)
			return []byte(out), err
		})}
}

func (h daemons) install(ctx context.Context, role state.Role) (Installed, error) {
	own, err := h.executable()
	if err != nil {
		return Installed{}, err
	}
	p := h.paths(role)
	if err := launchd.Install(ctx, daemon(role), own, h.options()...); err != nil {
		return Installed{}, err
	}
	// The loaded service keeps its old definition and program until it is unloaded.
	if c := h.condition(ctx, role); c != Stopped {
		if err := launchd.Stop(ctx, Name(role), h.options()...); err != nil {
			return Installed{}, err
		}
	}
	if h.beforeStart != nil {
		if err := h.beforeStart(); err != nil {
			return Installed{}, err
		}
	}
	info, err := os.Stat(p.State)
	if err != nil {
		return Installed{}, err
	}
	uid := int(info.Sys().(*syscall.Stat_t).Uid)
	if err := h.own(p.State, uid); err != nil {
		return Installed{}, err
	}
	for _, e := range h.channels(role) {
		if err := h.openChannel(ctx, e, uid); err != nil {
			return Installed{}, err
		}
	}
	err = launchd.Start(ctx, daemon(role), h.options()...)
	if err == nil {
		err = h.awaitRunning(ctx, role)
	}
	if err != nil {
		return Installed{}, setupFailed(role, err, "See what launchd knows with: launchctl print system/"+Name(role))
	}
	return Installed{Unit: p.Plist, State: p.State}, nil
}

// channels are the local channels of the service of a role.
func (h daemons) channels(role state.Role) []localipc.ServiceEndpoint {
	return []localipc.ServiceEndpoint{h.endpoint(role), h.users()}
}

const (
	dscl        = "/usr/bin/dscl"
	dseditgroup = "/usr/sbin/dseditgroup"
)

// openChannel prepares the group and the folder of a channel for the service with the user ID uid. The account joins the
// group, because only a member can give the socket to it.
func (h daemons) openChannel(ctx context.Context, e localipc.ServiceEndpoint, uid int) error {
	gid, err := h.groupID(ctx, e.Group)
	if err != nil {
		if _, err := h.run(ctx, dseditgroup, "-o", "create", e.Group); err != nil {
			return err
		}
		if gid, err = h.groupID(ctx, e.Group); err != nil {
			return err
		}
	}
	if _, err := h.run(ctx, dseditgroup, "-o", "checkmember", "-m", e.ServiceUser, e.Group); err != nil {
		if _, err := h.run(ctx, dseditgroup, "-o", "edit", "-a", e.ServiceUser, "-t", "user", e.Group); err != nil {
			return err
		}
	}
	// Only root can change the folder above, so this one is no link of somebody else.
	if err := os.Mkdir(e.Dir, 0o750); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	dir, err := os.OpenRoot(e.Dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return errors.Join(h.chown(dir, ".", uid, gid), dir.Chmod(".", 0o750))
}

// groupID asks the directory itself: the system remembers for a while that it did not find a group.
func (h daemons) groupID(ctx context.Context, name string) (int, error) {
	out, err := h.run(ctx, dscl, ".", "-read", "/Groups/"+name, "PrimaryGroupID")
	if err != nil {
		return 0, err
	}
	_, id, _ := strings.Cut(out, "PrimaryGroupID:")
	return strconv.Atoi(strings.TrimSpace(id))
}

// remove gives the state to root, because the account of the service goes away and its ID becomes free for others.
func (h daemons) remove(ctx context.Context, role state.Role) (string, error) {
	for _, e := range h.channels(role) {
		// A membership that outlives the account does no harm, and the next setup renews it.
		_, _ = h.run(ctx, dseditgroup, "-o", "edit", "-d", e.ServiceUser, "-t", "user", e.Group)
	}
	if err := launchd.Remove(ctx, Name(role), h.options()...); err != nil {
		return "", err
	}
	for _, e := range h.channels(role) {
		if err := os.RemoveAll(e.Dir); err != nil {
			return "", err
		}
	}
	dir := h.paths(role).State
	return dir, h.own(dir, 0)
}

// own gives the folder dir and everything in it to the user and group with this ID. It leaves out and reports a file
// with several names: the service could have linked a file of someone else into its folder.
func (h host) own(dir string, id int) error {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	var linked error
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if stat := info.Sys().(*syscall.Stat_t); !entry.IsDir() && stat.Nlink > 1 {
			linked = errors.Join(linked, fmt.Errorf("%s in %s has several names", name, dir))
			return nil
		}
		return h.chown(root, name, id, id)
	})
	return errors.Join(err, linked)
}

func (h daemons) condition(ctx context.Context, role state.Role) Condition {
	if ok, err := exists(h.paths(role).Plist); !ok && err == nil {
		return NotInstalled
	}
	out, err := h.run(ctx, "/bin/launchctl", "print", "system/"+Name(role))
	var exit *exec.ExitError
	switch {
	case err == nil:
		return launchdCondition(out)
	case errors.As(err, &exit) && exit.ExitCode() == notLoaded:
		return Stopped
	}
	return Unknown
}

// launchdCondition reads what launchctl print tells about a loaded service: one "key = value" per line, indented by
// one tab; deeper lines belong to nested parts. launchd starts a loaded service again whenever it ends.
func launchdCondition(print string) Condition {
	props := map[string]string{}
	for line := range strings.Lines(print) {
		if line, ok := strings.CutPrefix(line, "\t"); ok && !strings.HasPrefix(line, "\t") {
			key, value, _ := strings.Cut(strings.TrimSpace(line), " = ")
			props[key] = value
		}
	}
	code := props["last exit code"]
	switch {
	case props["state"] == "":
		return Unknown
	case props["state"] == "running":
		return Running
	case props["last terminating signal"] != "", code != "" && code != "0" && code != "(never exited)":
		return Failed
	}
	return Starting
}

func (h daemons) companions(role state.Role) []selfupdate.Companion {
	return []selfupdate.Companion{launchd.Companion(Name(role), h.options()...)}
}

func (h daemons) restart(ctx context.Context, role state.Role, result selfupdate.Result) error {
	if h.condition(ctx, role) == Stopped {
		return nil
	}
	return launchd.Restart(ctx, daemon(role), result, h.options()...)
}
