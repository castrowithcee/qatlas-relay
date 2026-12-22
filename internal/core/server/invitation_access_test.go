package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// invite makes an invitation with requests and returns its secret.
func (c *circle) invite(person string, requests ...InvitationRequest) (Invited, protocol.InviteSecret) {
	c.t.Helper()
	c.settings.Domain = "relay.example"
	i, err := c.Invite(c.t.Context(), Request{Person: person, Requests: requests})
	if err != nil {
		c.t.Fatal(err)
	}
	parsed, err := client.ParseInvitation(i.Shell)
	if err != nil {
		c.t.Fatal(err)
	}
	return i, parsed.Secret
}

func (c *circle) redeem(secret protocol.InviteSecret) protocol.PrivateKey {
	c.t.Helper()
	key, err := protocol.GenerateKey()
	if err == nil {
		_, _, err = redeem(c.t.Context(), c.store, key.Public(), secret, "laptop", c.Now())
	}
	if err != nil {
		c.t.Fatal(err)
	}
	return key
}

func TestInvitationRequestsOpenOnJoin(t *testing.T) {
	c := newCircle(t)
	if err := c.SetOperator(t.Context(), "Ada"); err != nil {
		t.Fatal(err)
	}
	_, secret := c.invite("Nia", InvitationRequest{Service: "ssh", Reason: "Backups"}, InvitationRequest{For: "Mia", Service: "ssh"})
	open, err := c.Invitations(t.Context())
	if err != nil || len(open) != 1 || len(open[0].Requests) != 2 || open[0].Requests[0].For != "Ada" || open[0].Requests[1].For != "Mia" {
		t.Fatalf("got %+v, err %v", open, err)
	}
	if n := c.count("access_requests"); n != 0 {
		t.Fatalf("%d requests before the join", n)
	}
	c.pass(10 * day) // their time starts with the join
	nia := c.redeem(secret)
	if got, want := c.shown(c.peerOf(nia)), "Ada Ada>Nia:Ada=1 Mia Mia>Nia:Mia=1"; got != want {
		t.Errorf("Nia is shown %q", got)
	}
	// Mia sees the new person through its own request, and may withdraw it.
	if got := c.shown(c.peerOf(c.mia)); !strings.Contains(got, "Mia>Nia:Mia=1") {
		t.Errorf("Mia is shown %q", got)
	}
	old := c.peerOf(nia)
	old.version = 1
	if got := c.shown(old); strings.Contains(got, ">") {
		t.Errorf("version 1 is shown %q", got)
	}
	if n := c.count("access_requests WHERE asker = receiver AND expires - created = 2592000 AND created = 1800864000"); n != 2 {
		t.Errorf("%d requests run 30 days from the join", n)
	}
	if n := c.count("grants") + c.count("invitation_requests"); n != 0 {
		t.Errorf("%d grants or waiting requests", n)
	}
	var id protocol.AccessID
	var b []byte
	if err := c.store.SQL().QueryRow("SELECT id FROM access_requests WHERE asker <> (SELECT operator_member FROM server)").Scan(&b); err != nil {
		t.Fatal(err)
	}
	copy(id[:], b)
	if code := c.end(c.peerOf(c.mia), id, protocol.AccessWithdrawn); code != 0 {
		t.Errorf("Mia withdraws: %v", code)
	}
}

func TestInvitationRequestsLeaveNothingBehind(t *testing.T) {
	c := newCircle(t)
	ssh := InvitationRequest{For: "Mia", Service: "ssh"}
	i, _ := c.invite("Nia", ssh)
	if err := c.Withdraw(t.Context(), i.ID); err != nil {
		t.Fatal(err)
	}
	c.invite("Nia", ssh)
	if _, err := c.store.SQL().Exec("UPDATE invitations SET expires = ?", time.Now().Unix()-1); err != nil {
		t.Fatal(err)
	}
	// The next invitation drops the expired one with what it holds.
	_, secret := c.invite("Noe", ssh, InvitationRequest{For: "Eve", Service: "web"})
	if n := c.count("invitation_requests"); n != 2 {
		t.Fatalf("%d waiting requests", n)
	}
	c.remove("Mia")
	c.redeem(secret)
	if n := c.count("access_requests"); n != 1 {
		t.Errorf("%d requests, want only the one of Eve", n)
	}
}

func TestInvitationRequestsRefused(t *testing.T) {
	c := newCircle(t)
	c.settings.Domain = "relay.example"
	ssh := InvitationRequest{For: "Mia", Service: "ssh"}
	many := make([]InvitationRequest, MaxInvitationRequests+1)
	for name, r := range map[string]Request{
		"no person of the operator": {Person: "Nia", Requests: []InvitationRequest{ssh, {Service: "ssh"}}},
		"unknown member":            {Person: "Nia", Requests: []InvitationRequest{{For: "Nobody", Service: "ssh"}}},
		"twice":                     {Person: "Nia", Requests: []InvitationRequest{ssh, ssh}},
		"too many":                  {Person: "Nia", Requests: many},
		"no service":                {Person: "Nia", Requests: []InvitationRequest{{For: "Mia"}}},
		"escape":                    {Person: "Nia", Requests: []InvitationRequest{{For: "Mia", Service: "ssh", Reason: "a\x1bb"}}},
		"another machine":           {Person: "Mia", Another: true, Requests: []InvitationRequest{{For: "Ada", Service: "ssh"}}},
	} {
		_, err := c.Invite(t.Context(), r)
		var e *core.Error
		if !errors.As(err, &e) || e.NextStep == "" || e.Code == output.CodeRuntime {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := c.count("invitations") + c.count("invitation_requests"); n != 0 {
		t.Errorf("%d rows are kept", n)
	}
}
