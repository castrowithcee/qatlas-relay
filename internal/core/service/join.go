package service

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/ports"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/transitions"
	"github.com/castrowithcee/qatlas-relay/internal/version"
)

var errNoRelay = &core.Error{Code: output.CodeInvalidRequest, Message: "this machine belongs to no relay",
	NextStep: "Join one with the command of an invitation."}

// membership is the connection of the running client to its relay, which a join starts or replaces.
type membership struct {
	ctx     context.Context // of the role
	store   *state.Store
	streams mux.Gate // counts the streams to services
	ports   *ports.Host

	joining sync.Mutex // one join at a time

	mu     sync.Mutex
	client *client.Client // nil while the machine belongs to no relay
	end    func()         // stops client and waits for its end
}

func (m *membership) current() *client.Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.client
}

func (m *membership) status() client.Status {
	if c := m.current(); c != nil {
		return c.Status()
	}
	return client.Status{Phase: client.Unset}
}

// start runs the client for the relay in the store, if there is one.
func (m *membership) start() error {
	key, err := client.MachineKey(m.ctx, m.store)
	if err != nil {
		return err
	}
	relay, ok, err := client.LoadRelay(m.ctx, m.store)
	if err != nil || !ok {
		return err
	}
	c := client.New(relay, key, version.Version)
	c.Gate = m.streams
	c.Names = func(ctx context.Context) ([]string, error) { return shares.Names(ctx, m.store) }
	c.Store = m.store
	c.Streams = (&shares.Host{Store: m.store, Local: e2e.Local{Key: key, Release: version.Version}, Proof: c.Proof, Allow: c.Allow}).Serve
	ctx, cancel := context.WithCancel(m.ctx)
	done := make(chan struct{})
	go func() { defer close(done); c.Run(ctx) }()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.client, m.end = c, func() { cancel(); <-done }
	return nil
}

func (m *membership) stop() {
	m.mu.Lock()
	end := m.end
	m.client, m.end = nil, nil
	m.mu.Unlock()
	if end != nil {
		end()
	}
}

// join redeems an invitation. A client that is connected keeps its connection: it belongs to a relay already.
func (m *membership) join(ctx context.Context, r control.JoinRequest) (client.Joined, error) {
	invite, err := client.ParseInvitation(r.Invitation)
	if err != nil {
		return client.Joined{}, err
	}
	m.joining.Lock()
	defer m.joining.Unlock()
	if s := m.status(); s.Phase == client.Connected {
		relay, _, err := client.LoadRelay(ctx, m.store)
		if err == nil && relay.ServerKey != invite.ServerKey {
			err = client.BelongsTo(relay)
		}
		return client.Joined{Address: s.Address, Code: s.Code, Unconfirmed: s.Unconfirmed}, err
	}
	m.stop()
	joined, err := client.Join(ctx, m.store, invite, r.Name, version.Version)
	return joined, errors.Join(err, m.start())
}

// Joined is what came of a join.
type Joined struct {
	client.Joined
	// Idle says why the client does not run, and is nil for one that does.
	Idle error
}

// Join makes this machine a client of the relay that the invitation is from. A client that runs does it itself and
// connects at once. Without one it prepares the state and then sets the client up, which is possible for the signed-in
// user alone.
func Join(ctx context.Context, mode state.Mode, r control.JoinRequest) (Joined, error) {
	return thisHost().join(ctx, mode, r)
}

func (h host) join(ctx context.Context, mode state.Mode, r control.JoinRequest) (Joined, error) {
	invite, err := client.ParseInvitation(r.Invitation)
	if err != nil {
		return Joined{}, err
	}
	if r.Name, err = client.MachineName(r.Name); err != nil {
		return Joined{}, err
	}
	dial := h.dial(state.RoleClient, mode)
	var silent *core.Error
	err = control.Call(ctx, dial, control.OpStatus, nil, new(control.Status))
	if mode != state.ModeUser || !errors.As(err, &silent) || silent.Code != output.CodeUnreachable {
		if err != nil {
			return Joined{}, err
		}
		joined, err := control.Join(ctx, dial, r)
		return Joined{Joined: joined}, err
	}
	joined, err := joinStopped(ctx, mode, invite, r.Name)
	if err != nil {
		return Joined{}, err
	}
	_, idle := h.installForUser(ctx)
	return Joined{Joined: joined, Idle: idle}, nil
}

// joinStopped joins in the place of a client that does not run.
func joinStopped(ctx context.Context, mode state.Mode, invite protocol.Invite, name string) (client.Joined, error) {
	dir, err := state.Dir(state.RoleClient, mode)
	if err != nil {
		return client.Joined{}, err
	}
	if err := transitions.Run(ctx, dir, io.Discard); err != nil {
		return client.Joined{}, err
	}
	store, err := state.Open(state.RoleClient, mode)
	if err != nil {
		return client.Joined{}, err
	}
	joined, err := client.Join(ctx, store, invite, name, version.Version)
	return joined, errors.Join(err, store.Close())
}

// waitForRequests is how long WaitingRequests waits for the client that just joined to connect.
const waitForRequests = 10 * time.Second

// WaitingRequests returns the open access requests that ask the person of this machine, for after a join. It waits until
// the client is connected, and fails if that takes too long. It does not wait where nothing can arrive: the client does
// not run, or the machine still waits to be confirmed.
func WaitingRequests(ctx context.Context, mode state.Mode, joined Joined) ([]client.AccessRequest, error) {
	if joined.Idle != nil || joined.Unconfirmed {
		return nil, nil
	}
	return thisHost().waitingRequests(ctx, mode)
}

func (h host) waitingRequests(ctx context.Context, mode state.Mode) ([]client.AccessRequest, error) {
	ctx, cancel := context.WithTimeout(ctx, waitForRequests)
	defer cancel()
	dial := h.dial(state.RoleClient, mode)
	for {
		var s control.Status
		err := control.Call(ctx, dial, control.OpStatus, nil, &s)
		if err == nil && s.Connection.Phase == client.Connected {
			// A connected client has everything that the server knew when it connected.
			all, err := control.AccessRequests(ctx, dial)
			if e, ok := errors.AsType[*core.Error](err); ok && e.Message == client.ErrServerNeedsUpdate.Message {
				return nil, nil // such a server has no requests
			}
			return slices.DeleteFunc(all, func(r client.AccessRequest) bool { return !r.Incoming || r.State != "open" }), err
		}
		select {
		case <-ctx.Done():
			return nil, errors.Join(err, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
