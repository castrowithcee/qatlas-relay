package service

import (
	"context"
	"runtime"
	"strings"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Condition is what a service does at the moment.
type Condition string

const (
	Running  Condition = "running"
	Starting Condition = "starting"
	Stopped  Condition = "stopped"
	Failed   Condition = "failed"
	// NotInstalled means that the state of the role exists, but no service.
	NotInstalled Condition = "not installed"
	// Unknown means that the service is installed, but systemd did not tell its state.
	Unknown Condition = "unknown"
)

// RoleInfo is a role of this machine with its service.
type RoleInfo struct {
	state.Info
	// Service is empty for a role that runs for the signed-in user.
	Service Condition
}

// Status lists the roles of this machine: those with a state and those with a service.
func Status(ctx context.Context) ([]RoleInfo, error) { return thisHost().status(ctx) }

func (h host) status(ctx context.Context) ([]RoleInfo, error) {
	infos, err := state.Status(ctx)
	if err != nil {
		return nil, err
	}
	var out []RoleInfo
	for _, role := range roles {
		hasSystem := false
		for _, i := range infos {
			if i.Role != role {
				continue
			}
			r := RoleInfo{Info: i}
			if i.Mode == state.ModeSystem {
				hasSystem, r.Service = true, h.condition(ctx, role)
			}
			out = append(out, r)
		}
		if hasSystem {
			continue
		}
		if c := h.condition(ctx, role); c != NotInstalled {
			out = append(out, RoleInfo{Info: state.Info{Role: role, Mode: state.ModeSystem}, Service: c})
		}
	}
	return out, nil
}

func (h host) installed(role state.Role) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	ok, err := exists(h.paths(role).Unit)
	return ok || err != nil
}

func (h host) condition(ctx context.Context, role state.Role) Condition {
	if !h.installed(role) {
		return NotInstalled
	}
	out, err := h.run(ctx, "systemctl", "show", "--property=ActiveState,SubState", Name(role))
	if err != nil {
		return Unknown
	}
	return conditionOf(out)
}

// conditionOf reads the properties that systemctl show prints, one "key=value" per line.
func conditionOf(show string) Condition {
	props := map[string]string{}
	for _, line := range strings.Split(show, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		props[key] = value
	}
	switch props["ActiveState"] {
	case "active":
		return Running
	case "activating", "reloading":
		// Between two attempts of a service that keeps failing.
		if strings.HasPrefix(props["SubState"], "auto-restart") {
			return Failed
		}
		return Starting
	case "failed":
		return Failed
	case "inactive", "deactivating":
		return Stopped
	}
	return Unknown
}
