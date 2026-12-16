package update

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// lock takes the lock of another update in dir.
func (m *machine) lock(dir string) (release func()) {
	m.t.Helper()
	release, err := service.LockProgram(m.t.Context(), dir, m.mode, 0)
	if err != nil {
		m.t.Fatal(err)
	}
	return release
}

// byHand replaces the program like an update by hand.
func (m *machine) byHand() {
	m.t.Helper()
	if err := errors.Join(os.WriteFile(m.exe+".new", m.old, 0o755), os.Rename(m.exe, m.exe+".old"), os.Rename(m.exe+".new", m.exe)); err != nil {
		m.t.Fatal(err)
	}
}

func TestJobLeavesAnotherUpdateAlone(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	release := m.lock(m.dir)
	if r := m.mustPass(false); r.Available != "v0.1.1" || r.Problem != "" {
		t.Fatalf("got %+v", r)
	}
	release()
	m.mustPass(true)
	// Nothing stays locked.
	m.lock(m.dir)()
}

func TestUpdateByHandWaitsForTheJob(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	dir, err := state.UpdatesDir(state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	target, err := m.updater.Find(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	release := m.lock(dir)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := m.updater.Install(ctx, target, io.Discard); err == nil || m.Replaced() {
		t.Fatalf("it did not wait, err %v", err)
	}
	time.AfterFunc(100*time.Millisecond, release)
	if err := m.updater.Install(t.Context(), target, io.Discard); err != nil || !m.Replaced() {
		t.Fatalf("it did not go on, err %v", err)
	}
}

// The job knows only the release it was started as. Over one that a person installed meanwhile it could be a downgrade.
func TestJobLeavesAnUpdateByHandInPlace(t *testing.T) {
	signer := releasetest.NewSigner(t)
	for name, when := range map[string]func(m *machine){
		"while it waits": func(m *machine) {
			m.stream()
			m.pauses = m.byHand
		},
		"during the download": func(m *machine) {
			done := false
			m.updater.client.Progress = func(int64, int64) {
				if !done {
					done = true
					m.byHand()
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t, signer, signer, "v0.1.1")
			when(m)
			began := m.clock
			if r := m.mustPass(false); r.Problem != "" || m.clock.Sub(began) > time.Minute {
				t.Fatalf("got %+v after %v", r, m.clock.Sub(began))
			}
		})
	}
}

func TestUpdateByHandKeepsAnotherOneInPlace(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	target, err := m.updater.Find(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	m.byHand()
	if err := m.updater.Install(t.Context(), target, io.Discard); !errors.Is(err, errChanged) || m.Replaced() {
		t.Fatalf("got %v", err)
	}
}

// The client of the signed-in user takes over what a person installed, whichever release it is.
func TestRoleFollowsAnUpdateByHand(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	m.restarts = true
	m.byHand()
	if installed, err := m.pass(t.Context()); !installed || err != nil || m.automatic.held == nil || m.Replaced() {
		t.Fatalf("installed %v, err %v", installed, err)
	}
	m.held()
}

// A service that is set up while the job waits has streams and a unit the job does not know yet.
func TestJobStartsAgainForAnotherService(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	dirs := []string{m.role}
	m.stateDirs = func(context.Context) ([]string, error) { return dirs, nil }
	m.updater.client.Progress = func(int64, int64) { dirs = []string{m.role, t.TempDir()} }
	if r := m.mustPass(false); r.Problem != "" {
		t.Fatalf("got %+v", r)
	}
	m.streams = slices.Clone(dirs)
	m.updater.client.Progress = nil
	m.mustPass(true)
}

func TestJobRefusesFilesOfOthers(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	m.safe = func(context.Context) error { return errors.New("others can change it") }
	installed, err := m.pass(t.Context())
	if r := readRecord(m.dir); installed || err == nil || m.Replaced() || !strings.Contains(r.Problem, "others can change it") {
		t.Fatalf("installed %v, err %v, record %+v", installed, err, r)
	}
}

func TestLockThatCannotBeTakenIsTold(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	if err := os.MkdirAll(filepath.Join(m.dir, "install.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	if r := m.mustPass(false); r.Problem == "" {
		t.Fatalf("got %+v", r)
	}
}

func TestNoWordOfStreamsWhileAnotherUpdateRuns(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	defer m.lock(m.dir)()
	stream := m.stream()
	m.pauses = stream.Leave
	if r := m.mustPass(false); r.WaitingSince != nil {
		t.Fatalf("got %+v", r)
	}
}
