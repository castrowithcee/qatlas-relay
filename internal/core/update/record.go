package update

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileretry"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/release"
)

// offName marks that automatic updates are off. It is a file of its own, so a running update never overwrites the
// decision of a person.
const (
	offName    = "off"
	recordName = "status.json"
)

// Record is what the automatic updates of a program found out.
type Record struct {
	// Installed is the version that looked.
	Installed string `json:"installed"`
	// Available is the newest release, where it is newer than the installed one.
	Available string `json:"available,omitempty"`
	// WaitingSince is since when the installation waits for the end of the streams that run through this machine.
	WaitingSince *time.Time `json:"waiting_since,omitempty"`
	// Problem is why the last look or installation failed.
	Problem     string    `json:"problem,omitempty"`
	NextCheck   time.Time `json:"next_check,omitzero"`
	NextInstall time.Time `json:"next_install,omitzero"`
}

// Auto is the state of the automatic updates of one program.
type Auto struct {
	Record
	On bool
	// Mode is state.ModeSystem for the program of the system services.
	Mode state.Mode
	// Installs is false where the program only tells about a release, and Missing where the job of the system is not set
	// up that installs it.
	Installs, Missing bool
}

// Needed says how much the client needs an update.
type Needed string

const (
	// NeededNow means that the server refuses the version of this machine, NeededSoon that a coming release of it will.
	NeededNow  Needed = "now"
	NeededSoon Needed = "soon"
)

// NeededBy returns whether the server needs this machine to update, and to which release, which may be unknown.
func NeededBy(s *client.Status) (needed Needed, release string) {
	switch {
	case s == nil:
	case s.Problem != nil && s.Problem.Reason == client.ClientTooOld:
		return NeededNow, s.Problem.Release
	case s.NeededRelease != "":
		return NeededSoon, s.NeededRelease
	}
	return "", ""
}

// Command installs the newest release by hand.
func (a Auto) Command() string {
	if a.Mode == state.ModeUser {
		return release.Program + " update"
	}
	return service.AsAdmin(service.SystemProgram()) + " update"
}

// modeOf tells whose updates those of the program at executable are.
func modeOf(executable string) state.Mode {
	if service.IsSystemProgram(executable) {
		return state.ModeSystem
	}
	return state.ModeUser
}

// AutoOf returns the state of the automatic updates of the system services or of the signed-in user.
func AutoOf(mode state.Mode) (Auto, error) {
	dir, err := state.UpdatesDir(mode)
	if err != nil {
		return Auto{}, err
	}
	off, err := isOff(dir)
	a := Auto{Record: readRecord(dir), On: !off, Mode: mode, Installs: true}
	if mode == state.ModeUser {
		a.Installs = canRestart
	} else {
		a.Missing = service.MissesUpdater(context.Background())
	}
	return a, err
}

// Auto returns the state of the automatic updates of this program.
func (u *Updater) Auto() (Auto, error) { return AutoOf(modeOf(u.client.Executable)) }

// SetAuto switches the automatic updates of this program. Those of the system services need administrator rights.
func (u *Updater) SetAuto(on bool) error {
	mode := modeOf(u.client.Executable)
	dir, err := state.UpdatesDir(mode)
	if err != nil {
		return err
	}
	if on {
		err = os.Remove(filepath.Join(dir, offName))
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	} else if err = makeDir(dir, mode); err == nil {
		err = os.WriteFile(filepath.Join(dir, offName), nil, 0o644)
	}
	if errors.Is(err, fs.ErrPermission) {
		return service.NeedsAdmin("only an administrator switches the updates of the system services")
	}
	return err
}

func isOff(dir string) (bool, error) {
	_, err := os.Lstat(filepath.Join(dir, offName))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// makeDir makes the folder of the records. Everyone may read those of the system, whatever the umask of the
// administrator says.
func makeDir(dir string, mode state.Mode) error {
	if mode == state.ModeUser {
		return os.MkdirAll(dir, 0o700)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.Chmod(dir, 0o755)
}

// readRecord returns an empty record where there is none that can be read: the next look makes a new one.
func readRecord(dir string) Record {
	var r Record
	b, err := os.ReadFile(filepath.Join(dir, recordName))
	if err != nil || json.Unmarshal(b, &r) != nil {
		return Record{}
	}
	return r
}

// writeRecord replaces the record in one step.
func writeRecord(dir string, mode state.Mode, r Record) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := makeDir(dir, mode); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+recordName+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err := errors.Join(err, f.Chmod(0o644), f.Close()); err != nil {
		return err
	}
	return fileretry.Do(func() error { return os.Rename(f.Name(), filepath.Join(dir, recordName)) },
		fileretry.Options{Transient: fileretry.Transient})
}

// forget drops the record after an installation by hand, so nobody is told about a release that is installed.
func forget(executable string) {
	if dir, err := state.UpdatesDir(modeOf(executable)); err == nil {
		_ = os.Remove(filepath.Join(dir, recordName))
	}
}
