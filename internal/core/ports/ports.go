// Package ports opens ports of this machine that lead to services of other machines, for programs that can only connect
// to an address. Every user of the machine reaches such a port, so the client asks the system for the user behind each
// connection and refuses those who may not use it before anything goes to the other machine.
package ports

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/tcppeer"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	// address is the only one that ports are opened on.
	address = "127.0.0.1"
	// most bounds the ports of a machine.
	most = 100
	// connectTimeout leaves room for the handshake with the other machine.
	connectTimeout = 30 * time.Second
)

// retryDelay is the time until a port that could not be opened is tried again.
const retryDelay = 10 * time.Second

// Port is a port of this machine that leads to a service of another one.
type Port struct {
	Number int `json:"port"`
	// Destination has the names that the person and the machine had when the port was opened. The codes say where it leads.
	client.Destination
	PersonCode  string `json:"person_code"`
	MachineCode string `json:"machine_code"`
	// User is the ID of the user who opened the port, and UserName the name.
	User     string `json:"user_id"`
	UserName string `json:"user"`
	// Open says whether programs can connect now, and Problem why not.
	Open    bool   `json:"open"`
	Problem string `json:"problem,omitempty"`
	// Refused counts the connections that were turned away since the client started, and Last is the latest of them.
	Refused int      `json:"refused"`
	Last    *Refusal `json:"last_refusal,omitempty"`
}

// Address is where programs connect to.
func (p Port) Address() string { return net.JoinHostPort(address, strconv.Itoa(p.Number)) }

// Reason says why a connection was turned away.
type Reason string

const (
	// OtherUser means that the user may not use the port.
	OtherUser Reason = "other-user"
	// UnknownUser means that the system did not tell the user for certain.
	UnknownUser Reason = "unknown-user"
	// Unreachable means that the user may use the port, but it leads nowhere at the moment.
	Unreachable Reason = "unreachable"
)

// Refusal is a connection that was turned away.
type Refusal struct {
	At     time.Time `json:"at"`
	Reason Reason    `json:"reason"`
	// User is the ID of the user behind the connection, and UserName the name. Both are empty for UnknownUser.
	User     string `json:"user_id,omitempty"`
	UserName string `json:"user,omitempty"`
	Message  string `json:"message"`
}

// Caller is who asks for something.
type Caller struct {
	User string // ID
	// Manages says that the caller manages the client: they use every right and see every port.
	Manages bool
}

// Host holds the open ports of the running client.
type Host struct {
	Store *state.Store
	// Client returns the client of the relay, or nil while the machine belongs to none.
	Client func() *client.Client
	// Enter decides about a connection of user to a port that opener opened. It returns the user whose assigned rights
	// count, or an empty one where every right does.
	Enter func(opener, user string) (as string, err error)
	// Unavailable is why this client opens no ports, if it does not.
	Unavailable *core.Error

	// Owner returns the ID of the user behind a connection; nil asks the system.
	Owner func(*net.TCPConn) (string, error)

	mu   sync.Mutex
	open map[int]*entry
}

// entry is a port that is open or shall be.
type entry struct {
	port Port // changes under the lock of the Host
	stop context.CancelFunc
	done chan struct{}
}

// Sync opens the stored ports that are not open yet and closes those that are not stored any more. The ports stay open
// until Stop.
func (h *Host) Sync(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	stored, err := h.stored(ctx)
	if err != nil || h.Unavailable != nil {
		return err
	}
	for number, e := range h.open {
		if !slices.ContainsFunc(stored, func(p Port) bool { return p.Number == number }) {
			h.drop(e)
		}
	}
	for _, p := range stored {
		if h.open[p.Number] == nil {
			h.start(p, nil)
		}
	}
	return nil
}

// Stop closes all ports and cuts their connections.
func (h *Host) Stop() {
	h.mu.Lock()
	var ended []*entry
	for _, e := range h.open {
		h.drop(e)
		ended = append(ended, e)
	}
	h.mu.Unlock()
	for _, e := range ended {
		<-e.done
	}
}

// drop closes a port and cuts its connections.
func (h *Host) drop(e *entry) {
	e.stop()
	delete(h.open, e.port.Number)
}

// start keeps p open, at first on l if that is not nil.
func (h *Host) start(p Port, l net.Listener) {
	ctx, cancel := context.WithCancel(context.Background())
	p.Open = l != nil
	e := &entry{port: p, stop: cancel, done: make(chan struct{})}
	if h.open == nil {
		h.open = map[int]*entry{}
	}
	h.open[p.Number] = e
	go h.keep(ctx, e, p, l)
}

// keep accepts connections for e, which started as p, until ctx ends. A port that another program holds is tried again and again.
func (h *Host) keep(ctx context.Context, e *entry, p Port, l net.Listener) {
	var connections sync.WaitGroup
	defer close(e.done)
	defer connections.Wait()
	for ctx.Err() == nil {
		var err error
		if l == nil {
			l, err = listen(ctx, p.Number)
		}
		if err == nil {
			h.note(e, func(p *Port) { p.Open, p.Problem = true, "" })
			err = h.accept(ctx, e, p, l, &connections)
			l = nil
		}
		h.note(e, func(p *Port) { p.Open, p.Problem = false, err.Error() })
		select {
		case <-ctx.Done():
		case <-time.After(retryDelay):
		}
	}
	if l != nil {
		_ = l.Close() // it ended before it began
	}
}

func listen(ctx context.Context, number int) (net.Listener, error) {
	return new(net.ListenConfig).Listen(ctx, "tcp4", net.JoinHostPort(address, strconv.Itoa(number)))
}

func (h *Host) note(e *entry, change func(*Port)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	change(&e.port)
}

// accept serves l until it fails, and closes it.
func (h *Host) accept(ctx context.Context, e *entry, p Port, l net.Listener, connections *sync.WaitGroup) error {
	defer context.AfterFunc(ctx, func() { _ = l.Close() })()
	defer l.Close()
	for {
		conn, err := l.Accept()
		if err != nil {
			return err
		}
		connections.Go(func() { h.handle(ctx, e, p, conn.(*net.TCPConn)) })
	}
}

// handle passes one connection on, or resets it.
func (h *Host) handle(ctx context.Context, e *entry, p Port, conn *net.TCPConn) {
	cut := func() {
		_ = conn.SetLinger(0)
		_ = conn.Close()
	}
	service, refusal := h.enter(ctx, p, conn)
	if refusal != nil {
		refusal.At = time.Now()
		h.note(e, func(p *Port) { p.Refused++; p.Last = refusal })
		cut()
		return
	}
	defer context.AfterFunc(ctx, func() { cut(); _ = service.Close() })()
	shares.Join(service.Conn, conn)
}

// enter connects the program behind conn with the service, if its user may do that.
func (h *Host) enter(ctx context.Context, p Port, conn *net.TCPConn) (client.Service, *Refusal) {
	owner := h.Owner
	if owner == nil {
		owner = tcppeer.UserID
	}
	user, err := owner(conn)
	if err != nil || user == "" {
		return client.Service{}, &Refusal{Reason: UnknownUser, Message: fmt.Sprintf("the system did not tell the user: %v", err)}
	}
	as, err := h.Enter(p.User, user)
	if err != nil {
		return client.Service{}, &Refusal{Reason: OtherUser, User: user, Message: err.Error()}
	}
	c := h.Client()
	if c == nil {
		return client.Service{}, &Refusal{Reason: Unreachable, User: user, Message: "this machine belongs to no relay"}
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	to := client.Destination{Service: p.Service, Person: p.PersonCode, Machine: p.MachineCode}
	var service client.Service
	if as == "" {
		service, err = c.Connect(ctx, to)
	} else {
		service, err = c.ConnectAs(ctx, as, to)
	}
	var refused *core.Error
	switch {
	case err == nil:
		return service, nil
	case errors.As(err, &refused) && refused.Code == output.CodePermission:
		return client.Service{}, &Refusal{Reason: OtherUser, User: user, Message: "the right to the service is not assigned to this user"}
	}
	return client.Service{}, &Refusal{Reason: Unreachable, User: user, Message: err.Error()}
}

// Open opens a port to d for caller and stores it, so it opens again when the client starts. Without a number the system
// chooses one.
func (h *Host) Open(ctx context.Context, caller Caller, number int, d client.Destination) (Port, error) {
	c := h.Client()
	switch {
	case h.Unavailable != nil:
		return Port{}, h.Unavailable
	case number < 0 || number > 65535:
		return Port{}, &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("%d is no port", number), NextStep: "Use a number from 1 to 65535."}
	case c == nil:
		return Port{}, &core.Error{Code: output.CodeInvalidRequest, Message: "this machine belongs to no relay", NextStep: "Join one with the command of an invitation."}
	}
	as := caller.User
	if caller.Manages {
		as = ""
	}
	found, err := c.Find(ctx, as, d)
	if err != nil {
		return Port{}, err
	}
	p := Port{Number: number, User: caller.User, PersonCode: found.Person.Code, MachineCode: found.Machine.Code,
		Destination: client.Destination{Service: d.Service, Person: found.Person.Name, Machine: found.Machine.Name}}
	h.mu.Lock()
	defer h.mu.Unlock()
	stored, err := h.stored(ctx)
	switch {
	case err != nil:
		return Port{}, err
	case len(stored) >= most:
		return Port{}, &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("this machine has %d ports already, the most it can", most), NextStep: "Close one first."}
	}
	l, err := listen(ctx, number)
	if err == nil {
		p.Number = l.Addr().(*net.TCPAddr).Port
		// It can be the number of a port that is stored but not open at the moment.
		if slices.ContainsFunc(stored, func(o Port) bool { return o.Number == p.Number }) {
			err = errors.Join(errors.New("it leads to another service"), l.Close())
		}
	}
	if err != nil {
		return Port{}, &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("port %d cannot be opened: %v", p.Number, err),
			NextStep: "Use another one, or name none to get a free one."}
	}
	if err := h.Store.Write(ctx, func(tx state.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO ports (port, user_id, service, person_code, machine_code, person, machine) VALUES (?, ?, ?, ?, ?, ?, ?)",
			p.Number, p.User, p.Service, p.PersonCode, p.MachineCode, p.Person, p.Machine)
		return err
	}); err != nil {
		return Port{}, errors.Join(err, l.Close())
	}
	h.start(p, l)
	p.Open = true
	return p, nil
}

// Close closes a port that the caller opened, or any port for one who manages the client, and forgets it. Its connections
// end.
func (h *Host) Close(ctx context.Context, caller Caller, number int) error {
	e, err := h.forget(ctx, caller, number)
	if e != nil {
		<-e.done
	}
	return err
}

// forget deletes a port from the store and closes it. It returns the one that ends, if it was open.
func (h *Host) forget(ctx context.Context, caller Caller, number int) (*entry, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	err := h.Store.Write(ctx, func(tx state.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM ports WHERE port = ? AND (user_id = ? OR ?)", number, caller.User, caller.Manages)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("port %d is none of yours", number), NextStep: "See the ports with: qrelay port list"}
		}
		return nil
	})
	e := h.open[number]
	if err != nil || e == nil {
		return nil, err
	}
	h.drop(e)
	return e, nil
}

// List returns the ports that the caller opened, or all of them for one who manages the client.
func (h *Host) List(ctx context.Context, caller Caller) ([]Port, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	stored, err := h.stored(ctx)
	if err != nil {
		return nil, err
	}
	list := []Port{}
	for _, p := range stored {
		if e := h.open[p.Number]; e != nil {
			p = e.port
		} else if h.Unavailable != nil {
			p.Problem = h.Unavailable.Message
		}
		if caller.Manages || p.User == caller.User {
			list = append(list, p)
		}
	}
	return list, nil
}

func (h *Host) stored(ctx context.Context) ([]Port, error) {
	rows, err := h.Store.SQL().QueryContext(ctx, "SELECT port, user_id, service, person_code, machine_code, person, machine FROM ports ORDER BY port")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Port
	for rows.Next() {
		var p Port
		if err := rows.Scan(&p.Number, &p.User, &p.Service, &p.PersonCode, &p.MachineCode, &p.Person, &p.Machine); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}
