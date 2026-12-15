package service

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/release"
)

var roles = []state.Role{state.RoleClient, state.RoleServer}

// Companions returns the files that an update of the program at executable replaces together with it: its manpage and,
// where services start it, the files that define them.
func Companions(executable string) []selfupdate.Companion {
	return append(manpage(executable), thisHost().companions(executable)...)
}

// manpage is the manpage of the release, installed beside the program where the installer put it: <prefix>/bin/qrelay
// and <prefix>/share/man/man1. Windows archives carry none, and a program outside a bin folder has no known manpage
// place.
func manpage(executable string) []selfupdate.Companion {
	bin := filepath.Dir(executable)
	if runtime.GOOS == "windows" || filepath.Base(bin) != "bin" {
		return nil
	}
	man := filepath.Join(filepath.Dir(bin), "share", "man", "man1", filepath.Base(release.ManEntry))
	return []selfupdate.Companion{{Entry: release.ManEntry, Path: man}}
}

func (h host) companions(executable string) []selfupdate.Companion {
	var out []selfupdate.Companion
	ctx := context.Background()
	served := h.updated(ctx, executable)
	for _, role := range served {
		out = append(out, h.manager().companions(role)...)
	}
	if len(served) > 0 {
		out = append(out, h.updaterCompanions(ctx)...)
	}
	return out
}

// Restart brings the services to the version that an update installed at executable. A service that was stopped
// stays stopped.
func Restart(ctx context.Context, executable string, result selfupdate.Result) error {
	return thisHost().restart(ctx, executable, result)
}

func (h host) restart(ctx context.Context, executable string, result selfupdate.Result) error {
	var errs []error
	for _, role := range h.updated(ctx, executable) {
		errs = append(errs, h.manager().restart(ctx, role, result))
	}
	if slices.ContainsFunc(h.manager().updaterCompanions(), func(c selfupdate.Companion) bool {
		return slices.Contains(result.Companions, c.Path)
	}) {
		errs = append(errs, h.manager().renewUpdater(ctx))
	}
	return errors.Join(errs...)
}

// RestartStarted restarts those of the roles that run by now: they started while an update had its program in place that
// it took back.
func RestartStarted(ctx context.Context, executable, installed string, roles []state.Role) error {
	return thisHost().restartStarted(ctx, executable, installed, roles)
}

func (h host) restartStarted(ctx context.Context, executable, installed string, roles []state.Role) error {
	var errs []error
	for _, role := range h.updated(ctx, executable) {
		if slices.Contains(roles, role) {
			errs = append(errs, h.manager().restart(ctx, role, selfupdate.Result{Latest: installed}))
		}
	}
	return errors.Join(errs...)
}

// updated lists the roles whose service starts the program at executable.
func (h host) updated(ctx context.Context, executable string) []state.Role {
	m := h.manager()
	if !sameFile(executable, m.program()) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(roles), func(r state.Role) bool { return m.condition(ctx, r) == NotInstalled })
}
