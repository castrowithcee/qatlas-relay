package update

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/releasefake"
)

// The self-update runs the program it installed for the transitions. Under Windows that is a copy of the test binary here.
const programEnv = "QRELAY_TEST_AS_PROGRAM"

func TestMain(m *testing.M) {
	if os.Getenv(programEnv) != "" {
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// machine is a program that keeps itself up to date from a fake release server, with a clock of its own.
type machine struct {
	*automatic
	t      *testing.T
	exe    string
	old    []byte
	clock  time.Time
	role   string // state folder of the role that runs the program
	pauses func() // called whenever the updates wait
}

func newMachine(t *testing.T, signer, trusted ssh.Signer, tags ...string) *machine {
	t.Helper()
	// A script is much smaller than the test binary, which only Windows needs.
	name, program := "qrelay", []byte("#!/bin/sh\nexit 0\n")
	if runtime.GOOS == "windows" {
		self, err := os.ReadFile(os.Args[0])
		if err != nil {
			t.Fatal(err)
		}
		name, program = "qrelay.exe", self
	}
	m := &machine{t: t, exe: filepath.Join(t.TempDir(), name), old: []byte("v0.1.0"), clock: time.Now(), role: t.TempDir(), pauses: func() {}}
	if err := os.WriteFile(m.exe, m.old, 0o755); err != nil {
		t.Fatal(err)
	}
	var releases []releasefake.Release
	for _, tag := range tags {
		releases = append(releases, releasefake.Release{Tag: tag, Program: program})
	}
	srv := releasefake.New(t, signer, releases...)
	t.Setenv(state.RootEnv, t.TempDir())
	t.Setenv(programEnv, "1")
	m.automatic = &automatic{
		updater: New(Host{API: srv.API(), Keys: []ssh.PublicKey{trusted.PublicKey()}, Executable: m.exe, Version: "v0.1.0"}),
		mode:    state.ModeUser, dir: filepath.Join(t.TempDir(), "update"), streams: []string{m.role}, install: true, report: io.Discard,
		now:   func() time.Time { return m.clock },
		pause: func(_ context.Context, d time.Duration) { m.clock = m.clock.Add(d); m.pauses() }}
	return m
}

func (m *machine) replaced() bool {
	m.t.Helper()
	b, err := os.ReadFile(m.exe)
	if err != nil {
		m.t.Fatal(err)
	}
	return string(b) != string(m.old)
}

func (m *machine) mustPass(wantInstalled bool) Record {
	m.t.Helper()
	installed, err := m.pass(m.t.Context())
	if err != nil || installed != wantInstalled || m.replaced() != wantInstalled {
		m.t.Fatalf("installed %v, replaced %v, want %v, err %v", installed, m.replaced(), wantInstalled, err)
	}
	return readRecord(m.dir)
}

func (m *machine) stream() *busy.Marker {
	m.t.Helper()
	marker, err := busy.Open(m.role)
	if err != nil {
		m.t.Fatal(err)
	}
	m.t.Cleanup(func() { _ = marker.Close() })
	if !marker.Enter() {
		m.t.Fatal("the stream was refused")
	}
	return marker
}

func TestUpdateWaitsForTheEndOfTheStreams(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1", "v0.1.0")
	stream := m.stream()
	began := m.clock
	r := m.mustPass(false)
	if r.Available != "v0.1.1" || r.WaitingSince == nil || !r.WaitingSince.Equal(began) || m.clock.Sub(began) < waitForEnd {
		t.Fatalf("got %+v after %v", r, m.clock.Sub(began))
	}
	// The next pass goes on waiting, and the stream ends during it.
	waits := 0
	m.pauses = func() {
		if waits++; waits == 3 {
			stream.Leave()
		}
	}
	if r = m.mustPass(true); waits != 3 || r.Available != "" || r.WaitingSince != nil || r.Installed != "v0.1.1" {
		t.Fatalf("got %+v after %d looks", r, waits)
	}
}

// A stream that begins during the download is not cut either.
func TestUpdateLooksAgainAfterTheDownload(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	var begin sync.Once
	m.updater.client.Progress = func(int64, int64) { begin.Do(func() { m.stream() }) }
	if r := m.mustPass(false); r.WaitingSince == nil {
		t.Fatalf("got %+v", r)
	}
}

func TestSwitchedOffInstallsNothing(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	off := filepath.Join(m.dir, offName)
	if err := errors.Join(os.MkdirAll(m.dir, 0o755), os.WriteFile(off, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	if r := m.mustPass(false); r.Available != "v0.1.1" || r.WaitingSince != nil {
		t.Fatalf("got %+v, want the release to be known", r)
	}
	// A person switches them off while the installation waits.
	if err := os.Remove(off); err != nil {
		t.Fatal(err)
	}
	m.stream()
	m.pauses = func() { _ = os.WriteFile(off, nil, 0o644) }
	began := m.clock
	if r := m.mustPass(false); r.WaitingSince != nil || m.clock.Sub(began) > time.Minute {
		t.Fatalf("got %+v after %v", r, m.clock.Sub(began))
	}
}

func TestOnlyNewerStableReleasesAreTaken(t *testing.T) {
	signer := releasetest.NewSigner(t)
	for _, tags := range [][]string{{"v0.2.0-rc.1", "v0.1.0"}, {"v0.0.9"}, {"v0.1.0"}} {
		m := newMachine(t, signer, signer, tags...)
		// Whatever the record says, the release source decides.
		if err := writeRecord(m.dir, m.mode, Record{Installed: "v0.1.0", Available: tags[0], NextCheck: m.clock.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if r := m.mustPass(false); r.Available != "" {
			t.Errorf("%v: got %+v", tags, r)
		}
	}
}

func TestNoDowngrade(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1", "v0.1.0")
	m.updater.client.CurrentVersion = "v0.2.0"
	if err := writeRecord(m.dir, m.mode, Record{Installed: "v0.2.0", Available: "v0.1.1", NextCheck: m.clock.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if r := m.mustPass(false); r.Available != "" {
		t.Fatalf("got %+v", r)
	}
}

func TestReleaseOfAnotherKeyIsRefused(t *testing.T) {
	m := newMachine(t, releasetest.NewSigner(t), releasetest.NewSigner(t), "v0.1.1")
	installed, err := m.pass(t.Context())
	r := readRecord(m.dir)
	if installed || err == nil || m.replaced() || !strings.Contains(r.Problem, "not trusted") || !r.NextInstall.After(m.clock) {
		t.Fatalf("installed %v, err %v, record %+v", installed, err, r)
	}
	// The next pass does not load it again.
	if again := m.mustPass(false); again.Problem != r.Problem {
		t.Fatalf("got %+v", again)
	}
}

// What a service without rights writes to its folder must never decide what is installed.
func TestFolderOfTheServiceDecidesNothing(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.0")
	for name, text := range map[string]string{recordName: `{"installed":"v0.1.0","available":"v9.9.9"}`, offName: "", "streams.lock": "v9.9.9"} {
		if err := os.WriteFile(filepath.Join(m.role, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if r := m.mustPass(false); r.Available != "" || r.Problem != "" {
		t.Fatalf("got %+v", r)
	}
	left, err := os.ReadDir(m.role)
	if err != nil || len(left) != 3 {
		t.Fatalf("the update changed the folder of the service: %v, err %v", left, err)
	}
}

func TestLooksOnlyWhenItIsTime(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.0")
	first := m.mustPass(false)
	if d := first.NextCheck.Sub(m.clock); d < checkEvery || d >= checkEvery+checkSpread {
		t.Fatalf("the next look is in %v", d)
	}
	m.clock = first.NextCheck.Add(-time.Second)
	if r := m.mustPass(false); !r.NextCheck.Equal(first.NextCheck) {
		t.Fatal("it looked too early")
	}
	m.clock = first.NextCheck.Add(time.Second)
	if r := m.mustPass(false); !r.NextCheck.After(first.NextCheck) {
		t.Fatal("it did not look in time")
	}
}

func TestOnlyTellsWhereItCannotRestart(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	m.install = false
	if r := m.mustPass(false); r.Available != "v0.1.1" {
		t.Fatalf("got %+v", r)
	}
}

// The client of the signed-in user ends its work for the new program, and no stream begins in between.
func TestRoleGoesOnAsTheNewProgram(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	m.restarts = true
	marker, err := busy.Open(m.role)
	if err != nil {
		t.Fatal(err)
	}
	defer marker.Close()
	again := false
	err = m.beside(t.Context(), func(ctx context.Context) error { <-ctx.Done(); return nil }, func() error {
		again = true
		if marker.Enter() {
			t.Error("a stream began before the restart")
		}
		return nil
	})
	if err != nil || !again || !m.replaced() {
		t.Fatalf("again %v, replaced %v, err %v", again, m.replaced(), err)
	}
	m.held()
}

func TestRoleEndsWithoutAnUpdate(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.0")
	m.pause = pause
	want := errors.New("broken")
	err := m.beside(t.Context(), func(context.Context) error { return want }, func() error { return errors.New("restarted") })
	if !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
}

func TestJobRunsOnlyForTheSystemProgram(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	err := RunJob(t.Context(), Host{Executable: m.exe, Version: "v0.1.0"}, io.Discard)
	if err == nil || m.replaced() {
		t.Fatalf("the job updated the program of a user, err %v", err)
	}
}

func TestSwitch(t *testing.T) {
	signer := releasetest.NewSigner(t)
	u := newMachine(t, signer, signer, "v0.1.1").updater
	for _, on := range []bool{false, false, true, true} {
		if err := u.SetAuto(on); err != nil {
			t.Fatal(err)
		}
		if a, err := u.Auto(); err != nil || a.On != on || a.Mode != state.ModeUser {
			t.Fatalf("got %+v, err %v, want on %v", a, err, on)
		}
	}
}

// An installation by hand leaves no message about a release that is installed.
func TestInstallByHandForgetsTheRecord(t *testing.T) {
	signer := releasetest.NewSigner(t)
	m := newMachine(t, signer, signer, "v0.1.1")
	dir, err := state.UpdatesDir(state.ModeUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeRecord(dir, state.ModeUser, Record{Available: "v0.1.1"}); err != nil {
		t.Fatal(err)
	}
	target, err := m.updater.Find(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.updater.Install(t.Context(), target, io.Discard); err != nil {
		t.Fatal(err)
	}
	if a, err := m.updater.Auto(); err != nil || a.Available != "" {
		t.Fatalf("got %+v, err %v", a, err)
	}
}
