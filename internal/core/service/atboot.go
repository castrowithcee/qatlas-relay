package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/userservice"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// Lingering makes systemd start the services of a user at boot and keep them after the last logout.

// AtBootSupported reports whether this system can start the client of a user when the machine boots.
func AtBootSupported() bool { return runtime.GOOS == "linux" }

// CheckAtBoot refuses a system on which the client of a user cannot start at boot. It reports whether lingering is on
// already, so that starting at boot changes nothing and needs no question.
func CheckAtBoot(ctx context.Context) (bool, error) { return thisHost().checkAtBoot(ctx) }

func (h host) checkAtBoot(ctx context.Context) (bool, error) {
	if h.goos != "linux" {
		return false, &core.Error{Code: output.CodeUsage, Message: "only under Linux can your own client start when the machine boots",
			NextStep: "Use a service of the system: qrelay service install client --mode system"}
	}
	m, err := h.user()
	if err != nil {
		return false, err
	}
	return lingers(ctx, m), nil
}

// StartAtBoot enables lingering, which applies to all services of the user, so ask first. Where the system leaves that
// to an administrator, it returns the command for one, and the client keeps starting at sign-in.
func StartAtBoot(ctx context.Context) (string, error) { return thisHost().startAtBoot(ctx) }

func (h host) startAtBoot(ctx context.Context) (string, error) {
	m, err := h.user()
	if err != nil {
		return "", err
	}
	err = m.EnableLinger(ctx)
	if refused, ok := errors.AsType[*userservice.LingerRefusedError](err); ok {
		return refused.Command, nil
	}
	if err != nil {
		return "", &core.Error{Code: output.CodeRuntime,
			Message:  fmt.Sprintf("the client is set up and starts when you sign in, but lingering could not be enabled: %v", err),
			NextStep: "See the state of your user with: loginctl show-user " + strconv.Itoa(os.Getuid())}
	}
	return "", nil
}

// DisableLingerCommand is the command that ends lingering, for a person whose client was removed, or empty while
// lingering is off.
func DisableLingerCommand(ctx context.Context) string {
	h := thisHost()
	m, err := h.user()
	if err != nil {
		return ""
	}
	return disableLinger(ctx, m)
}

func disableLinger(ctx context.Context, m userManager) string {
	if !lingers(ctx, m) {
		return ""
	}
	return "loginctl disable-linger " + strconv.Itoa(os.Getuid())
}

// lingers reports whether lingering is on. A state that cannot be read counts as off.
func lingers(ctx context.Context, m userManager) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	on, err := m.Linger(ctx)
	return err == nil && on
}
