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
	Service Condition
	// Start says what starts the role. It is empty for a service that is not installed and where the system does not tell.
	Start Start
	// Access says whether the person who asks may manage the role over its local channel.
	Access Access
	// Lingers says for the client of the signed-in user that the services of that user start at boot.
	Lingers bool
	// Connection is the connection of a client that runs and answers the person who asks.
	Connection *client.Status
	// Server says how a server is reached.
	Server *server.Config
	// History is the history of a server that runs and answers the person who asks.
	History *server.HistoryState
}

// Start is what starts a role.
type Start string

const (
	AtBoot   Start = "boot"
	AtSignIn Start = "sign-in"
	ByHand   Start = "manual"
)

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
		hasSystem, hasUser := false, false
		for _, i := range infos {
			if i.Role != role {
				continue
			}
			r := RoleInfo{Info: i}
			if i.Mode == state.ModeSystem {
				hasSystem, r.Service = true, m.condition(ctx, role)
				h.askService(ctx, &r)
			} else {
				hasUser = true
				askUserRole(ctx, &r)
				h.askUserManager(ctx, &r)
			}
			out = append(out, r)
		}
		if role == state.RoleClient && !hasUser {
			// The client that was set up but never came up has no state.
			r := RoleInfo{Info: state.Info{Role: role, Mode: state.ModeUser}}
			if h.askUserManager(ctx, &r); r.Start == AtSignIn || r.Start == AtBoot {
				out = append(out, r)
			}
		}
		if hasSystem {
			continue
		}
		if c := m.condition(ctx, role); c != NotInstalled {
			r := RoleInfo{Info: state.Info{Role: role, Mode: state.ModeSystem}, Service: c}
			h.askService(ctx, &r)
			out = append(out, r)
		}
	}
	return out, nil
}

// answered notes that the running role lets the person who asks manage it.
func (r *RoleInfo) answered(s control.Status) {
	r.Access = Manage
	if r.Role == state.RoleClient {
		r.Connection = &s.Connection
	}
	r.History = s.History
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

// askService completes r with the answer of the running service, which alone reads its state for everyone who
// may manage it.
func (h host) askService(ctx context.Context, r *RoleInfo) {
	if r.Service != NotInstalled {
		r.Start = AtBoot
	}
	if r.Service != Running {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var got control.Status
	err := control.Call(ctx, control.DialService(r.Role, h.endpoint(r.Role)), control.OpStatus, nil, &got)
	var refused *core.Error
	switch {
	case err == nil:
		r.Format, r.Err = got.Format, nil
		r.answered(got)
	case errors.As(err, &refused) && refused.Code == output.CodePermission:
		r.Access, r.Err = Denied, err
	default:
		r.Err = err
	}
}

// askUserRole completes r with the answer of the role that runs for the signed-in user. Without an answer it
// does not run, and r stays as its state says.
func askUserRole(ctx context.Context, r *RoleInfo) {
	e, err := control.UserEndpoint(r.Role)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var got control.Status
	if control.Call(ctx, control.DialUser(r.Role, e), control.OpStatus, nil, &got) == nil {
		r.answered(got)
	}
}
