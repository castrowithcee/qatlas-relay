// Package update lists, verifies and installs releases of qrelay and runs the transitions a release carries. Both
// surfaces use it and word their own texts.
package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/release"
	"github.com/castrowithcee/qatlas-relay/internal/version"
)

// minimumVersion is the oldest release that can be installed.
const minimumVersion = "v0.1.0"

// Command and MigrateCommand are the arguments of the transition step. Every older installation calls the new
// program with "update migrate <previous version>", so they never change.
const (
	Command        = "update"
	MigrateCommand = "migrate"
)

// Host is everything the self-update takes from the machine. Tests make their own, so that no real release server,
// key or installed program is involved.
type Host struct {
	API        string
	Keys       []ssh.PublicKey
	Executable string
	Version    string
	// File is what lay at Executable when this process started. Where it is nil, New looks itself.
	File os.FileInfo
}

// ThisHost describes the running program and the releases it trusts.
func ThisHost() (Host, error) {
	exe, err := os.Executable()
	if err != nil {
		return Host{}, fmt.Errorf("cannot find the running program: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	file := service.OwnFile()
	if file == nil {
		return Host{}, errChanged
	}
	return Host{API: release.API(), Keys: release.TrustedKeys(), Executable: exe, Version: version.Version, File: file}, nil
}

// Updater reads and installs the releases of one host.
type Updater struct {
	client *selfupdate.Client
	// self says that this process is the client of the signed-in user, which restarts itself.
	self bool
	file os.FileInfo // what client.Executable was when this process started
}

// errChanged stops a process that another update or setup overtook: what it knows about the installation is outdated.
var errChanged = errors.New("qrelay was updated or set up anew in the meantime; repeat the command")

// New returns the updater of h.
func New(h Host) *Updater {
	if h.File == nil {
		h.File = service.FileOf(h.Executable)
	}
	return &Updater{file: h.File, client: &selfupdate.Client{
		RepositoryAPI:  strings.TrimRight(h.API, "/"),
		CurrentVersion: h.Version,
		MinimumVersion: minimumVersion,
		ArchiveName:    release.ArchiveName,
		UserAgent:      release.Program + "/" + h.Version,
		Namespace:      release.Namespace,
		SignatureAsset: release.SignatureAsset,
		TrustedKeys:    h.Keys,
		ProgramName:    release.Program,
		Companions:     service.Companions(h.Executable),
		Executable:     h.Executable,
		TransitionArgs: []string{Command, MigrateCommand},
		// shortcut: no release has changed stored state yet, so an older one is accepted as it is; once one does,
		// check here that the older program reads the state.
		ValidateRollback: func(context.Context, *selfupdate.Prepared) error { return nil },
	}}
}

// Installed is the version of the running program.
func (u *Updater) Installed() string { return u.client.CurrentVersion }

// List returns the releases to choose from, the newest first: the newest stable ones, a newer release candidate and
// the installed one.
func (u *Updater) List(ctx context.Context) ([]selfupdate.Entry, error) { return u.client.List(ctx) }

// Find returns the release tag, or the newest stable one where tag is empty. Current is set where there is nothing to
// install. A tag that cannot be installed is a *selfupdate.TargetError.
func (u *Updater) Find(ctx context.Context, tag string) (selfupdate.Target, error) {
	if tag == "" {
		newest, err := u.client.Check(ctx)
		if err != nil {
			return selfupdate.Target{}, err
		}
		if !newest.UpdateAvailable {
			return selfupdate.Target{Entry: selfupdate.Entry{Version: u.Installed(), Current: true}}, nil
		}
		tag = newest.Latest
	}
	return u.client.Target(ctx, tag)
}

// Consequences says what installing target does on this machine now.
func (u *Updater) Consequences(target selfupdate.Target) selfupdate.Consequences {
	return u.client.Consequences(target)
}

// Replaced reports whether another program than the running one is installed by now.
func (u *Updater) Replaced() bool { return service.Replaced(u.client.Executable, u.file) }

// changed reports whether the files that belong to the program are others by now, because a service was set up or
// removed.
func (u *Updater) changed() bool {
	return !slices.Equal(u.client.Companions, service.Companions(u.client.Executable))
}

// Install downloads and verifies target, replaces the program, runs the transitions of the new release, whose output
// goes to report, and restarts the services that run the program. Cancelling ctx stops the download; a replacement
// that has begun runs to its end. An *Unfinished error means that the new program is installed but a later step
// failed. After any other error the previous program is in place. It waits a moment for the end of another update.
func (u *Updater) Install(ctx context.Context, target selfupdate.Target, report io.Writer) error {
	u.client.Companions = service.Companions(u.client.Executable) // a service may be set up since New
	prepared, err := u.client.Prepare(ctx, target)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	mode := modeOf(u.client.Executable)
	dir, err := state.UpdatesDir(mode)
	if err != nil {
		return err
	}
	release, err := service.LockProgram(ctx, dir, mode, service.LockWait)
	if err != nil {
		return err
	}
	defer release()
	if u.Replaced() || u.changed() {
		return errChanged
	}
	err = u.installPrepared(ctx, prepared, report)
	if _, unfinished := errors.AsType[*Unfinished](err); err == nil || unfinished {
		forget(u.client.Executable)
	}
	return err
}

// installPrepared is the part of Install that changes the installation. The caller holds service.LockProgram.
func (u *Updater) installPrepared(ctx context.Context, prepared *selfupdate.Prepared, report io.Writer) error {
	u.client.TransitionStderr = report
	ctx = context.WithoutCancel(ctx)
	stopped := service.StoppedRoles(ctx, u.client.Executable)
	exe := u.client.Executable
	userRan := service.UserClientRuns(ctx, exe)
	result, err := u.client.InstallPrepared(ctx, prepared)
	var unfinished Unfinished
	if te, ok := errors.AsType[*selfupdate.TransitionError](err); ok && !te.Reverted && result.Updated {
		unfinished.Transitions = te.Err
	} else if err != nil {
		err = errors.Join(err, service.RestartStarted(ctx, exe, u.Installed(), stopped))
		if !u.self && !userRan {
			// It started while the new program was in place.
			err = errors.Join(err, service.RestartUserClient(ctx, exe))
		}
		return err
	}
	unfinished.Restart = service.Restart(ctx, exe, result)
	if !u.self {
		unfinished.Restart = errors.Join(unfinished.Restart, service.RestartUserClient(ctx, exe))
	}
	if unfinished != (Unfinished{}) {
		return &unfinished
	}
	return nil
}

// Unfinished reports a new release that is installed while a later step failed: its transitions, which
// "qrelay update migrate" runs again, or the restart of the services.
type Unfinished struct{ Transitions, Restart error }

func (e *Unfinished) Error() string { return errors.Join(e.Transitions, e.Restart).Error() }

// CleanupLeftovers removes the program a Windows update moved aside; the running program could not delete it.
func CleanupLeftovers() {
	if h, err := ThisHost(); err == nil {
		_ = selfupdate.CleanupLeftovers(h.Executable)
	}
}
