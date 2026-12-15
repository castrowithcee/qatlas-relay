package service

import (
	"context"
	"errors"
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
	// Unknown means that the service is installed, but the system did not tell its state.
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
	m := h.manager()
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
				hasSystem, r.Service = true, m.condition(ctx, role)
				h.askClient(ctx, &r)
			} else if role == state.RoleClient {
				askUserClient(ctx, &r)
			}
			out = append(out, r)
		}
		if hasSystem {
			continue
		}
		if c := m.condition(ctx, role); c != NotInstalled {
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
	if r.Role != state.RoleClient || r.Service != Running || !h.hasChannel() {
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
