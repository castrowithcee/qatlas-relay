package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// MaxInvitationRequests bounds the access requests that one invitation carries.
const MaxInvitationRequests = 8

// InvitationRequest is an access request that waits in the invitation of a new person. Once that person joins, For asks
// them for a right for itself.
type InvitationRequest struct {
	// For is the name of the member who gets the right. In a Request, empty means the person of the operator.
	For     string `json:"for,omitempty"`
	Service string `json:"service"`
	Reason  string `json:"reason,omitempty"`
}

// checkRequests refuses what no invitation can carry, as far as that is known without the members.
func checkRequests(r Request) error {
	switch {
	case len(r.Requests) == 0:
		return nil
	case r.Another:
		return &core.Error{Code: output.CodeInvalidRequest, Message: "requests for access go only with the invitation of a new person",
			NextStep: "Invite the machine without them."}
	case len(r.Requests) > MaxInvitationRequests:
		return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("an invitation carries at most %d requests for access", MaxInvitationRequests),
			NextStep: "Ask for the rest once the person has joined."}
	}
	for _, q := range r.Requests {
		// The rules of the message that carries an access request; the IDs only have to be there.
		m := protocol.AccessAsk{Request: 1, Access: protocol.AccessID{1}, Asked: protocol.MemberID{1}, For: protocol.MemberID{1},
			Service: q.Service, Reason: q.Reason}
		if _, err := protocol.Encode(&m); err != nil {
			return &core.Error{Code: output.CodeInvalidRequest, Message: "the service or the reason is too long, empty or not printable",
				NextStep: "Use a short name for the service and a short reason."}
		}
	}
	return nil
}

// saveRequests keeps the requests of the new invitation id and returns them with the names of their members.
func saveRequests(ctx context.Context, tx state.Tx, id int64, requests []InvitationRequest) ([]InvitationRequest, error) {
	var out []InvitationRequest
	seen := map[[2]string]bool{}
	for _, q := range requests {
		member, err := receiver(ctx, tx, q.For)
		if err != nil {
			return nil, err
		}
		if err := tx.QueryRowContext(ctx, "SELECT name FROM members WHERE id = ?", member).Scan(&q.For); err != nil {
			return nil, err
		}
		if seen[[2]string{q.For, q.Service}] {
			return nil, &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("%q is asked for twice for %q", q.Service, q.For),
				NextStep: "Name each service once for each member."}
		}
		seen[[2]string{q.For, q.Service}] = true
		if _, err := tx.ExecContext(ctx, "INSERT INTO invitation_requests (invitation, member, service, reason) VALUES (?, ?, ?, ?)",
			id, member, q.Service, q.Reason); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, nil
}

// receiver returns the ID of the member with the name, or without one of the person of the operator.
func receiver(ctx context.Context, tx state.Tx, name string) ([]byte, error) {
	if name != "" {
		return findPerson(ctx, tx, name)
	}
	operator, err := loadOperator(ctx, tx)
	if err == nil && operator == (protocol.MemberID{}) {
		err = &core.Error{Code: output.CodeConfigMissing, Message: "the server does not know which member you are, so it cannot ask for you",
			NextStep: "Say which one with: qrelay member operator NAME"}
	}
	return operator[:], err
}

// loadRequests adds to the invitations the requests that wait in them.
func loadRequests(ctx context.Context, db querier, invitations []Invitation) error {
	rows, err := db.QueryContext(ctx, `SELECT r.invitation, members.name, r.service, r.reason FROM invitation_requests AS r
		JOIN members ON members.id = r.member ORDER BY r.rowid`)
	if err != nil {
		return err
	}
	defer rows.Close()
	of := map[int64][]InvitationRequest{}
	for rows.Next() {
		var id int64
		var q InvitationRequest
		if err := rows.Scan(&id, &q.For, &q.Service, &q.Reason); err != nil {
			return err
		}
		of[id] = append(of[id], q)
	}
	for i := range invitations {
		invitations[i].Requests = of[invitations[i].ID]
	}
	return rows.Err()
}

// waitingRequest is a request that the invitation being redeemed holds.
type waitingRequest struct {
	member          []byte
	service, reason string
}

// takeRequests reads the requests of the invitation behind hash. They have to be read before the invitation goes.
func takeRequests(ctx context.Context, tx state.Tx, hash [sha256.Size]byte) ([]waitingRequest, error) {
	rows, err := tx.QueryContext(ctx, `SELECT r.member, r.service, r.reason FROM invitation_requests AS r
		JOIN invitations ON invitations.id = r.invitation WHERE invitations.hash = ? ORDER BY r.rowid`, hash[:])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []waitingRequest
	for rows.Next() {
		var q waitingRequest
		if err := rows.Scan(&q.member, &q.service, &q.reason); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// openRequests makes access requests of what waited for the new person asked. It passes the bound of maxAccess, so
// that a join never fails on what others have asked; only the operator adds requests this way.
func openRequests(ctx context.Context, tx state.Tx, asked protocol.MemberID, waiting []waitingRequest, now time.Time) error {
	for _, q := range waiting {
		var id protocol.AccessID
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO access_requests (id, asker, asked, receiver, service, reason, created, expires)
			VALUES (?1, ?2, ?3, ?2, ?4, ?5, ?6, ?7)`,
			id[:], q.member, asked[:], q.service, q.reason, now.Unix(), now.Add(accessLifetime).Unix()); err != nil {
			return err
		}
	}
	return nil
}
