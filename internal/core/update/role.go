package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// RunRole is the process of a role, see service.Run. The client of the signed-in user also keeps its own program up to
// date and goes on as the new one; the program of the system services has RunJob for that.
func RunRole(ctx context.Context, h Host, role state.Role, mode state.Mode) error {
	run := func(ctx context.Context) error { return service.Run(ctx, role, mode) }
	if role != state.RoleClient || mode != state.ModeUser || service.IsSystemProgram(h.Executable) {
		return run(ctx)
	}
	dir, err := state.UpdatesDir(mode)
	if err != nil {
		return err
	}
	streams, err := state.Dir(role, mode)
	if err != nil {
		return err
	}
	updater := New(h)
	updater.self = true
	a := &automatic{updater: updater, mode: mode, dir: dir, streams: []string{streams}, install: canRestart(ctx), restarts: true,
		report: os.Stderr, now: time.Now, pause: pause}
	return a.beside(ctx, run, func() error { return restart(context.WithoutCancel(ctx), h.Executable) })
}

// beside runs work and keeps the program up to date until work ends. After an update it ends work and calls again.
func (a *automatic) beside(ctx context.Context, work func(context.Context) error, again func() error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	updated := false
	var updates sync.WaitGroup
	updates.Go(func() {
		if updated = a.keep(ctx); updated {
			cancel()
		}
	})
	err := work(ctx)
	cancel()
	updates.Wait() // a replacement that has begun runs to its end
	if err != nil || !updated {
		return err
	}
	return again()
}

// keep makes passes until one installed a release, which it reports, or ctx ends.
func (a *automatic) keep(ctx context.Context) bool {
	for ctx.Err() == nil {
		installed, err := a.pass(ctx)
		if errors.Is(err, selfupdate.ErrDevelopmentBuild) {
			return false
		}
		if err != nil && ctx.Err() == nil {
			_, _ = fmt.Fprintf(a.report, "automatic update: %v\n", err)
		}
		if installed {
			return true
		}
		a.pause(ctx, passEvery)
	}
	return false
}
