//go:build linux || darwin

package cli

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

func TestSharingAPowerfulSocketAsks(t *testing.T) {
	userHome(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- service.Run(ctx, state.RoleClient, state.ModeUser) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	testwait.Until(t, 20*time.Second, "the client to answer", func() bool {
		code, _, _ := run(t, "share", "list", "--mode", "user")
		return code == 0
	})
	dir, err := os.MkdirTemp("/tmp", "qs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "docker.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })

	// An agent is never asked, so the refusal of the client has to say why.
	code, out, errOut := run(t, "--agent", "share", "add", "docker", path)
	if code == 0 || !strings.Contains(out+errOut, "practically root") {
		t.Fatalf("code %d, output %q, stderr %q", code, out, errOut)
	}
	code, out, errOut = run(t, "share", "add", "docker", path, "--yes")
	if code != 0 || !strings.Contains(out, "shares docker: "+path) {
		t.Fatalf("code %d, output %q, stderr %q", code, out, errOut)
	}
}
