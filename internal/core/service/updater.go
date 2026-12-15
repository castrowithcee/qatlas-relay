package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// UpdaterName is the job of the system that keeps the program of the services up to date. The services cannot do
// that: they run without rights and must not change the program they start. So the system starts this job with
// administrator rights every 15 minutes, for a moment, and it takes nothing from a service but the word that streams
// run.
const UpdaterName = program + "-update"

// updaterArguments are what the job passes to the program.
var updaterArguments = []string{"update", "auto", "run"}

// updaterFiles are the files that define the job, by their path in a release archive.
func updaterFiles() (map[string][]byte, error) {
	files := map[string][]byte{}
	for path, name := range map[string]string{
		"lib/systemd/system/" + UpdaterName + ".service":  UpdaterName + ".service",
		"lib/systemd/system/" + UpdaterName + ".timer":    UpdaterName + ".timer",
		"Library/LaunchDaemons/" + UpdaterName + ".plist": UpdaterName + ".plist",
	} {
		text, err := unitFiles.ReadFile("units/" + name)
		if err != nil {
			return nil, err
		}
		files[path] = text
	}
	return files, nil
}

// CheckFiles returns an error if someone else than an administrator can replace the program of the services or a file
// that an update replaces together with it.
func CheckFiles(ctx context.Context) error { return thisHost().checkFiles(ctx) }

func (h host) checkFiles(ctx context.Context) error {
	m := h.manager()
	files := slices.Concat([]selfupdate.Companion{{Path: m.program()}}, manpage(m.program()), h.companions(m.program()),
		m.updaterCompanions())
	for _, f := range files {
		if err := h.secure(f.Path); err != nil {
			return err
		}
	}
	return nil
}

// installUpdater sets the job up. It returns why not where someone else than an administrator could replace what the job
// runs or writes: that would run with administrator rights.
func (h host) installUpdater(ctx context.Context) (refused string, err error) {
	m := h.manager()
	if err := h.checkFiles(ctx); err != nil {
		return err.Error(), m.removeUpdater(ctx)
	}
	if err := m.installUpdater(ctx); err != nil {
		return "", &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("set up the job %s: %v", UpdaterName, err),
			NextStep: "Fix the cause, then repeat the command."}
	}
	return "", nil
}

// removeUpdater removes the job once no service is left.
func (h host) removeUpdater(ctx context.Context) error {
	m := h.manager()
	if slices.ContainsFunc(roles, func(r state.Role) bool { return m.condition(ctx, r) != NotInstalled }) {
		return nil
	}
	return m.removeUpdater(ctx)
}

// MissesUpdater reports whether the job is not set up. Windows tells that only to administrators.
func MissesUpdater(ctx context.Context) bool {
	h := thisHost()
	return (h.goos != "windows" || h.admin()) && !h.manager().hasUpdater(ctx)
}

// SystemProgram is the program that the system services start.
func SystemProgram() string { return thisHost().manager().program() }

// IsSystemProgram reports whether executable is the program that the system services start.
func IsSystemProgram(executable string) bool { return sameFile(executable, SystemProgram()) }

// StateDirs returns the state folders of the services that start the program at executable.
func StateDirs(ctx context.Context, executable string) ([]string, error) {
	var dirs []string
	var errs []error
	for _, role := range thisHost().updated(ctx, executable) {
		dir, err := state.Dir(role, state.ModeSystem)
		dirs, errs = append(dirs, dir), append(errs, err)
	}
	return dirs, errors.Join(errs...)
}

// NeedsAdmin refuses what only an administrator may do.
func NeedsAdmin(message string) error {
	return &core.Error{Code: output.CodePermission, Message: message, NextStep: adminStep}
}

// IsAdmin reports whether this process has administrator rights.
func IsAdmin() bool { return isAdmin() }

// updaterCompanions are the files of the job that an update replaces.
func (h host) updaterCompanions(ctx context.Context) []selfupdate.Companion {
	if m := h.manager(); m.hasUpdater(ctx) {
		return m.updaterCompanions()
	}
	return nil
}
