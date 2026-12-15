package service

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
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
	// Access says whether the person who asks may manage the role over its local channel.
	Access Access
	// Connection is the connection of a client that runs and answers the person who asks.
	Connection *client.Status
	// Server says how a server is reached.
	Server *server.Config
}

// Access is empty where no channel answers: for a role without one and for a service that does not run.
type Access string

const (
	Manage Access = "manage"
	Denied Access = "denied"
)

// Status lists the roles of this machine: those with a state and those with a service.
func Status(ctx context.Context) ([]RoleInfo, error) { return thisHost().status(ctx) }

func (h host) status(ctx context.Context) ([]RoleInfo, error) {
	infos, err := state.Status(ctx)
	if err != nil {
		return nil, err
	}
	var out []RoleInfo
	defer func() {
		for i := range out {
			out[i].addConfig()
		}
	}()
	for _, role := range roles {
		hasSystem := false
		for _, i := range infos {
			if i.Role != role {
				continue
			}
			r := RoleInfo{Info: i}
			if i.Mode == state.ModeSystem {
				hasSystem, r.Service = true, h.condition(ctx, role)
				h.askClient(ctx, &r)
			} else if role == state.RoleClient {
				askUserClient(ctx, &r)
			}
			out = append(out, r)
		}
		if hasSystem {
			continue
		}
		if c := h.condition(ctx, role); c != NotInstalled {
			r := RoleInfo{Info: state.Info{Role: role, Mode: state.ModeSystem}, Service: c}
			h.askClient(ctx, &r)
			out = append(out, r)
		}
	}
	return out, nil
}

func (r *RoleInfo) addConfig() {
	if r.Role != state.RoleServer {
		return
	}
	config, err := server.LoadConfig(r.Mode)
	if err != nil {
		r.Err = errors.Join(r.Err, err)
		return
	}
	r.Server = &config
}

// askClient completes r with the answer of the running client service, which alone reads its state for everyone who
// may manage it.
func (h host) askClient(ctx context.Context, r *RoleInfo) {
	if r.Role != state.RoleClient || r.Service != Running {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var got control.Status
	err := control.Call(ctx, control.DialService(h.endpoint), control.OpStatus, nil, &got)
	var refused *core.Error
	switch {
	case err == nil:
		r.Access, r.Format, r.Err, r.Connection = Manage, got.Format, nil, &got.Connection
	case errors.As(err, &refused) && refused.Code == output.CodePermission:
		r.Access, r.Err = Denied, err
	default:
		r.Err = err
	}
}

// askUserClient completes r with the answer of the client that runs for the signed-in user. Without an answer it
// does not run, and r stays as its state says.
func askUserClient(ctx context.Context, r *RoleInfo) {
	e, err := control.UserEndpoint()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var got control.Status
	if control.Call(ctx, control.DialUser(e), control.OpStatus, nil, &got) == nil {
		r.Access, r.Connection = Manage, &got.Connection
	}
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
