package service

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync"

	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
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
	return work(ctx)
}

func (h host) serve(ctx context.Context, role state.Role, mode state.Mode) (err error) {
	dir, err := state.Dir(role, mode)
	if err != nil {
		return err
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
	if role == state.RoleServer {
		return serveRelay(ctx, store, mode, streams)
	}
	l, err := h.listen(mode)
	if err != nil {
		return err
	}
	return serveClient(ctx, store, l, streams)
}

// listen opens the local channel of the client, or returns nil where the service has none.
func (h host) listen(mode state.Mode) (net.Listener, error) {
	if mode == state.ModeSystem {
		if !h.hasChannel() {
			return nil, nil
		}
		return h.endpoint.Listen()
	}
	e, err := control.UserEndpoint()
	if err != nil {
		return nil, err
	}
	return e.Listen()
}

func serveRelay(ctx context.Context, store *state.Store, mode state.Mode, streams mux.Gate) error {
	settings, err := server.LoadSettings(ctx, store, mode)
	if err != nil {
		return err
	}
	l, err := listenRelay(settings.Config)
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
	if err := notify("READY=1"); err != nil {
		return errors.Join(err, l.Close())
	}
	defer announceStop(ctx)()
	s := server.New(settings, store, version.Version)
	s.Gate = streams
	return s.Serve(ctx, l, certificates)
}

// serveClient works as the client whose state is in store and answers on l, if it is not nil.
func serveClient(ctx context.Context, store *state.Store, l net.Listener, streams mux.Gate) error {
	c, err := connection(ctx, store, streams)
	if err == nil {
		err = notify("READY=1")
	}
	if err != nil {
		if l != nil {
			err = errors.Join(err, l.Close())
		}
		return err
	}
	defer announceStop(ctx)()
	ctx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	defer running.Wait()
	defer cancel()
	running.Go(func() { c.run(ctx) })
	if l == nil {
		<-ctx.Done()
		return nil
	}
	return control.Serve(ctx, l, handlers(store, c))
}

// relayLink is the connection of the client to its relay, with functions that do nothing while it belongs to none.
type relayLink struct {
	status       func() client.Status
	run          func(context.Context)
	namesChanged func()
}

// connection returns the link of the client in store. streams counts the streams to services.
func connection(ctx context.Context, store *state.Store, streams mux.Gate) (relayLink, error) {
	key, err := client.MachineKey(ctx, store)
	if err != nil {
		return relayLink{}, err
	}
	relay, ok, err := client.LoadRelay(ctx, store)
	if err != nil {
		return relayLink{}, err
	}
	if !ok {
		return relayLink{status: func() client.Status { return client.Status{Phase: client.Unset} },
			run: func(context.Context) {}, namesChanged: func() {}}, nil
	}
	c := client.New(relay, key, version.Version)
	c.Gate = streams
	c.Names = func(ctx context.Context) ([]string, error) { return shares.Names(ctx, store) }
	// Nobody can be given a right yet, so the host lets nobody in.
	c.Streams = (&shares.Host{Store: store, Local: e2e.Local{Key: key, Release: version.Version}}).Serve
	return relayLink{c.Status, c.Run, c.NamesChanged}, nil
}

// handlers answer the requests to manage the client whose state is in store.
func handlers(store *state.Store, link relayLink) control.Handlers {
	type change = func(context.Context, *state.Store, shares.Share) (shares.Share, error)
	changing := func(change change) func(context.Context, json.RawMessage) (any, error) {
		return func(ctx context.Context, arguments json.RawMessage) (any, error) {
			var s shares.Share
			if err := json.Unmarshal(arguments, &s); err != nil {
				return nil, err
			}
			s, err := change(ctx, store, s)
			if err == nil {
				link.namesChanged()
			}
			return s, err
		}
	}
	return control.Handlers{
		control.OpStatus: func(ctx context.Context, _ json.RawMessage) (any, error) {
			format, err := store.Format(ctx)
			return control.Status{Format: format, Connection: link.status()}, err
		},
		control.OpShares:      func(ctx context.Context, _ json.RawMessage) (any, error) { return shares.List(ctx, store) },
		control.OpAddShare:    changing(shares.Add),
		control.OpChangeShare: changing(shares.Change),
		control.OpRemoveShare: changing(shares.Remove),
	}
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
