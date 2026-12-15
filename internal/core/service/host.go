package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/localipc"
	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// host is the machine the package acts on; tests replace every part of it.
type host struct {
	root       string // prepended to every path, empty outside of tests
	run        func(ctx context.Context, name string, args ...string) (string, error)
	euid       func() int
	executable func() (string, error)
	lookup     func(name string) (*user.User, error)
	endpoint   localipc.ServiceEndpoint // channel of the client service
}

func thisHost() host {
	h := host{root: os.Getenv(state.RootEnv), run: runCommand, euid: os.Geteuid, executable: os.Executable,
		lookup: user.Lookup, endpoint: control.ServiceEndpoint()}
	if h.root != "" {
		h.endpoint.Dir = filepath.Join(h.root, h.endpoint.Dir)
	}
	return h
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := bytes.TrimSpace(stderr.Bytes()); len(msg) > 0 {
			err = fmt.Errorf("%w: %s", err, msg)
		}
		return "", fmt.Errorf("%s %s: %w", name, args[0], err)
	}
	return stdout.String(), nil
}

func (h host) systemctl(ctx context.Context, args ...string) error {
	_, err := h.run(ctx, "systemctl", args...)
	return err
}

// options make sysservice act on the same host.
func (h host) options() []sysservice.Option {
	return []sysservice.Option{sysservice.WithRoot(h.root), sysservice.WithRunner(h.systemctl)}
}

func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
