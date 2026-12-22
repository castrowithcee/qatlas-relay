package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Joined is a machine that belongs to a relay.
type Joined struct {
	Address string `json:"address"`
	Code    string `json:"code"` // security code of this machine
	// Unconfirmed says that the person has other machines, one of which has to confirm this one first.
	Unconfirmed bool `json:"unconfirmed"`
}

var invitationText = regexp.MustCompile(`qrelay[0-9]+\.[A-Za-z0-9_-]+`)

// ParseInvitation finds the invitation in text, which may be the whole command that was copied. Its errors never
// repeat the text.
func ParseInvitation(text string) (protocol.Invite, error) {
	invite, err := protocol.ParseInvite(invitationText.FindString(text))
	if err != nil {
		err = &core.Error{Code: output.CodeUsage, Message: "this is no complete invitation",
			NextStep: "Copy the whole command of the invitation again."}
	}
	return invite, err
}

// MachineName checks the name that others see for this machine. Without one it is the name the system has.
func MachineName(name string) (string, error) {
	if name = strings.TrimSpace(name); name == "" {
		host, _ := os.Hostname()
		name = shortHost(host)
	}
	if !protocol.ValidName(name) {
		return "", &core.Error{Code: output.CodeInvalidRequest, Message: "this is no name for a machine",
			NextStep: "Choose a short name with --name, such as laptop."}
	}
	return name, nil
}

// shortHost is the name of a system without its domain, which some networks make very long.
func shortHost(host string) string {
	host, _, _ = strings.Cut(host, ".")
	for len(host) > protocol.MaxName {
		_, size := utf8.DecodeLastRuneInString(host)
		host = host[:len(host)-size]
	}
	return host
}

// Join redeems an invitation for the machine whose state is in store and keeps the relay there. No client may run on
// the store meanwhile. A machine that belongs to the relay already stays as it is, and one that its relay does not
// admit any more starts again with a new key.
func Join(ctx context.Context, store *state.Store, invite protocol.Invite, name, release string) (Joined, error) {
	key, err := MachineKey(ctx, store)
	if err != nil {
		return Joined{}, err
	}
	old, belongs, err := LoadRelay(ctx, store)
	if err != nil {
		return Joined{}, err
	}
	if belongs {
		joined, _, err := login(ctx, old, key, release)
		switch {
		case err != nil && !dismissed(err), err == nil && old.ServerKey != invite.ServerKey:
			return Joined{}, BelongsTo(old)
		case err == nil:
			return joined, nil
		}
		if key, err = startAgain(ctx, store); err != nil {
			return Joined{}, err
		}
	}
	relay := Relay{Address: invite.Address, ServerKey: invite.ServerKey}
	joined, member, err := redeem(ctx, relay, key, invite.Secret, name, release)
	if err != nil {
		return Joined{}, refused(err)
	}
	relay.Member = member
	return joined, SaveRelay(ctx, store, relay)
}

// BelongsTo refuses to join another relay than r.
func BelongsTo(r Relay) error {
	return &core.Error{Code: output.CodeInvalidRequest, Message: "this machine belongs to the relay at " + r.Address + " already",
		NextStep: "See its state with: qrelay status"}
}

// dismissed reports whether the server of this machine, which has proven its key, does not admit the machine.
func dismissed(err error) bool {
	var ended *mux.Error
	return errors.As(err, &ended) && ended.Remote && (ended.Code == protocol.CodeNotAdmitted || ended.Code == protocol.CodeRemoved)
}

// startAgain forgets the relay and gives this machine a new key, because a removed one never comes in again.
func startAgain(ctx context.Context, store *state.Store) (protocol.PrivateKey, error) {
	key, err := protocol.GenerateKey()
	if err != nil {
		return key, err
	}
	return key, store.Write(ctx, func(tx state.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM relay")
		if err == nil {
			// The old key signed them.
			_, err = tx.ExecContext(ctx, "DELETE FROM grants")
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, "UPDATE machine SET key = ?", key.Encode())
		}
		return err
	})
}

// refused words why a machine could not join.
func refused(err error) error {
	var ended *mux.Error
	if errors.As(err, &ended) && ended.Remote && ended.Code == protocol.CodeInvitation {
		return &core.Error{Code: output.CodeNotFound, Message: "the server does not accept this invitation",
			NextStep: "An invitation works once and only for some time. Ask the operator of the relay for a new one."}
	}
	return &core.Error{Code: output.CodeUnreachable, Message: "this machine could not join. " + explain(err, protocol.Supported).String(),
		NextStep: "Check the connection, then repeat the command."}
}

// redeem asks the server to admit key. Where no clear answer comes, or the invitation does not work, a login tells
// whether an earlier attempt went through. The person of the machine is empty as long as it is not proven.
func redeem(ctx context.Context, relay Relay, key protocol.PrivateKey, secret protocol.InviteSecret, name, release string) (Joined, protocol.MemberID, error) {
	var joined *protocol.Joined
	sent := false
	err := visit(ctx, relay, key, release, protocol.IntentJoin, func(session *mux.Session) error {
		stream, err := session.Open(protocol.KindControl, nil)
		if err != nil {
			return err
		}
		control := link.NewControl(stream)
		sent = true
		if err := control.Write(&protocol.Join{Request: 1, Secret: secret, MachineName: name}); err != nil {
			return err
		}
		m, err := control.Read()
		if err != nil {
			return err
		}
		var ok bool
		if joined, ok = m.(*protocol.Joined); !ok {
			return protocol.ErrMalformed
		}
		// The first machine of a person makes the person.
		if !joined.Waiting && joined.Member != key.Public().Member() {
			return fmt.Errorf("%w: the server counts this machine to another person", protocol.ErrUntrusted)
		}
		return nil
	})
	if err == nil {
		var member protocol.MemberID
		if !joined.Waiting {
			member = joined.Member
		}
		return Joined{Address: relay.Address, Code: key.Public().Machine().SecurityCode(), Unconfirmed: joined.Waiting}, member, nil
	}
	if sent {
		if joined, member, err := login(ctx, relay, key, release); err == nil {
			return joined, member, nil
		}
	}
	return Joined{}, protocol.MemberID{}, err
}

// login connects once as a machine of the relay and returns the same as redeem.
func login(ctx context.Context, relay Relay, key protocol.PrivateKey, release string) (joined Joined, member protocol.MemberID, err error) {
	joined = Joined{Address: relay.Address, Code: key.Public().Machine().SecurityCode()}
	err = visit(ctx, relay, key, release, protocol.IntentLogin, func(session *mux.Session) error {
		g, err := greet(session, key.Public(), 1) // only the machines matter here
		joined.Unconfirmed = !g.person.confirmed()
		if !joined.Unconfirmed {
			member = g.person.id
		}
		return err
	})
	return joined, member, err
}

// visit connects to the relay for one exchange.
func visit(ctx context.Context, relay Relay, key protocol.PrivateKey, release string, intent protocol.Intent, exchange func(*mux.Session) error) error {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, _, err := link.Dial(ctx, relay.Address, http.DefaultTransport, handshake.Config{Key: key, Intent: intent,
		Release: release, Versions: protocol.Supported, CheckPeer: relay.check})
	if err != nil {
		return err
	}
	session := mux.New(conn, mux.Config{Client: true})
	defer func() { <-conn.Closed() }()
	defer session.Close(protocol.CodeShutdown)
	defer context.AfterFunc(ctx, func() { session.Close(protocol.CodeTimeout) })()
	if err := exchange(session); err != nil {
		return ending(session, err)
	}
	return nil
}
