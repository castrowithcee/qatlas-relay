package service

import (
	"context"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

var roles = []state.Role{state.RoleClient, state.RoleServer}

// Companions returns the units that an update of the program at executable replaces together with it: those of the
// services set up, and none for a copy of the program that no service starts.
func Companions(executable string) []selfupdate.Companion { return thisHost().companions(executable) }

func (h host) companions(executable string) []selfupdate.Companion {
	var out []selfupdate.Companion
	for _, role := range h.updated(executable) {
		out = append(out, sysservice.Companion(Name(role), h.options()...))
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
	for _, role := range h.updated(executable) {
		if h.condition(ctx, role) != Stopped {
			errs = append(errs, sysservice.Restart(ctx, Name(role), result, h.options()...))
			continue
		}
		if slices.Contains(result.Companions, h.paths(role).Unit) {
			errs = append(errs, h.systemctl(ctx, "daemon-reload"))
		}
	}
	return errors.Join(errs...)
}

// updated lists the roles whose service starts the program at executable.
func (h host) updated(executable string) []state.Role {
	if !sameFile(executable, h.paths(state.RoleClient).Program) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(roles), func(r state.Role) bool { return !h.installed(r) })
}
