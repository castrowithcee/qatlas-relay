package proxy

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// Stopped is a proxy that qrelay stopped because something else took port 443, with what is needed to start it again
// as it was.
type Stopped struct {
	Kind Kind `json:"kind"`
	// Unit is the service of systemd, and Enabled says that it starts with the machine.
	Unit    string `json:"unit,omitempty"`
	Enabled bool   `json:"enabled,omitempty"`
	// Container is the name of the Docker container, and Restart its restart policy.
	Container string `json:"container,omitempty"`
	Restart   string `json:"restart,omitempty"`
}

// String names the proxy for people.
func (s Stopped) String() string {
	return Proxy{Kind: s.Kind, Container: s.Container}.String()
}

var systemUnit = regexp.MustCompile(`(?m)/system\.slice/([A-Za-z0-9@._-]+\.service)$`)

// Stoppable works out how to stop a proxy and changes nothing.
func (h Host) Stoppable(ctx context.Context, p Proxy) (Stopped, error) {
	if p.Container != "" {
		return Stopped{Kind: p.Kind, Container: p.Container, Restart: p.restart}, nil
	}
	m := systemUnit.FindStringSubmatch(p.process.Cgroup)
	if m == nil {
		return Stopped{}, &core.Error{Code: output.CodeInvalidRequest, Message: p.String() + " holds port 443 and is no service of systemd",
			NextStep: "Stop it yourself, then repeat the command."}
	}
	// It fails for every answer other than enabled.
	out, _ := h.Run(ctx, Command{Argv: []string{"systemctl", "is-enabled", m[1]}})
	return Stopped{Kind: p.Kind, Unit: m[1], Enabled: strings.TrimSpace(out) == "enabled"}, nil
}

// Stop stops a proxy, also for the next start of the machine. After an error it runs as before.
func (h Host) Stop(ctx context.Context, s Stopped) error {
	var err error
	switch {
	case s.Container != "":
		if err = h.do(ctx, "docker", "update", "--restart=no", s.Container); err == nil {
			err = h.do(ctx, "docker", "stop", s.Container)
		}
	case s.Enabled:
		err = h.do(ctx, "systemctl", "disable", "--quiet", "--now", s.Unit)
	default:
		err = h.do(ctx, "systemctl", "stop", s.Unit)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("stop %s: %w", s, err), h.Start(context.WithoutCancel(ctx), s))
	}
	return nil
}

// Start starts a stopped proxy again.
func (h Host) Start(ctx context.Context, s Stopped) error {
	if s.Unit != "" {
		// Switching back and forth must not reach the limit of systemd for starts in a short time.
		_ = h.do(ctx, "systemctl", "reset-failed", s.Unit)
	}
	var err error
	switch {
	case s.Container != "":
		if err = h.do(ctx, "docker", "update", "--restart="+s.Restart, s.Container); err == nil {
			err = h.do(ctx, "docker", "start", s.Container)
		}
	case s.Enabled:
		err = h.do(ctx, "systemctl", "enable", "--quiet", "--now", s.Unit)
	default:
		err = h.do(ctx, "systemctl", "start", s.Unit)
	}
	if err != nil {
		return fmt.Errorf("start %s: %w", s, err)
	}
	return nil
}

// Owners names the programs that hold a port and will not give it up.
func (h Host) Owners(ctx context.Context, port string) []string {
	var names []string
	for _, o := range h.holders(ctx, port) {
		if !slices.Contains(names, o.name) {
			names = append(names, o.name)
		}
	}
	return names
}
