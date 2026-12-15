//go:build !windows

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// onlyAdminsChange returns an error if someone else than root can replace the file at path.
func onlyAdminsChange(path string) error {
	for {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		stat := info.Sys().(*syscall.Stat_t)
		mode := info.Mode().Perm()
		if stat.Uid != 0 || mode&0o002 != 0 || mode&0o020 != 0 && !equalsRoot(int(stat.Gid)) {
			return fmt.Errorf("others than root can change %s", path)
		}
		parent := filepath.Dir(path)
		if parent == path {
			return nil
		}
		path = parent
	}
}

// equalsRoot tells the groups whose members the system trusts like root: its own, and "staff" of Debian, which may
// change /usr/local.
func equalsRoot(gid int) bool {
	if gid == 0 {
		return true
	}
	if ok, err := exists("/etc/debian_version"); !ok || err != nil {
		return false
	}
	g, err := user.LookupGroupId(strconv.Itoa(gid))
	return err == nil && g.Name == "staff"
}

// updaterPaths are the installed files of the job.
func (h systemd) updaterPaths() (unit, timer string) {
	dir := filepath.Dir(h.paths(state.RoleClient).Unit)
	return filepath.Join(dir, UpdaterName+".service"), filepath.Join(dir, UpdaterName+".timer")
}

func (h systemd) installUpdater(ctx context.Context) error {
	unit, timer := h.updaterPaths()
	for _, path := range []string{unit, timer} {
		text, err := unitFiles.ReadFile("units/" + filepath.Base(path))
		if err != nil {
			return err
		}
		if err := writeUnit(path, text); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "--quiet", "--now", UpdaterName + ".timer"}} {
		if err := h.systemctl(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

func (h systemd) removeUpdater(ctx context.Context) error {
	if !h.hasUpdater(ctx) {
		return nil
	}
	if err := h.systemctl(ctx, "disable", "--quiet", "--now", UpdaterName+".timer"); err != nil {
		return err
	}
	unit, timer := h.updaterPaths()
	return errors.Join(removeFile(timer), removeFile(unit), h.systemctl(ctx, "daemon-reload"))
}

func removeFile(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (h systemd) hasUpdater(context.Context) bool {
	_, timer := h.updaterPaths()
	ok, err := exists(timer)
	return ok && err == nil
}

func (h systemd) updaterCompanions() []selfupdate.Companion {
	unit, timer := h.updaterPaths()
	return []selfupdate.Companion{{Entry: "lib/systemd/system/" + filepath.Base(unit), Path: unit},
		{Entry: "lib/systemd/system/" + filepath.Base(timer), Path: timer}}
}

func (h systemd) renewUpdater(ctx context.Context) error {
	if err := h.systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	return h.systemctl(ctx, "restart", UpdaterName+".timer")
}

func (h daemons) updaterPlist() string {
	return filepath.Join(filepath.Dir(h.paths(state.RoleClient).Plist), UpdaterName+".plist")
}

func (h daemons) installUpdater(ctx context.Context) error {
	text, err := unitFiles.ReadFile("units/" + UpdaterName + ".plist")
	if err != nil {
		return err
	}
	path := h.updaterPlist()
	if h.hasUpdater(ctx) {
		// A loaded job keeps its old definition. It may also be set up but not loaded.
		_, _ = h.run(ctx, "/bin/launchctl", "bootout", "system/"+UpdaterName)
	}
	if err := writeUnit(path, text); err != nil {
		return err
	}
	// launchd unloads in the background and refuses the job until it is done.
	for range 10 {
		if _, err = h.run(ctx, "/bin/launchctl", "bootstrap", "system", path); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(h.poll):
		}
	}
	return err
}

func (h daemons) removeUpdater(ctx context.Context) error {
	if !h.hasUpdater(ctx) {
		return nil
	}
	_, _ = h.run(ctx, "/bin/launchctl", "bootout", "system/"+UpdaterName)
	return removeFile(h.updaterPlist())
}

func (h daemons) hasUpdater(context.Context) bool {
	ok, err := exists(h.updaterPlist())
	return ok && err == nil
}

func (h daemons) updaterCompanions() []selfupdate.Companion {
	path := h.updaterPlist()
	return []selfupdate.Companion{{Entry: "Library/LaunchDaemons/" + filepath.Base(path), Path: path}}
}

// renewUpdater leaves the job loaded as it is: it may be the caller, and unloading would end it in the middle of the
// update. launchd reads the new file at the next start of the machine.
func (h daemons) renewUpdater(context.Context) error { return nil }
