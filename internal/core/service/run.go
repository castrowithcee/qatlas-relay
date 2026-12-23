package service

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"

	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/core/transitions"
	"github.com/castrowithcee/qatlas-relay/internal/version"
)

// Run is the process of a role: it brings the state of the role to this release and opens it, the client also its
// local channel, tells a service manager that the role is ready and works until ctx ends or the service manager stops
// it.
func Run(ctx context.Context, role state.Role, mode state.Mode) error {
	work := func(ctx context.Context) error { return thisHost().serve(ctx, role, mode) }
	if mode == state.ModeSystem {
		return underManager(ctx, work)
	}
	leaveConsole()
	return work(ctx)
}

func (h host) serve(ctx context.Context, role state.Role, mode state.Mode) (err error) {
	dir, err := state.Dir(role, mode)
	if err != nil {
		return err
	}
	if role == state.RoleClient && mode == state.ModeUser {
		if err := h.keptState(ctx, mode); err != nil {
			return err
		}
	}
	if err := transitions.Run(ctx, dir, os.Stderr); err != nil {
		return err
	}
	store, err := state.Open(role, mode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	streams, err := busy.Open(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, streams.Close()) }()
	l, err := h.listen(role, mode)
	if err != nil {
		return err
	}
	if role == state.RoleServer {
		return serveRelay(ctx, store, mode, l, streams)
	}
	return h.serveClient(ctx, store, mode, l, streams)
}

// listen opens the local channel of a role.
func (h host) listen(role state.Role, mode state.Mode) (net.Listener, error) {
	if mode == state.ModeSystem {
		return control.Listen(h.endpoint(role))
	}
	e, err := control.UserEndpoint(role)
	if err != nil {
		return nil, err
	}
	return e.Listen()
}

// serveRelay works as the server whose state is in store and answers on local.
func serveRelay(ctx context.Context, store *state.Store, mode state.Mode, local net.Listener, streams mux.Gate) error {
	defer local.Close()
	settings, err := server.LoadSettings(ctx, store, mode)
	if err != nil {
		return err
	}
	l, err := listenRelay(ctx, settings.Config)
	if err != nil {
		return err
	}
	var certificates *tls.Config
	if settings.Direct {
		dir, err := state.Dir(state.RoleServer, mode)
		if err != nil {
			return errors.Join(err, l.Close())
		}
		certificates = server.Certificates(settings.Domain, dir)
	}
	s := server.New(settings, store, version.Version)
	s.Gate, s.Local = streams, mode == state.ModeUser
	if err := notify("READY=1"); err != nil {
		return errors.Join(err, l.Close())
	}
	defer announceStop(ctx)()
	ctx, cancel := context.WithCancel(ctx)
	answered := make(chan error, 1)
	go func() {
		defer cancel() // a server that nobody can manage starts again
		answered <- control.Serve(ctx, local, serverHandlers(store, s))
	}()
	err = s.Serve(ctx, l, certificates)
	cancel()
	return errors.Join(err, <-answered)
}

// serverHandlers answer the requests to manage the server s.
func serverHandlers(store *state.Store, s *server.Server) control.Handlers {
	return control.Handlers{
		control.OpStatus: func(ctx context.Context, _ json.RawMessage) (any, error) {
			format, err := store.Format(ctx)
			history := s.HistoryState()
			return control.Status{Format: format, History: &history}, err
		},
		control.OpExport:     taking(s.Export),
		control.OpHistory:    taking(s.History),
		control.OpSetHistory: taking(s.SetHistory),
		control.OpDeleteHistory: func(ctx context.Context, _ json.RawMessage) (any, error) {
			return s.DeleteHistory(ctx)
		},
		control.OpLive:        func(context.Context, json.RawMessage) (any, error) { return s.Live(), nil },
		control.OpMembers:     func(ctx context.Context, _ json.RawMessage) (any, error) { return s.Members(ctx) },
		control.OpInvitations: func(ctx context.Context, _ json.RawMessage) (any, error) { return s.Invitations(ctx) },
		control.OpInvite:      taking(s.Invite),
		control.OpWithdraw: taking(func(ctx context.Context, id int64) (any, error) {
			return nil, s.Withdraw(ctx, id)
		}),
		control.OpRemove:    taking(s.Remove),
		control.OpLimits:    func(ctx context.Context, _ json.RawMessage) (any, error) { return s.DefaultLimits(ctx) },
		control.OpSetLimits: taking(s.SetLimits),
		control.OpOperator: taking(func(ctx context.Context, person string) (any, error) {
			return nil, s.SetOperator(ctx, person)
		}),
		control.OpGroups:      func(ctx context.Context, _ json.RawMessage) (any, error) { return s.Groups(ctx) },
		control.OpAddGroup:    taking(s.AddGroup),
		control.OpChangeGroup: taking(s.ChangeGroup),
		control.OpRemoveGroup: taking(func(ctx context.Context, name string) (any, error) {
			return nil, s.RemoveGroup(ctx, name)
		}),
		control.OpRights: func(ctx context.Context, _ json.RawMessage) (any, error) { return s.Rights(ctx) },
		control.OpRevokeRight: taking(func(ctx context.Context, id string) (any, error) {
			return nil, s.EndRight(ctx, id)
		}),
	}
}

// taking makes a handler of a function with one argument.
func taking[A, R any](do func(context.Context, A) (R, error)) func(context.Context, json.RawMessage) (any, error) {
	return func(ctx context.Context, arguments json.RawMessage) (any, error) {
		var a A
		if err := json.Unmarshal(arguments, &a); err != nil {
			return nil, err
		}
		return do(ctx, a)
	}
}

// serveClient works as the client whose state is in store and answers on l.
func (h host) serveClient(ctx context.Context, store *state.Store, mode state.Mode, l net.Listener, streams mux.Gate) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := &membership{ctx: ctx, store: store, streams: streams}
	defer m.stop()
	var err error
	if m.ports, err = h.portHost(store, mode, m); err == nil {
		defer m.ports.Stop()
		err = errors.Join(m.start(), m.ports.Sync(ctx))
	}
	if err == nil {
		err = notify("READY=1")
	}
	if err != nil {
		return errors.Join(err, l.Close())
	}
	defer announceStop(ctx)()
	handlers := clientHandlers(store, m)
	h.handlePorts(handlers, m.ports, true)
	if mode != state.ModeSystem {
		refuseLocalUsers(handlers)
		return control.Serve(ctx, l, handlers)
	}
	h.handleLocalUsers(handlers, m)
	users, err := h.listenUsers()
	if err != nil {
		// Those who manage the client can do without.
		_, _ = fmt.Fprintln(os.Stderr, "qrelay: no connections for other users:", err)
		return control.Serve(ctx, l, handlers)
	}
	served := make(chan error, 1)
	go func() {
		defer cancel() // a client with half its channels starts again
		served <- control.Serve(ctx, users, h.usersHandlers(m))
	}()
	err = control.Serve(ctx, l, handlers)
	cancel()
	return errors.Join(err, <-served)
}

// clientHandlers answer the requests to manage the client whose state is in store.
func clientHandlers(store *state.Store, m *membership) control.Handlers {
	changing := func(change func(context.Context, *state.Store, shares.Share) (shares.Share, error)) func(context.Context, json.RawMessage) (any, error) {
		return taking(func(ctx context.Context, s shares.Share) (shares.Share, error) {
			s, err := change(ctx, store, s)
			if c := m.current(); err == nil && c != nil {
				c.NamesChanged()
			}
			return s, err
		})
	}
	deciding := func(decide func(*client.Client, context.Context, string) error) func(context.Context, json.RawMessage) (any, error) {
		return asking(m, func(c *client.Client, ctx context.Context, what string) (any, error) {
			return nil, decide(c, ctx, what)
		})
	}
	handlers := control.Handlers{
		control.OpStatus: func(ctx context.Context, _ json.RawMessage) (any, error) {
			format, err := store.Format(ctx)
			return control.Status{Format: format, Connection: m.status()}, err
		},
		control.OpShares:      func(ctx context.Context, _ json.RawMessage) (any, error) { return shares.List(ctx, store) },
		control.OpAddShare:    changing(shares.Add),
		control.OpChangeShare: changing(shares.Change),
		control.OpRemoveShare: changing(shares.Remove),
		control.OpJoin:        taking(m.join),
		control.OpLeave:       taking(m.leave),
		control.OpConfirm:     deciding((*client.Client).Confirm),
		control.OpReject:      deciding((*client.Client).Reject),
		control.OpRights: func(ctx context.Context, _ json.RawMessage) (any, error) {
			if c := m.current(); c != nil {
				return c.Rights(ctx)
			}
			return client.Rights{Given: []client.Right{}, Received: []client.Right{}, People: []client.Person{}, Groups: []client.Group{}}, nil
		},
		control.OpGiveRight:   asking(m, (*client.Client).Give),
		control.OpRevokeRight: deciding((*client.Client).Revoke),
		control.OpCompared:    asking(m, (*client.Client).Compared),
		control.OpConnect:     asking(m, (*client.Client).Connect),
		control.OpCheck:       asking(m, (*client.Client).Check),
		control.OpCheckShares: taking(func(ctx context.Context, name string) ([]shares.Health, error) {
			return shares.Probe(ctx, store, name)
		}),
	}
	addAccessHandlers(handlers, m)
	return handlers
}

// asking makes a handler of a request to the client of a relay.
func asking[A, R any](m *membership, do func(*client.Client, context.Context, A) (R, error)) func(context.Context, json.RawMessage) (any, error) {
	return taking(func(ctx context.Context, a A) (R, error) {
		if c := m.current(); c != nil {
			return do(c, ctx, a)
		}
		var none R
		return none, errNoRelay
	})
}

// announceStop tells the service manager as soon as ctx ends that the role is stopping. The function it returns waits
// for a message on its way, so that none is sent after the role ended.
func announceStop(ctx context.Context) func() {
	sent := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(sent)
		_ = notify("STOPPING=1")
	})
	return func() {
		if !stop() {
			<-sent
		}
	}
}

// notify sends a message to the service manager that started this process, if one did.
func notify(message string) error {
	path := os.Getenv("NOTIFY_SOCKET")
	if path == "" {
		return nil
	}
	conn, err := net.Dial("unixgram", path)
	if err != nil {
		return err
	}
	_, err = conn.Write([]byte(message))
	return errors.Join(err, conn.Close())
}
