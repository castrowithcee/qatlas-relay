package service

import (
	"context"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

var roles = []state.Role{state.RoleClient, state.RoleServer}

// Companions returns the files that an update of the program at executable replaces together with it: those that
// define the services set up, and none for a copy of the program that no service starts.
func Companions(executable string) []selfupdate.Companion { return thisHost().companions(executable) }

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

// updated lists the roles whose service starts the program at executable.
func (h host) updated(ctx context.Context, executable string) []state.Role {
	m := h.manager()
	if !sameFile(executable, m.program()) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(roles), func(r state.Role) bool { return m.condition(ctx, r) == NotInstalled })
}
