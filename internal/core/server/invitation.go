package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/release"
)

// How long an invitation is valid.
const (
	DefaultValidity = 24 * time.Hour
	MaxValidity     = 30 * 24 * time.Hour
)

// Request is what the operator says about a new invitation.
type Request struct {
	Person string `json:"person"`
	// Another invites another machine of a person who is a member already, instead of a new person.
	Another bool `json:"another_machine"`
	// Validity is how long the invitation is valid; 0 means DefaultValidity.
	Validity time.Duration `json:"validity,omitempty"`
	// Requests wait in the invitation of a new person and become access requests when that person joins.
	Requests []InvitationRequest `json:"requests,omitempty"`
}

// Invitation is an open invitation, without its secret.
type Invitation struct {
	ID      int64     `json:"id"`
	Person  string    `json:"person"`
	Another bool      `json:"another_machine"`
	Expires time.Time `json:"expires"`
	// Requests never show in the invitation itself, only the server has them.
	Requests []InvitationRequest `json:"requests,omitempty"`
}

// Invited is a new invitation with the commands that install qrelay where it is missing and join. Nothing else ever
// shows the secret in them.
type Invited struct {
	Invitation
	Shell      string `json:"shell"`
	PowerShell string `json:"powershell"`
}

// address is where clients reach the server. Only a server for the signed-in user, which is a test process, does
// without a domain.
func (s *Server) address() (string, error) {
	switch {
	case s.settings.Domain != "":
		return "https://" + s.settings.Domain, nil
	case protocol.CheckAddress("http://"+s.settings.Listen) == nil && s.Local:
		return "http://" + s.settings.Listen, nil
	}
	return "", &core.Error{Code: output.CodeConfigMissing, Message: "the server has no domain that an invitation could name",
		NextStep: "Set it up with: sudo qrelay server setup <domain>"}
}

// Invite makes an invitation.
func (s *Server) Invite(ctx context.Context, r Request) (Invited, error) {
	r.Person = strings.TrimSpace(r.Person)
	if r.Validity == 0 {
		r.Validity = DefaultValidity
	}
	switch {
	case !protocol.ValidName(r.Person):
		return Invited{}, &core.Error{Code: output.CodeInvalidRequest, Message: "this is no name for a person",
			NextStep: fmt.Sprintf("Use a name of at most %d bytes without control characters.", protocol.MaxName)}
	case r.Validity < time.Minute || r.Validity > MaxValidity:
		return Invited{}, &core.Error{Code: output.CodeInvalidRequest, Message: "an invitation cannot be valid that long or short",
			NextStep: "Use a time between one minute and 30 days, such as 48h."}
	}
	if err := checkRequests(r); err != nil {
		return Invited{}, err
	}
	address, err := s.address()
	if err != nil {
		return Invited{}, err
	}
	invite := protocol.Invite{Address: address, ServerKey: s.settings.Key.Public()}
	if _, err := rand.Read(invite.Secret[:]); err != nil {
		return Invited{}, err
	}
	text, err := invite.Encode()
	if err != nil {
		return Invited{}, err
	}
	out := Invited{Invitation: Invitation{Person: r.Person, Another: r.Another,
		Expires: time.Now().Add(r.Validity).Truncate(time.Second)}}
	out.Shell, out.PowerShell = commands(text)
	out.Requests = r.Requests
	err = saveInvitation(ctx, s.store, &out.Invitation, invite.Secret)
	if err != nil {
		return Invited{}, err
	}
	return out, nil
}

// commands returns what people paste into sh or another shell, and into PowerShell. The installer runs only where
// qrelay is missing, and the folder it uses is searched at once, because the PATH changes only for the next terminal.
func commands(invitation string) (shell, powershell string) {
	shell = `sh -c 'PATH="$HOME/.local/bin:$PATH"; command -v qrelay >/dev/null || curl -fsSL ` + release.PageURL +
		`/latest/download/install.sh | sh && qrelay join ` + invitation + `'`
	powershell = `$env:Path = "$env:LOCALAPPDATA\Programs\qrelay\bin;$env:Path"; ` +
		`if (-not (Get-Command qrelay -ErrorAction SilentlyContinue)) { irm ` + release.PageURL +
		`/latest/download/install.ps1 | iex }; qrelay join ` + invitation
	return shell, powershell
}

// saveInvitation keeps i and sets its ID and the names in its requests.
func saveInvitation(ctx context.Context, store *state.Store, i *Invitation, secret protocol.InviteSecret) error {
	hash := sha256.Sum256(secret[:])
	return store.Write(ctx, func(tx state.Tx) error {
		if err := dropExpired(ctx, tx); err != nil {
			return err
		}
		var member []byte
		err := tx.QueryRowContext(ctx, "SELECT id FROM members WHERE name = ?", i.Person).Scan(&member)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		var invited bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM invitations WHERE person = ? AND member IS NULL)", i.Person).
			Scan(&invited); err != nil {
			return err
		}
		switch {
		case i.Another && member == nil:
			return &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("no member has the name %q", i.Person),
				NextStep: "See the members with: qrelay member list"}
		case !i.Another && member != nil:
			return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("a member already has the name %q", i.Person),
				NextStep: "Use another name, or invite another machine of this person."}
		case !i.Another && invited:
			return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("%q is invited already", i.Person),
				NextStep: "Use another name, or withdraw the open invitation first."}
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO invitations (hash, person, member, expires) VALUES (?, ?, ?, ?)",
			hash[:], i.Person, member, i.Expires.Unix())
		if err == nil {
			i.ID, err = res.LastInsertId()
		}
		if err == nil {
			i.Requests, err = saveRequests(ctx, tx, i.ID, i.Requests)
		}
		return err
	})
}

func dropExpired(ctx context.Context, tx state.Tx) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM invitations WHERE expires <= ?", time.Now().Unix())
	return err
}

// Invitations lists the open invitations, the oldest first.
func (s *Server) Invitations(ctx context.Context) ([]Invitation, error) {
	rows, err := s.store.SQL().QueryContext(ctx,
		"SELECT id, person, member IS NOT NULL, expires FROM invitations WHERE expires > ? ORDER BY id", time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invitation{}
	for rows.Next() {
		var i Invitation
		var expires int64
		if err := rows.Scan(&i.ID, &i.Person, &i.Another, &expires); err != nil {
			return nil, err
		}
		i.Expires = time.Unix(expires, 0)
		out = append(out, i)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return out, loadRequests(ctx, s.store.SQL(), out)
}

// Withdraw makes an open invitation worthless.
func (s *Server) Withdraw(ctx context.Context, id int64) error {
	return s.store.Write(ctx, func(tx state.Tx) error {
		if err := dropExpired(ctx, tx); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM invitations WHERE id = ?", id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n > 0 {
			return err
		}
		return &core.Error{Code: output.CodeNotFound, Message: fmt.Sprintf("there is no open invitation %d", id),
			NextStep: "See the open invitations with: qrelay invite list"}
	})
}

// errInvitation is every reason an invitation does not work; the client never learns which.
var errInvitation = errors.New("invitation not valid")

// join takes the one request of a client without a machine: it redeems an invitation and leaves.
func (s *Server) join(ctx context.Context, conn *link.Conn, source string, key protocol.PublicKey) {
	// With the control stream open there is room for no other one.
	session := mux.New(conn, mux.Config{MaxStreams: 1})
	defer func() { <-conn.Closed() }()
	defer context.AfterFunc(ctx, func() { session.Close(protocol.CodeTimeout) })()
	joined, control, err := s.redeemFrom(ctx, session, key)
	switch {
	case err == nil:
		if control.Write(joined) == nil {
			s.announceAll()  // the operator sees everybody
			<-session.Done() // the client leaves once it has read the answer
		}
		session.Close(protocol.CodeShutdown)
	case errors.Is(err, errInvitation):
		s.brake.failSource(source)
		session.Close(protocol.CodeInvitation)
	default:
		session.Close(protocol.CodeInternal)
	}
}

func (s *Server) redeemFrom(ctx context.Context, session *mux.Session, key protocol.PublicKey) (*protocol.Joined, *link.Control, error) {
	stream, err := session.Accept(ctx)
	if err != nil || stream.Kind() != protocol.KindControl {
		return nil, nil, errInvitation
	}
	control := link.NewControl(stream)
	m, err := control.Read()
	request, ok := m.(*protocol.Join)
	if err != nil || !ok {
		return nil, nil, errInvitation
	}
	member, waiting, err := redeem(ctx, s.store, key, request.Secret, request.MachineName, s.Now())
	return &protocol.Joined{Request: request.Request, Member: member, Waiting: waiting}, control, err
}

// redeem uses up an invitation and lets in the machine with key. A machine of a person who has confirmed ones waits
// until one of them confirms it. The requests in the invitation start at now.
func redeem(ctx context.Context, store *state.Store, key protocol.PublicKey, secret protocol.InviteSecret, name string, now time.Time) (member protocol.MemberID, waiting bool, err error) {
	id, hash := key.Machine(), sha256.Sum256(secret[:])
	err = store.Write(ctx, func(tx state.Tx) error {
		var known bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM machines WHERE id = ?1) OR
			EXISTS (SELECT 1 FROM removed WHERE id = ?1)`, id[:]).Scan(&known); err != nil {
			return err
		}
		if known {
			return errInvitation
		}
		var person string
		var owner []byte
		requests, err := takeRequests(ctx, tx, hash)
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, "DELETE FROM invitations WHERE hash = ? AND expires > ? RETURNING person, member",
			hash[:], time.Now().Unix()).Scan(&person, &owner)
		if errors.Is(err, sql.ErrNoRows) {
			return errInvitation
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM machines WHERE member = ? AND links IS NOT NULL)", owner).
			Scan(&waiting); err != nil {
			return err
		}
		if waiting {
			copy(member[:], owner)
			return addMachine(ctx, tx, key, member, name, nil)
		}
		// Nobody is left who could confirm it, so the person starts again.
		if _, err := tx.ExecContext(ctx, "DELETE FROM members WHERE id = ?", owner); err != nil {
			return err
		}
		member = key.Member()
		if err := admit(ctx, tx, key, person, name); err != nil {
			return err
		}
		return openRequests(ctx, tx, member, requests, now)
	})
	return member, waiting, err
}

// Member is a person with all machines.
type Member struct {
	Person string `json:"person"`
	Code   string `json:"code"` // security code of the person
	// Operator is the person who runs the relay.
	Operator bool            `json:"operator"`
	Machines []MemberMachine `json:"machines"`
	Limits   Limits          `json:"limits"`     // what holds for the person
	Own      OwnLimits       `json:"own_limits"` // where that differs from what applies to everybody
}

// MemberMachine is a machine of a person.
type MemberMachine struct {
	Name string `json:"name"`
	Code string `json:"code"` // security code of the machine
	// Waiting is a machine that the person has not confirmed yet.
	Waiting bool `json:"waiting"`
	Online  bool `json:"online"`
}

// Members lists the persons by name.
func (s *Server) Members(ctx context.Context) ([]Member, error) {
	persons, err := loadPersons(ctx, s.store.SQL(), selectPersons+" ORDER BY members.name, machines.rowid")
	if err != nil {
		return nil, err
	}
	operator, err := loadOperator(ctx, s.store.SQL())
	if err != nil {
		return nil, err
	}
	out := []Member{}
	for _, p := range persons {
		member := Member{Person: p.name, Code: p.root.Member().SecurityCode(), Operator: p.root.Member() == operator}
		if member.Own, member.Limits, err = s.limitsOf(ctx, p.root.Member()); err != nil {
			return nil, err
		}
		for _, m := range p.machines {
			id := m.key.Machine()
			member.Machines = append(member.Machines, MemberMachine{Name: m.name, Code: id.SecurityCode(), Waiting: !m.confirmed, Online: s.online(id)})
		}
		out = append(out, member)
	}
	return out, nil
}
