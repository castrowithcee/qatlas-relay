// Package shares holds the services of this machine that its owner shares: a name that others see and a local target,
// a TCP address or a Unix socket, that stays on this machine.
package shares

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Share is a service of this machine.
type Share struct {
	Name string `json:"name"`
	// Target is the TCP address of the service on this machine, as host:port, or the absolute path of its Unix socket.
	Target string `json:"target"`
	// Confirmed says that the person wants to share a socket that gives practically root.
	Confirmed bool `json:"confirmed,omitempty"`
}

// localhost stands for both loopback addresses. It is never looked up.
const localhost = "localhost"

// Names are typed in commands on other machines, so they hold nothing that a shell or a URL would read otherwise.
var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Reason says what is wrong with a share, so each surface can word it and mark the field.
type Reason string

const (
	BadName   Reason = "bad-name"
	NameTaken Reason = "name-taken"
	BadTarget Reason = "bad-target"
	Elsewhere Reason = "elsewhere" // the target is on another machine
	TooMany   Reason = "too-many"

	// The reasons about a Unix socket.
	NotAbsolute Reason = "not-absolute"
	NoSockets   Reason = "no-sockets" // this system cannot share sockets
	Missing     Reason = "missing"
	NotSocket   Reason = "not-socket"
	Denied      Reason = "denied" // the client may not open it
	Unanswered  Reason = "unanswered"
	OtherOwner  Reason = "other-owner"
	Powerful    Reason = "powerful" // it needs Share.Confirmed
)

// Invalid is the refusal of a share. It unwraps to its *core.Error.
type Invalid struct {
	Reason Reason
	err    core.Error
}

func (e *Invalid) Error() string { return e.err.Message }
func (e *Invalid) Unwrap() error { return &e.err }

func invalid(reason Reason, next, format string, args ...any) error {
	code := output.CodeInvalidRequest
	if reason == Powerful {
		code = output.CodeConfirmationRequired
	}
	return &Invalid{reason, core.Error{Code: code, Message: fmt.Sprintf(format, args...), NextStep: next, Reason: string(reason)}}
}

// Check returns s with its target in the form it is stored in, or *Invalid.
func (s Share) Check() (Share, error) {
	if len(s.Name) > protocol.MaxName || !namePattern.MatchString(s.Name) {
		return s, invalid(BadName, fmt.Sprintf("Use at most %d lower-case letters, digits and single hyphens between them.",
			protocol.MaxName), "%q is no name for a shared service", s.Name)
	}
	var err error
	if isPath(s.Target) {
		err = checkPath(s.Target)
	} else {
		s.Target, err = cleanTarget(s.Target)
	}
	return s, err
}

// cleanTarget reads a target: a port of localhost, or host:port with localhost or an address of this machine.
func cleanTarget(target string) (string, error) {
	host, port := localhost, target
	var err error
	if strings.Contains(target, ":") {
		host, port, err = net.SplitHostPort(target)
	}
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || n == 0 {
		return "", invalid(BadTarget, "Use a port, an address with a port like 127.0.0.1:22, or the absolute path of a Unix socket.", "%q is no target", target)
	}
	port = strconv.FormatUint(n, 10)
	if strings.EqualFold(host, localhost) {
		return net.JoinHostPort(localhost, port), nil
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || !onThisMachine(addr) {
		return "", invalid(Elsewhere, "Only services of this machine can be shared. Use localhost or an address of this machine.",
			"%q is no address of this machine", host)
	}
	return net.JoinHostPort(addr.String(), port), nil
}

// onThisMachine reports whether addr belongs to this machine.
func onThisMachine(addr netip.Addr) bool {
	addr = addr.Unmap()
	switch {
	case addr.IsUnspecified() || addr.IsMulticast():
		return false
	case addr.IsLoopback():
		return true
	}
	if own, err := net.InterfaceAddrs(); err == nil {
		return slices.ContainsFunc(own, func(a net.Addr) bool {
			p, err := netip.ParsePrefix(a.String())
			return err == nil && p.Addr() == addr.WithZone("")
		})
	}
	// The system service may not list the interfaces, but a socket binds only to an address of this machine.
	conn, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.AddrPortFrom(addr, 0)))
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// List returns the shares in store, by name.
func List(ctx context.Context, store *state.Store) ([]Share, error) {
	rows, err := store.SQL().QueryContext(ctx, "SELECT name, target FROM shares ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Share{}
	for rows.Next() {
		var s Share
		if err := rows.Scan(&s.Name, &s.Target); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

// Names returns the names of the shares in store, all that the server learns about them.
func Names(ctx context.Context, store *state.Store) ([]string, error) {
	list, err := List(ctx, store)
	var names []string
	for _, s := range list {
		names = append(names, s.Name)
	}
	return names, err
}

// admit checks s, which is about to be shared or changed, with what this machine has at its target. For a socket it
// returns the owner to remember and whether the confirmation of the person was needed.
func admit(ctx context.Context, s Share) (_ Share, owner sql.NullInt64, confirmed bool, err error) {
	s, err = s.Check()
	wanted := s.Confirmed
	s.Confirmed = false
	if err != nil || !isPath(s.Target) {
		return s, owner, false, err
	}
	found, err := openSocket(ctx, s.Target, nil)
	if err != nil {
		return s, owner, false, err
	}
	_ = found.conn.Close()
	if found.powerful && !wanted {
		return s, owner, false, powerfulRefusal(s.Target)
	}
	return s, sql.NullInt64{Int64: int64(found.owner), Valid: true}, found.powerful, nil
}

// Add shares a service under a new name.
func Add(ctx context.Context, store *state.Store, s Share) (Share, error) {
	s, owner, confirmed, err := admit(ctx, s)
	if err != nil {
		return s, err
	}
	return s, store.Write(ctx, func(tx state.Tx) error {
		var taken, count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FILTER (WHERE name = ?), count(*) FROM shares", s.Name).
			Scan(&taken, &count); err != nil {
			return err
		}
		switch {
		case taken > 0:
			return invalid(NameTaken, "Use another name, or change the target of this one.", "a service is already shared as %q", s.Name)
		case count >= protocol.MaxServices:
			return invalid(TooMany, "Remove one first.", "this machine shares %d services already, the most it can", count)
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO shares (name, target, owner, confirmed) VALUES (?, ?, ?, ?)",
			s.Name, s.Target, owner, confirmed)
		return err
	})
}

// Change gives the share named s.Name another target. A name never changes, because rights refer to it.
func Change(ctx context.Context, store *state.Store, s Share) (Share, error) {
	s, owner, confirmed, err := admit(ctx, s)
	if err != nil {
		return s, err
	}
	return s, change(ctx, store, s.Name, "UPDATE shares SET target = ?, owner = ?, confirmed = ? WHERE name = ?",
		s.Target, owner, confirmed, s.Name)
}

// Remove ends the share named s.Name. Connections that are open go on.
func Remove(ctx context.Context, store *state.Store, s Share) (Share, error) {
	return s, change(ctx, store, s.Name, "DELETE FROM shares WHERE name = ?", s.Name)
}

// change runs a statement that has to meet the share called name.
func change(ctx context.Context, store *state.Store, name, query string, args ...any) error {
	return store.Write(ctx, func(tx state.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err == nil && n == 0 {
			return unshared(name)
		}
		return err
	})
}

func unshared(name string) error {
	return &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no service is shared as %q", name),
		NextStep: "See the shared services with: qrelay share list"}
}
