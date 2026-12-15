package client_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/link"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// inviting returns a started relay that can invite, and its server.
func inviting(t *testing.T) (*relay, *server.Server) {
	t.Helper()
	r := newRelay(t)
	var srv *server.Server
	r.setup = func(s *server.Server) { srv, s.Local = s, true }
	r.start()
	// The server learns its free port only now; New copies the settings.
	r.stop()
	r.settings.Listen = r.addr
	r.start()
	return r, srv
}

func invite(t *testing.T, s *server.Server, person string, another bool) server.Invited {
	t.Helper()
	i, err := s.Invite(t.Context(), server.Request{Person: person, Another: another})
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// machine is a new machine with a state of its own.
func machine(t *testing.T) *state.Store {
	t.Helper()
	t.Setenv(state.RootEnv, t.TempDir())
	store, err := state.Open(state.RoleClient, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func join(t *testing.T, store *state.Store, command, name string) (client.Joined, error) {
	t.Helper()
	i, err := client.ParseInvitation(command)
	if err != nil {
		t.Fatal(err)
	}
	return client.Join(t.Context(), store, i, name, "v0.1.0")
}

func mustJoin(t *testing.T, store *state.Store, command, name string) client.Joined {
	t.Helper()
	joined, err := join(t, store, command, name)
	if err != nil {
		t.Fatal(err)
	}
	return joined
}

// running starts the client of a machine that joined.
func running(t *testing.T, store *state.Store) *client.Client {
	t.Helper()
	r, ok, err := client.LoadRelay(t.Context(), store)
	if err != nil || !ok {
		t.Fatalf("the machine belongs to no relay, err %v", err)
	}
	key, err := client.MachineKey(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	c := client.New(r, key, "v0.1.0")
	c.SetPause(briefly)
	run(t, c)
	waitPhase(t, c, client.Connected)
	return c
}

func wantCode(t *testing.T, err error, code output.Code) {
	t.Helper()
	var e *core.Error
	if !errors.As(err, &e) || e.Code != code || e.NextStep == "" {
		t.Fatalf("want the code %s with a next step, got %v", code, err)
	}
}

func members(t *testing.T, s *server.Server) []server.Member {
	t.Helper()
	list, err := s.Members(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestJoin(t *testing.T) {
	_, s := inviting(t)
	i := invite(t, s, "Ada", false)
	store := machine(t)
	joined := mustJoin(t, store, i.Shell, "laptop")
	if joined.Unconfirmed || joined.Code == "" {
		t.Fatalf("got %+v", joined)
	}
	c := running(t, store)
	got := c.Status()
	if got.Person != "Ada" || got.Unconfirmed || len(got.Machines) != 1 || !got.Machines[0].This || got.Machines[0].Code != joined.Code {
		t.Fatalf("got %+v", got)
	}
	list := members(t, s)
	if len(list) != 1 || list[0].Person != "Ada" || len(list[0].Machines) != 1 || list[0].Machines[0] !=
		(server.MemberMachine{Name: "laptop", Code: joined.Code, Online: true}) {
		t.Fatalf("got %+v", list)
	}
}

func TestInvitationWorksOnce(t *testing.T) {
	_, s := inviting(t)
	i := invite(t, s, "Ada", false)
	mustJoin(t, machine(t), i.Shell, "laptop")
	if open, err := s.Invitations(t.Context()); err != nil || len(open) != 0 {
		t.Fatalf("a used invitation is open: %+v, err %v", open, err)
	}
	other := machine(t)
	_, err := join(t, other, i.PowerShell, "thief")
	wantCode(t, err, output.CodeNotFound)
	if _, ok, err := client.LoadRelay(t.Context(), other); ok || err != nil {
		t.Fatalf("a refused machine belongs to the relay, err %v", err)
	}
	if list := members(t, s); len(list) != 1 || len(list[0].Machines) != 1 {
		t.Fatalf("got %+v", list)
	}
}

func TestInvitationsThatDoNotWork(t *testing.T) {
	r, s := inviting(t)
	for name, spoil := range map[string]func(server.Invited){
		"expired": func(server.Invited) {
			if _, err := r.store.SQL().Exec("UPDATE invitations SET expires = ?", time.Now().Unix()); err != nil {
				t.Fatal(err)
			}
		},
		"withdrawn": func(i server.Invited) {
			if err := s.Withdraw(t.Context(), i.ID); err != nil {
				t.Fatal(err)
			}
			wantCode(t, s.Withdraw(t.Context(), i.ID), output.CodeNotFound)
		},
	} {
		i := invite(t, s, "Ada", false)
		spoil(i)
		_, err := join(t, machine(t), i.Shell, "laptop")
		if err == nil {
			t.Fatalf("%s: the machine joined", name)
		}
		wantCode(t, err, output.CodeNotFound)
	}
	if list := members(t, s); len(list) != 0 {
		t.Fatalf("got %+v", list)
	}
}

// A join that was cut off after the server let the machine in goes through when it is repeated, and it uses up
// nothing.
func TestJoinAgainAfterAnInterruption(t *testing.T) {
	_, s := inviting(t)
	i := invite(t, s, "Ada", false)
	store := machine(t)
	joined := mustJoin(t, store, i.Shell, "laptop")
	if _, err := store.SQL().Exec("DELETE FROM relay"); err != nil {
		t.Fatal(err)
	}
	if again := mustJoin(t, store, i.Shell, "laptop"); again != joined {
		t.Fatalf("got %+v, want %+v", again, joined)
	}
	next := invite(t, s, "Ada", true)
	if again := mustJoin(t, store, next.Shell, "laptop"); again != joined {
		t.Fatalf("got %+v, want %+v", again, joined)
	}
	if open, err := s.Invitations(t.Context()); err != nil || len(open) != 1 {
		t.Fatalf("a machine that belongs to the relay used up an invitation: %+v, err %v", open, err)
	}
}

func TestJoinKeepsTheRelayThereIs(t *testing.T) {
	_, first := inviting(t)
	a := invite(t, first, "Ada", false)
	_, second := inviting(t)
	b := invite(t, second, "Ada", false)
	store := machine(t)
	mustJoin(t, store, a.Shell, "laptop")
	_, err := join(t, store, b.Shell, "laptop")
	wantCode(t, err, output.CodeInvalidRequest)
}

func TestAnotherMachineNeedsTheConfirmation(t *testing.T) {
	_, s := inviting(t)
	first, second, other := machine(t), machine(t), machine(t)
	mustJoin(t, first, invite(t, s, "Ada", false).Shell, "laptop")
	mustJoin(t, other, invite(t, s, "Bob", false).Shell, "tower")
	old, stranger := running(t, first), running(t, other)

	joined := mustJoin(t, second, invite(t, s, "Ada", true).Shell, "phone")
	if !joined.Unconfirmed {
		t.Fatalf("got %+v", joined)
	}
	if list := members(t, s); len(list) != 2 || len(list[0].Machines) != 2 || !list[0].Machines[1].Waiting {
		t.Fatalf("got %+v", list)
	}
	fresh := running(t, second)
	if got := fresh.Status(); !got.Unconfirmed || got.Person != "Ada" || got.Code != joined.Code || len(got.Machines) != 0 {
		t.Fatalf("got %+v", got)
	}
	waits := func(c *client.Client) bool {
		return slices.ContainsFunc(c.Status().Machines, func(m client.Machine) bool { return m.Waiting && m.Code == joined.Code })
	}
	testwait.Until(t, wait, "the old machine to learn of the new one", func() bool { return waits(old) })

	// Neither the new machine nor somebody else's can confirm it.
	wantCode(t, fresh.Confirm(t.Context(), joined.Code), output.CodeNotFound)
	wantCode(t, stranger.Confirm(t.Context(), joined.Code), output.CodeNotFound)
	if waits(stranger) {
		t.Fatal("another person sees the request")
	}

	if err := old.Confirm(t.Context(), strings.ToLower(strings.ReplaceAll(joined.Code, "-", " "))); err != nil {
		t.Fatal(err)
	}
	testwait.Until(t, wait, "the new machine to be confirmed", func() bool {
		got := fresh.Status()
		return !got.Unconfirmed && len(got.Machines) == 2 && !waits(old)
	})

}

// A machine that another one confirmed confirms the next, and the proof holds over a new connection.
func TestConfirmationsFormAChain(t *testing.T) {
	_, s := inviting(t)
	first, second, third := machine(t), machine(t), machine(t)
	mustJoin(t, first, invite(t, s, "Ada", false).Shell, "laptop")
	old := running(t, first)
	phone := mustJoin(t, second, invite(t, s, "Ada", true).Shell, "phone")
	testwait.Until(t, wait, "the request", func() bool { return len(old.Status().Machines) == 2 })
	if err := old.Confirm(t.Context(), phone.Code); err != nil {
		t.Fatal(err)
	}
	fresh := running(t, second)
	last := mustJoin(t, third, invite(t, s, "Ada", true).Shell, "tablet")
	testwait.Until(t, wait, "the request", func() bool { return len(fresh.Status().Machines) == 3 })
	if err := fresh.Confirm(t.Context(), last.Code); err != nil {
		t.Fatal(err)
	}
	if got := running(t, third).Status(); got.Unconfirmed || len(got.Machines) != 3 {
		t.Fatalf("got %+v", got)
	}
}

func TestRejectedMachineIsRemoved(t *testing.T) {
	_, s := inviting(t)
	first, second := machine(t), machine(t)
	mustJoin(t, first, invite(t, s, "Ada", false).Shell, "laptop")
	old := running(t, first)
	joined := mustJoin(t, second, invite(t, s, "Ada", true).Shell, "phone")
	fresh := running(t, second)
	testwait.Until(t, wait, "the request", func() bool { return len(old.Status().Machines) == 2 })
	if err := old.Reject(t.Context(), joined.Code); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, fresh, client.Removed)
	testwait.Until(t, wait, "the request to go", func() bool { return len(old.Status().Machines) == 1 })
	if list := members(t, s); len(list[0].Machines) != 1 {
		t.Fatalf("got %+v", list)
	}

	// The old key stays outside, so a new invitation comes with a new one.
	again := mustJoin(t, second, invite(t, s, "Ada", true).Shell, "phone")
	if !again.Unconfirmed || again.Code == joined.Code {
		t.Fatalf("got %+v after %+v", again, joined)
	}
}

// The server trusts no client: it checks by itself who sends a confirmation and for which machine.
func TestServerChecksTheConfirmation(t *testing.T) {
	r, s := inviting(t)
	ada, bob := newKey(t), newKey(t)
	for name, key := range map[string]protocol.PrivateKey{"Ada": ada, "Bob": bob} {
		if err := server.Admit(t.Context(), r.store, key.Public(), name, "laptop"); err != nil {
			t.Fatal(err)
		}
	}
	store := machine(t)
	mustJoin(t, store, invite(t, s, "Ada", true).Shell, "phone")
	phone, err := client.MachineKey(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	endorse := func(signer protocol.PrivateKey, member protocol.MemberID, target protocol.PrivateKey) protocol.Message {
		signed, err := protocol.SignEndorsement(protocol.Endorsement{Member: member, Signer: signer.Public().Machine(),
			Machine: target.Public(), Created: 1}, signer)
		if err != nil {
			t.Fatal(err)
		}
		return &protocol.Endorse{Request: 7, Endorsement: signed}
	}
	for _, c := range []struct {
		name   string
		sender protocol.PrivateKey
		m      protocol.Message
		want   protocol.Code
	}{
		{"the waiting machine itself", phone, endorse(phone, ada.Public().Member(), phone), protocol.CodeRefused},
		{"another person", bob, endorse(bob, ada.Public().Member(), phone), protocol.CodeRefused},
		{"another person as theirs", bob, endorse(bob, bob.Public().Member(), phone), protocol.CodeRefused},
		{"a stolen signature", bob, endorse(ada, ada.Public().Member(), phone), protocol.CodeRefused},
		{"an unknown machine", ada, endorse(ada, ada.Public().Member(), newKey(t)), protocol.CodeRefused},
		{"rejected by another person", bob, &protocol.Leave{Request: 7, Machine: phone.Public().Machine()}, protocol.CodeRefused},
		{"the person removed by the waiting machine", phone, &protocol.Leave{Request: 7, Person: true}, protocol.CodeRefused},
		{"the confirmed machine removed by the waiting one", phone, &protocol.Leave{Request: 7, Machine: ada.Public().Machine()}, protocol.CodeRefused},
		{"the right one", ada, endorse(ada, ada.Public().Member(), phone), 0},
	} {
		if got := request(t, r, c.sender, c.m); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// request sends one request as the machine with key and returns the code of a refusal, or 0.
func request(t *testing.T, r *relay, key protocol.PrivateKey, m protocol.Message) protocol.Code {
	t.Helper()
	session, control := open(t, r, key, protocol.IntentLogin)
	defer session.Close(protocol.CodeShutdown)
	if err := control.Write(m); err != nil {
		t.Fatal(err)
	}
	for {
		got, err := control.Read()
		if err != nil {
			t.Fatal(err)
		}
		switch got := got.(type) {
		case *protocol.OK:
			return 0
		case *protocol.Failed:
			return got.Code
		}
	}
}

func open(t *testing.T, r *relay, key protocol.PrivateKey, intent protocol.Intent) (*mux.Session, *link.Control) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Scaled(wait))
	defer cancel()
	conn, _, err := link.Dial(ctx, "http://"+r.addr, http.DefaultTransport, handshake.Config{Key: key, Intent: intent})
	if err != nil {
		t.Fatal(err)
	}
	session := mux.New(conn, mux.Config{Client: true})
	stream, err := session.Open(protocol.KindControl, nil)
	if err != nil {
		t.Fatal(err)
	}
	return session, link.NewControl(stream)
}

// A waiting machine learns nothing about its person, so it cannot prove to belong to them, and reaches nothing.
func TestWaitingMachineHasNoRights(t *testing.T) {
	r, s := inviting(t)
	ada := newKey(t)
	if err := server.Admit(t.Context(), r.store, ada.Public(), "Ada", "laptop"); err != nil {
		t.Fatal(err)
	}
	store := machine(t)
	mustJoin(t, store, invite(t, s, "Ada", true).Shell, "phone")
	phone, err := client.MachineKey(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	session, control := open(t, r, phone, protocol.IntentLogin)
	defer session.Close(protocol.CodeShutdown)
	for _, want := range []protocol.Type{protocol.TypeWelcome, protocol.TypeSynced} {
		if m, err := control.Read(); err != nil || m.Type() != want {
			t.Fatalf("got %+v, err %v, want the type %v", m, err, want)
		}
	}
	body, err := protocol.Encode(&protocol.OpenService{Target: ada.Public().Machine(), Service: "ssh"})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := session.Open(protocol.KindTCP, body)
	if err != nil {
		t.Fatal(err)
	}
	var refused *mux.Error
	if _, err := stream.Read(make([]byte, 1)); !errors.As(err, &refused) || refused.Code != protocol.CodeRefused {
		t.Fatalf("got %v", err)
	}
}

// A client without a machine may send nothing but the request to join.
func TestOnlyAJoinBeforeTheAdmission(t *testing.T) {
	r, _ := inviting(t)
	for _, m := range []protocol.Message{&protocol.Services{Request: 1}, &protocol.Join{Request: 1, Secret: protocol.InviteSecret{1}, MachineName: "x"}} {
		session, control := open(t, r, newKey(t), protocol.IntentJoin)
		if err := control.Write(m); err != nil {
			t.Fatal(err)
		}
		<-session.Done()
		var ended *mux.Error
		if err := session.Err(); !errors.As(err, &ended) || ended.Code != protocol.CodeInvitation || !ended.Remote {
			t.Errorf("%T: got %v", m, err)
		}
	}
}

func TestFailedJoinsSlowTheSourceDown(t *testing.T) {
	_, s := inviting(t)
	i := invite(t, s, "Ada", false)
	if err := s.Withdraw(t.Context(), i.ID); err != nil {
		t.Fatal(err)
	}
	for range 12 {
		_, err := join(t, machine(t), i.Shell, "laptop")
		var e *core.Error
		if errors.As(err, &e) && strings.Contains(e.Message, "too many failed attempts") {
			return
		}
	}
	t.Fatal("the server never asked to wait")
}

func TestInviteRefusesWhatWouldConfuse(t *testing.T) {
	_, s := inviting(t)
	ctx := t.Context()
	i := invite(t, s, " Ada ", false)
	if i.Person != "Ada" || time.Until(i.Expires) > server.DefaultValidity || time.Until(i.Expires) < server.DefaultValidity-time.Minute {
		t.Fatalf("got %+v", i.Invitation)
	}
	for code, r := range map[output.Code][]server.Request{
		output.CodeInvalidRequest: {{Person: "Ada"}, {Person: ""}, {Person: "a\nb"}, {Person: "Bob", Validity: time.Second}, {Person: "Bob", Validity: 31 * 24 * time.Hour}},
		output.CodeNotFound:       {{Person: "Bob", Another: true}, {Person: "Ada", Another: true}},
	} {
		for _, r := range r {
			_, err := s.Invite(ctx, r)
			wantCode(t, err, code)
		}
	}
	mustJoin(t, machine(t), i.Shell, "laptop")
	_, err := s.Invite(ctx, server.Request{Person: "Ada"})
	wantCode(t, err, output.CodeInvalidRequest)
}

func TestParseInvitation(t *testing.T) {
	_, s := inviting(t)
	i := invite(t, s, "Ada", false)
	for _, text := range []string{i.Shell, i.PowerShell} {
		if _, err := client.ParseInvitation(text); err != nil {
			t.Error(err)
		}
		_, token, _ := strings.Cut(text, "qrelay join ")
		token = strings.Trim(token, "'")
		cut := token[:len(token)-5]
		_, err := client.ParseInvitation(cut)
		wantCode(t, err, output.CodeUsage)
		if strings.Contains(err.Error(), cut[10:]) {
			t.Error("the error repeats the invitation")
		}
	}
}
