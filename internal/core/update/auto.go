package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	// passEvery is the time between two passes of a client that updates itself. The system starts its job as often.
	passEvery = 15 * time.Minute
	// checkEvery is the time between two looks for a release, with a random part of up to checkSpread, so that not all
	// machines ask at once.
	checkEvery  = 6 * time.Hour
	checkSpread = 6 * time.Hour
	// retryCheck and retryInstall are the waits after a failure.
	retryCheck   = time.Hour
	retryInstall = 6 * time.Hour
	// waitForEnd bounds how long one pass waits for the end of the streams, looking every pollEvery.
	waitForEnd = 10 * time.Minute
	pollEvery  = time.Second
)

// automatic keeps one program up to date. Where it has administrator rights, it takes nothing from the folders of the
// services but the lock that says whether streams run.
type automatic struct {
	updater *Updater
	mode    state.Mode
	dir     string   // folder of the record, which only administrators change for the system services
	streams []string // state folders of the roles that run the program
	// stateDirs reads streams again and safe refuses files that others can replace. Only the job has them.
	stateDirs func(context.Context) ([]string, error)
	safe      func(context.Context) error
	// install is false where the program can only tell about a release.
	install bool
	// restarts says that this process is the role itself, so no stream may begin until it ends.
	restarts bool
	// held keeps the locks until the process ends; without a reference the files would be closed earlier.
	held   func()
	report io.Writer
	now    func() time.Time
	pause  func(ctx context.Context, d time.Duration)
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// pass looks for a release when it is time, and installs a newer one while no stream runs. It returns whether a new
// program is in place. A failure is in the record as well.
func (a *automatic) pass(ctx context.Context) (installed bool, err error) {
	r := readRecord(a.dir)
	if err := a.look(ctx, &r); err != nil {
		return false, err
	}
	off, err := isOff(a.dir)
	if err != nil {
		return false, err
	}
	if off || !a.install || r.Available == "" {
		return false, a.waiting(&r, false)
	}
	if a.now().Before(r.NextInstall) {
		return false, nil
	}
	return a.renew(ctx, &r)
}

// renew installs the newest release while no stream runs.
func (a *automatic) renew(ctx context.Context, r *Record) (installed bool, err error) {
	if a.safe != nil {
		if err := a.safe(ctx); err != nil {
			return false, a.failed(ctx, r, err)
		}
	}
	// The download waits as well: streams may run for days, and each pass would load the release again.
	end, ok := a.begin(ctx, r)
	if !ok {
		return false, nil
	}
	if a.updater.Replaced() {
		return a.follow(end), nil
	}
	end()
	// What to install comes from the release source alone, never from the record.
	target, err := a.updater.Find(ctx, "")
	if err != nil || target.Current {
		return false, a.failed(ctx, r, err)
	}
	prepared, err := a.updater.client.Prepare(ctx, target)
	if err != nil {
		return false, a.failed(ctx, r, err)
	}
	if end, ok = a.begin(ctx, r); !ok {
		return false, nil
	}
	if a.updater.Replaced() {
		return a.follow(end), nil
	}
	if a.restarts {
		a.held = end
	} else {
		defer end()
	}
	err = a.updater.installPrepared(ctx, prepared, a.report)
	if _, unfinished := errors.AsType[*Unfinished](err); err != nil && !unfinished {
		end()
		return false, a.failed(ctx, r, err)
	}
	next := Record{Installed: target.Version}
	if err != nil {
		next.Problem, next.NextCheck = err.Error(), a.now().Add(checkEvery)
	}
	return true, errors.Join(err, writeRecord(a.dir, a.mode, next))
}

// begin waits for the end of the streams and then keeps new ones and every other update and setup away until end is
// called. It returns false where this pass has to give up, also because a service was set up or removed since it
// began.
func (a *automatic) begin(ctx context.Context, r *Record) (end func(), ok bool) {
	release, ok := a.hold(ctx, r)
	if !ok {
		return nil, false
	}
	_ = a.waiting(r, false)
	unlock, err := service.LockProgram(ctx, a.dir, a.mode, 0)
	if err != nil {
		release()
		if !errors.Is(err, service.ErrInstalling) {
			_ = a.failed(ctx, r, err)
		}
		return nil, false
	}
	end = func() { unlock(); release() }
	if a.outdated(ctx) {
		end()
		return nil, false
	}
	return end, true
}

// outdated reports whether the services are others than at the start of the pass.
func (a *automatic) outdated(ctx context.Context) bool {
	if a.stateDirs == nil {
		return false
	}
	dirs, err := a.stateDirs(ctx)
	return err != nil || !slices.Equal(dirs, a.streams) || a.updater.changed()
}

// follow ends a pass after somebody else replaced the program. A role goes on as the new one, whichever release that
// is; the job leaves it to its next start.
func (a *automatic) follow(end func()) (restart bool) {
	if !a.restarts {
		end()
		return false
	}
	a.held = end
	return true
}

// look asks for the newest release when it is time or when another version is installed than at the last look.
func (a *automatic) look(ctx context.Context, r *Record) error {
	now, installed := a.now(), a.updater.Installed()
	// A time too far ahead comes from a clock that was wrong.
	if r.Installed == installed && now.Before(r.NextCheck) && r.NextCheck.Before(now.Add(checkEvery+checkSpread+time.Minute)) {
		return nil
	}
	target, err := a.updater.Find(ctx, "")
	if errors.Is(err, selfupdate.ErrDevelopmentBuild) || ctx.Err() != nil {
		return errors.Join(err, ctx.Err())
	}
	if r.Installed != installed {
		*r = Record{Installed: installed}
	}
	if err != nil {
		r.Problem, r.NextCheck = err.Error(), now.Add(retryCheck+rand.N(retryCheck))
		return errors.Join(err, writeRecord(a.dir, a.mode, *r))
	}
	newer := ""
	if !target.Current {
		newer = target.Version
	}
	if newer != r.Available {
		*r = Record{Installed: installed, Available: newer, WaitingSince: r.WaitingSince}
	}
	if a.now().After(r.NextInstall) {
		r.Problem = ""
	}
	r.NextCheck = now.Add(checkEvery + rand.N(checkSpread))
	return writeRecord(a.dir, a.mode, *r)
}

// hold keeps new streams away once none runs. It gives up after waitForEnd, when ctx ends, when a person switches the
// updates off, and where the program of the job was replaced.
func (a *automatic) hold(ctx context.Context, r *Record) (release func(), ok bool) {
	for end := a.now().Add(waitForEnd); ; {
		if !a.restarts && a.updater.Replaced() {
			return nil, false
		}
		if off, err := isOff(a.dir); off || err != nil {
			_ = a.waiting(r, false)
			return nil, false
		}
		if release, ok := busy.Hold(a.streams...); ok {
			return release, true
		}
		_ = a.waiting(r, true)
		if !a.now().Before(end) {
			return nil, false
		}
		if a.pause(ctx, pollEvery); ctx.Err() != nil {
			return nil, false
		}
	}
}

// waiting records whether the installation waits for the end of streams.
func (a *automatic) waiting(r *Record, waits bool) error {
	if waits == (r.WaitingSince != nil) {
		return nil
	}
	r.WaitingSince = nil
	if waits {
		now := a.now()
		r.WaitingSince = &now
	}
	return writeRecord(a.dir, a.mode, *r)
}

// failed records an installation that did not happen. A nil err means that there was nothing to install any more.
func (a *automatic) failed(ctx context.Context, r *Record, err error) error {
	if ctx.Err() != nil {
		return err
	}
	r.WaitingSince = nil
	if err == nil {
		r.Available = ""
	} else {
		r.Problem, r.NextInstall = err.Error(), a.now().Add(retryInstall)
	}
	return errors.Join(err, writeRecord(a.dir, a.mode, *r))
}

// RunJob is one pass for the program of the system services. Only the system calls it, as the job that
// service.UpdaterName names. A failure goes to report and into the record, and the next pass tries again.
func RunJob(ctx context.Context, h Host, report io.Writer) error {
	if !service.IsSystemProgram(h.Executable) {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "the system runs this only for the program of its services",
			NextStep: "Update this program with: qrelay update"}
	}
	if !service.IsAdmin() {
		return service.NeedsAdmin("updating the system services needs administrator rights")
	}
	dir, err := state.UpdatesDir(state.ModeSystem)
	if err != nil {
		return err
	}
	stateDirs := func(ctx context.Context) ([]string, error) { return service.StateDirs(ctx, h.Executable) }
	streams, err := stateDirs(ctx)
	if err != nil {
		return err
	}
	a := &automatic{updater: New(h), mode: state.ModeSystem, dir: dir, streams: streams, stateDirs: stateDirs,
		safe: service.CheckFiles, install: true,
		report: report, now: time.Now, pause: pause}
	_, err = a.pass(ctx)
	if err != nil && !errors.Is(err, selfupdate.ErrDevelopmentBuild) {
		_, _ = fmt.Fprintf(report, "automatic update: %v\n", err)
	}
	return nil
}
