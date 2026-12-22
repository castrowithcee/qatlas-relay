//go:build linux || darwin

package shares

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// shortDir is a folder whose paths are short enough for a socket, also under macOS.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "qs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// answering listens on a socket at path and sends back what it gets.
func answering(t *testing.T, path string) string {
	t.Helper()
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	return path
}

func TestASocketIsShared(t *testing.T) {
	x := newTarget(t)
	x.share("echo", answering(t, filepath.Join(shortDir(t), "s")))
	conn := x.open("echo")
	defer conn.Close()
	if _, err := io.WriteString(conn, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(conn); err != nil || string(got) != "hello" {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestSocketsThatAreRefused(t *testing.T) {
	ctx, store, dir := t.Context(), newStore(t), shortDir(t)
	add := func(target string) error {
		_, err := Add(ctx, store, Share{Name: "s", Target: target})
		return err
	}
	wantInvalid(t, add("./s"), NotAbsolute)
	wantInvalid(t, add(filepath.Join(dir, "none")), Missing)
	wantInvalid(t, add(dir), NotSocket)
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wantInvalid(t, add(file), NotSocket)

	stale := filepath.Join(dir, "stale")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: stale, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	wantInvalid(t, add(stale), Unanswered)

	// root opens every socket.
	if os.Getuid() != 0 {
		closed := answering(t, filepath.Join(dir, "closed"))
		if err := os.Chmod(closed, 0); err != nil {
			t.Fatal(err)
		}
		wantInvalid(t, add(closed), Denied)
	}
	if list, err := List(ctx, store); err != nil || len(list) != 0 {
		t.Fatalf("shared %v, err %v", list, err)
	}
}

// Without a second user, the remembered one is changed instead of the socket.
func TestASocketOfAnotherUserIsNotConnected(t *testing.T) {
	x := newTarget(t)
	path := answering(t, filepath.Join(shortDir(t), "s"))
	x.share("echo", path)
	if _, err := x.host.Store.SQL().Exec("UPDATE shares SET owner = owner + 1"); err != nil {
		t.Fatal(err)
	}
	x.wantRefused("echo", protocol.CodeUnreachable)
	found, _, err := find(t.Context(), x.host.Store, "echo")
	if err != nil {
		t.Fatal(err)
	}
	_, err = dial(t.Context(), found)
	wantInvalid(t, err, OtherOwner)
	// The owner learns the exact reason, the others get the same answer as for a service that is down.
	list, err := Probe(t.Context(), x.host.Store, "echo")
	if err != nil || len(list) != 1 || list[0].Reason != OtherOwner {
		t.Errorf("got %+v, err %v", list, err)
	}
	if code := x.checked("echo"); code != protocol.CodeUnreachable {
		t.Errorf("got %v", code)
	}

	// Changing the share remembers the owner again.
	if _, err := Change(t.Context(), x.host.Store, Share{Name: "echo", Target: path}); err != nil {
		t.Fatal(err)
	}
	conn := x.open("echo")
	defer conn.Close()
	if _, err := io.WriteString(conn, "again"); err != nil {
		t.Fatal(err)
	}
	if err := conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(conn); err != nil || string(got) != "again" {
		t.Fatalf("got %q, err %v", got, err)
	}
}

func TestTheOtherEndOfASocket(t *testing.T) {
	conn, err := net.Dial("unix", answering(t, filepath.Join(shortDir(t), "s")))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	uid, err := peerUID(conn.(*net.UnixConn))
	if err != nil || int(uid) != os.Getuid() {
		t.Fatalf("got %d, err %v", uid, err)
	}
	if !trusted(5, 5) || !trusted(0, 5) || trusted(6, 5) {
		t.Error("the owner and root alone may answer")
	}
}

// powerfulSocketIn answers on a socket with the name of Docker's in a folder of dir.
func powerfulSocketIn(t *testing.T, dir string) string {
	t.Helper()
	sub := filepath.Join(dir, "d")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	return answering(t, filepath.Join(sub, "docker.sock"))
}

func link(t *testing.T, to, name string) string {
	t.Helper()
	if err := os.Symlink(to, name); err != nil {
		t.Fatal(err)
	}
	return name
}

func wantPowerful(t *testing.T, err error) {
	t.Helper()
	var i *Invalid
	if !errors.As(err, &i) || i.Reason != Powerful || i.err.Code != output.CodeConfirmationRequired {
		t.Errorf("want the refusal of a powerful socket, got %v", err)
	}
}

func TestPowerfulSocketsNeedConfirmation(t *testing.T) {
	ctx, store, dir := t.Context(), newStore(t), shortDir(t)
	docker := powerfulSocketIn(t, dir)
	innocent := link(t, docker, filepath.Join(dir, "innocent"))
	folder := link(t, filepath.Dir(docker), filepath.Join(dir, "l"))
	for _, target := range []string{docker, innocent, filepath.Join(folder, "docker.sock")} {
		_, err := Add(ctx, store, Share{Name: "s", Target: target})
		wantPowerful(t, err)
	}
	if _, err := Add(ctx, store, Share{Name: "s", Target: innocent, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	found, _, err := find(ctx, store, "s")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := dial(ctx, found)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
}

// A link that leads to a powerful socket only later does not inherit a confirmation that nobody gave.
func TestALinkMovedToAPowerfulSocket(t *testing.T) {
	ctx, store, dir := t.Context(), newStore(t), shortDir(t)
	moved := link(t, answering(t, filepath.Join(dir, "plain")), filepath.Join(dir, "moved"))
	if _, err := Add(ctx, store, Share{Name: "s", Target: moved, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	link(t, powerfulSocketIn(t, dir), moved)
	found, _, err := find(ctx, store, "s")
	if err != nil {
		t.Fatal(err)
	}
	_, err = dial(ctx, found)
	wantPowerful(t, err)
}
