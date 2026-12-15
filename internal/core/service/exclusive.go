package service

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	programLock = "install.lock"
	// LockWait is how long a person waits for the end of another installation.
	LockWait = time.Minute
	lockPoll = 200 * time.Millisecond
)

// ErrInstalling says that another process replaces the program or sets up its services.
var ErrInstalling = &core.Error{Code: output.CodeRuntime, Message: "another update or setup of qrelay is running on this machine",
	NextStep: "Wait for its end, then repeat the command."}

// LockProgram keeps every other update and setup of a program away until release is called. dir is its folder of
// state.UpdatesDir. It waits that long for the end of another one, and then returns ErrInstalling.
func LockProgram(ctx context.Context, dir string, mode state.Mode, wait time.Duration) (release func(), err error) {
	if err := state.MakeUpdatesDir(dir, mode); err != nil {
		return nil, err
	}
	for end := time.Now().Add(wait); ; {
		release, ok, err := busy.LockProgram(filepath.Join(dir, programLock), mode == state.ModeSystem)
		if ok || err != nil {
			return release, err
		}
		if !time.Now().Before(end) {
			return nil, ErrInstalling
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(lockPoll):
		}
	}
}

// FileOf identifies the file at path for os.SameFile, or returns nil.
func FileOf(path string) os.FileInfo {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	os.SameFile(info, info) // Windows looks the identity up at the first comparison, and by the path
	return info
}

// ownFile is the file of this process. It is read at the start, because an update puts another one in its place.
var ownFile = func() os.FileInfo {
	path, err := os.Executable()
	if err != nil {
		return nil
	}
	return FileOf(path)
}()

// OwnFile identifies the file that this process was started from. It is nil if that was replaced right away.
func OwnFile() os.FileInfo { return ownFile }

// Replaced reports whether another file than the one that file identifies is at path.
func Replaced(path string, file os.FileInfo) bool {
	now := FileOf(path)
	return file == nil || now == nil || !os.SameFile(file, now)
}

func ownReplaced() bool {
	path, err := os.Executable()
	return err != nil || Replaced(path, ownFile)
}

// exclusively runs a setup or removal while no update of the program runs. A process that an update overtook must not
// go on: it would put the units of the previous release beside the new program.
func (h host) exclusively(ctx context.Context, do func() error) error {
	if there, err := exists(h.manager().program()); err != nil {
		return err
	} else if !there {
		return do() // there is nothing to update yet
	}
	dir, err := state.UpdatesDir(state.ModeSystem)
	if err != nil {
		return err
	}
	release, err := LockProgram(ctx, dir, state.ModeSystem, LockWait)
	if err != nil {
		return err
	}
	defer release()
	if h.replaced() {
		return &core.Error{Code: output.CodeRuntime, Message: "qrelay was updated in the meantime", NextStep: "Repeat the command."}
	}
	return do()
}

// StoppedRoles lists the roles whose service could start the program at executable but does not run.
func StoppedRoles(ctx context.Context, executable string) []state.Role {
	h := thisHost()
	return slices.DeleteFunc(h.updated(ctx, executable), func(r state.Role) bool { return h.manager().condition(ctx, r) != Stopped })
}
