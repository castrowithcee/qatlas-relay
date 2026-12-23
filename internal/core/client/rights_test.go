package client_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// party is a machine in a relay with its running client.
type party struct {
	*client.Client
	t     *testing.T
	store *state.Store
	key   protocol.PrivateKey
	stop  func()
	// versions are those of an older release, if set.
	versions protocol.Range
}

// partner joins a machine to the relay of s, runs its client and shares ssh there.
func partner(t *testing.T, s *server.Server, person, name string, another bool) *party {
	t.Helper()
	p := &party{t: t, store: machine(t)}
	mustJoin(t, p.store, invite(t, s, person, another).Shell, name)
	if _, err := shares.Add(t.Context(), p.store, shares.Share{Name: "ssh", Target: "22"}); err != nil {
		t.Fatal(err)
	}
	key, err := client.MachineKey(t.Context(), p.store)
	if err != nil {
		t.Fatal(err)
	}
	p.key = key
	p.start()
	return p
}

func (p *party) start() {
	p.t.Helper()
	r, _, err := client.LoadRelay(p.t.Context(), p.store)
	if err != nil {
		p.t.Fatal(err)
	}
	p.Client = client.New(r, p.key, "v0.1.0")
	p.SetPause(briefly)
	if p.versions != (protocol.Range{}) {
		p.SetVersions(p.versions)
	}
	p.Store = p.store
	p.Names = func(ctx context.Context) ([]string, error) { return shares.Names(ctx, p.store) }
	p.Streams = (&shares.Host{Store: p.store, Local: e2e.Local{Key: p.key, Release: "v0.1.0"}, Proof: p.Proof, Allow: p.Allow}).Serve
	p.stop = run(p.t, p.Client)
	waitPhase(p.t, p.Client, client.Connected)
}

func (p *party) relay() client.Relay {
	p.t.Helper()
	r, _, err := client.LoadRelay(p.t.Context(), p.store)
	if err != nil {
		p.t.Fatal(err)
	}
	return r
}

func (p *party) rights() client.Rights {
	p.t.Helper()
	r, err := p.Rights(p.t.Context())
	if err != nil {
		p.t.Fatal(err)
	}
	return r
}

func (p *party) give(r client.GiveRequest) client.Right {
	p.t.Helper()
	r.Service = "ssh"
	right, err := p.Give(p.t.Context(), r)
	if err != nil {
		p.t.Fatal(err)
	}
	return right
}

// lets reports whether p lets a machine in that proves to belong to the person whose first machine has root.
func (p *party) lets(machine, root protocol.PrivateKey) bool {
	p.t.Helper()
	ok, err := p.Allow(p.t.Context(), e2e.Peer{Machine: machine.Public().Machine(), Member: root.Public().Member()}, "ssh")
	if err != nil {
		p.t.Fatal(err)
	}
	return ok
}

func (p *party) waitRights(what string, ok func(client.Rights) bool) client.Rights {
	p.t.Helper()
	testwait.Until(p.t, wait, what, func() bool { return ok(p.rights()) })
	return p.rights()
}

// waitName waits until p has stored the name of the person of other, which happens in the background after a right.
func (p *party) waitName(other *party, name string) {
	p.t.Helper()
	member := other.key.Public().Member()
	testwait.Until(p.t, wait, "the name "+name+" to be stored", func() bool {
		var n int
		if err := p.store.SQL().QueryRowContext(p.t.Context(), "SELECT count(*) FROM contact_names WHERE contact = ? AND name = ?",
			member[:], name).Scan(&n); err != nil {
			p.t.Fatal(err)
		}
		return n > 0
	})
}

func received(n int) func(client.Rights) bool {
	return func(r client.Rights) bool { return len(r.Received) == n }
}

func TestOwnerGivesARight(t *testing.T) {
	_, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	if r := ada.rights(); len(r.Given)+len(r.Received) != 0 || ada.lets(bob.key, bob.key) {
		t.Fatalf("there is a right already: %+v", r)
	}

	contact := bob.rights()
	given := ada.give(client.GiveRequest{Person: contact.Contact})
	want := client.Party{Name: "Bob", Code: contact.Code}
	if given.Person != want || given.Machine != nil || given.Unknown || given.Service != "ssh" {
		t.Fatalf("got %+v", given)
	}
	// It holds at once, without a comparison, and in this direction only.
	if !ada.lets(bob.key, bob.key) || bob.lets(ada.key, ada.key) {
		t.Fatal("the right does not hold in the one direction alone")
	}
	if again := ada.give(client.GiveRequest{Person: "Bob"}); again.ID != given.ID || len(ada.rights().Given) != 1 {
		t.Fatalf("the same right again is another one: %+v", again)
	}
	if err := ada.Revoke(t.Context(), given.ID[:8]); err != nil {
		t.Fatal(err)
	}
	if ada.lets(bob.key, bob.key) {
		t.Fatal("a right that was taken back still holds")
	}
	bob.waitRights("the right to go", received(0))
	wantCode(t, ada.Revoke(t.Context(), given.ID), output.CodeNotFound)
}

func TestWhoSeesARight(t *testing.T) {
	_, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	given := ada.give(client.GiveRequest{Person: bob.rights().Contact})
	got := bob.waitRights("Bob to learn of the right", received(1)).Received[0]
	if got.Person != (client.Party{Name: "Ada", Code: ada.rights().Code}) || got.Machine == nil || got.Machine.Name != "tower" ||
		got.Machine.Code != ada.key.Public().Machine().SecurityCode() || got.ID != given.ID {
		t.Fatalf("got %+v with %+v", got, got.Machine)
	}
	if r := bob.rights(); len(r.Given) != 0 || len(ada.rights().Received) != 0 {
		t.Fatalf("got %+v", r)
	}

	list, err := s.Rights(t.Context())
	if err != nil || len(list) != 1 || list[0].Owner != "Ada" || list[0].OwnerMachine != "tower" || list[0].Person != "Bob" || list[0].Machine != "" {
		t.Fatalf("got %+v, err %v", list, err)
	}
}

func TestComparedCodes(t *testing.T) {
	_, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	ada.give(client.GiveRequest{Person: bob.rights().Contact})
	bob.waitRights("the right", received(1))

	_, err := ada.Compared(t.Context(), "AAAAA-AAAAA-AAAAA-AAAAA-AAAAA")
	wantCode(t, err, output.CodeNotFound)
	code := strings.ToLower(strings.ReplaceAll(bob.rights().Code, "-", ""))
	if p, err := ada.Compared(t.Context(), code); err != nil || !p.Compared || p.Name != "Bob" {
		t.Fatalf("got %+v, err %v", p, err)
	}
	if _, err := bob.Compared(t.Context(), bob.rights().Received[0].Machine.Code); err != nil {
		t.Fatal(err)
	}
	if !ada.rights().Given[0].Person.Compared {
		t.Fatal("Ada forgot the comparison")
	}
	if r := bob.rights().Received[0]; r.Person.Compared || !r.Machine.Compared {
		t.Fatalf("got %+v with %+v", r, r.Machine)
	}
	// It outlives the connection and the process.
	ada.stop()
	if r := ada.rights(); r.Contact != "" || len(r.Given) != 1 || !r.Given[0].Person.Compared || r.Given[0].Person.Name != "Bob" {
		t.Fatalf("got %+v", r)
	}
	_, err = ada.Give(t.Context(), client.GiveRequest{Service: "ssh", Person: "Bob"})
	wantCode(t, err, output.CodeUnreachable)
	ada.start()
	if !ada.rights().Given[0].Person.Compared {
		t.Fatal("Ada forgot the comparison")
	}
}

func TestOperatorTakesARightButGivesNone(t *testing.T) {
	r, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	bob.give(client.GiveRequest{Person: ada.rights().Contact})
	right := ada.give(client.GiveRequest{Person: bob.rights().Contact})
	wantCode(t, s.EndRight(t.Context(), right.ID[:7]), output.CodeNotFound)
	ada.stop() // it learns of the end with its next connection
	if err := s.EndRight(t.Context(), right.ID); err != nil {
		t.Fatal(err)
	}
	wantCode(t, s.EndRight(t.Context(), right.ID), output.CodeNotFound)
	bob.waitRights("the right to go", received(0))
	if !ada.lets(bob.key, bob.key) {
		t.Fatal("the right ended before its owner could know")
	}
	ada.start()
	if ada.lets(bob.key, bob.key) {
		t.Fatal("the right that the operator took still holds")
	}
	ada.waitRights("the right to go", func(r client.Rights) bool { return len(r.Given) == 0 })

	// A right that the server made up, or that it signed itself, opens nothing.
	forged := func(signer protocol.PrivateKey, id byte) string {
		t.Helper()
		g, owner := protocol.Grant{ID: protocol.GrantID{id}, Owner: signer.Public().Machine(), Service: "ssh", Member: bob.key.Public().Member(), Created: 1},
			ada.key.Public().Machine()
		signed, err := protocol.SignGrant(g, signer)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.store.SQL().Exec("INSERT INTO grants (id, owner, service, member, body, signature, created) VALUES (?, ?, 'ssh', ?, ?, ?, 1)",
			g.ID[:], owner[:], g.Member[:], signed.Body, signed.Signature); err != nil {
			t.Fatal(err)
		}
		return g.ID.String()
	}
	forged(newKey(t), 1)
	// An old right that was taken back on the owner's side is as good as none, even with its signature.
	old := forged(ada.key, 2)
	ada.stop()
	ada.start()
	testwait.Until(t, wait, "the owner to end the right it does not know", func() bool {
		list, err := s.Rights(t.Context())
		return err == nil && !slices.ContainsFunc(list, func(r server.Right) bool { return r.ID == old })
	})
	if ada.lets(bob.key, bob.key) || len(ada.rights().Given) != 0 {
		t.Fatal("the server opened the machine")
	}
	bob.waitRights("the old right to go", received(0))
}

func TestRightsOfSeveralMachines(t *testing.T) {
	_, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	all := ada.give(client.GiveRequest{Person: bob.rights().Contact})
	phone := partner(t, s, "Bob", "phone", true)

	// A machine that waits uses no right of its person, gives none and has no contact text.
	if r := phone.rights(); len(r.Received) != 0 || r.Contact != "" || phone.Proof().Root != (protocol.PublicKey{}) {
		t.Fatalf("got %+v", r)
	}
	_, err := phone.Give(t.Context(), client.GiveRequest{Service: "ssh", Person: "Ada"})
	wantCode(t, err, output.CodeInvalidRequest)
	if ada.lets(phone.key, phone.key) {
		t.Fatal("a waiting machine uses a right")
	}
	waiting := phone.key.Public().Machine().SecurityCode()
	_, err = ada.Give(t.Context(), client.GiveRequest{Service: "ssh", Person: "Bob", Only: true, Machine: waiting})
	wantCode(t, err, output.CodeNotFound)

	testwait.Until(t, wait, "the request", func() bool { return len(bob.Status().Machines) == 2 })
	if err := bob.Confirm(t.Context(), waiting); err != nil {
		t.Fatal(err)
	}
	phone.waitRights("the right of the person", received(1))
	proof := phone.Proof()
	if member, err := proof.Verify(phone.key.Public()); err != nil || member != bob.key.Public().Member() || !ada.lets(phone.key, bob.key) {
		t.Fatalf("the confirmed machine does not use the right, err %v", err)
	}

	if err := ada.Revoke(t.Context(), all.ID); err != nil {
		t.Fatal(err)
	}
	only := ada.give(client.GiveRequest{Person: phone.rights().Contact, Only: true})
	if only.Machine == nil || only.Machine.Name != "phone" || ada.lets(bob.key, bob.key) || !ada.lets(phone.key, bob.key) {
		t.Fatalf("got %+v", only)
	}
	bob.waitRights("the right of the laptop to go", received(0))
	phone.waitRights("the right of the phone", received(1))
	// The owner sees no other machine of the person than the one with the right.
	testwait.Until(t, wait, "Ada to see the laptop no more", func() bool { return !ada.Sees(bob.key.Public().Machine()) })
	_, err = ada.Give(t.Context(), client.GiveRequest{Service: "ssh", Person: "Bob", Only: true, Machine: "laptop"})
	wantCode(t, err, output.CodeNotFound)
	ada.give(client.GiveRequest{Person: "Bob"})
	testwait.Until(t, wait, "Ada to see the laptop again", func() bool { return ada.Sees(bob.key.Public().Machine()) })
	if named := ada.give(client.GiveRequest{Person: bob.rights().Code, Only: true, Machine: "laptop"}); named.Machine.Name != "laptop" {
		t.Fatalf("got %+v", named)
	}
}

// A right that was taken back while the server was away ends there too, and one the server lost comes back.
func TestOwnerDecidesAfterTheServerWasAway(t *testing.T) {
	r, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	first := ada.give(client.GiveRequest{Person: bob.rights().Contact})
	kept := ada.give(client.GiveRequest{Person: bob.rights().Contact, Only: true})
	r.stop()
	if err := ada.Revoke(t.Context(), first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.SQL().Exec("DELETE FROM grants WHERE machine IS NOT NULL"); err != nil {
		t.Fatal(err)
	}
	r.start()
	bob.waitRights("only the kept right", func(r client.Rights) bool { return len(r.Received) == 1 && r.Received[0].ID == kept.ID })
	ada.waitRights("the server to take the right", func(r client.Rights) bool { return len(r.Given) == 1 && !r.Given[0].Unknown })
}

func TestWhomARightGoesTo(t *testing.T) {
	r, s := inviting(t)
	ada, bob := partner(t, s, "Ada", "tower", false), partner(t, s, "Bob", "laptop", false)
	give := func(g client.GiveRequest, code output.Code) error {
		t.Helper()
		_, err := ada.Give(t.Context(), g)
		wantCode(t, err, code)
		return err
	}
	contact, stranger := bob.rights().Contact, newKey(t).Public()
	give(client.GiveRequest{Service: "web", Person: contact}, output.CodeNotFound)
	give(client.GiveRequest{Service: "ssh", Person: contact[:len(contact)-3]}, output.CodeUsage)
	// Nothing tells who else is a member.
	if err := give(client.GiveRequest{Service: "ssh", Person: "Bob"}, output.CodeNotFound); strings.Contains(err.Error(), "Bob") {
		t.Errorf("got %v", err)
	}
	give(client.GiveRequest{Service: "ssh", Person: protocol.Contact{Member: stranger.Member(), Machine: stranger.Machine()}.Encode()}, output.CodeNotFound)
	give(client.GiveRequest{Service: "ssh", Person: protocol.Contact{Member: bob.key.Public().Member(), Machine: stranger.Machine()}.Encode(), Only: true},
		output.CodeNotFound)
	if got := ada.rights(); len(got.Given) != 0 {
		t.Fatalf("a refused right stays: %+v", got.Given)
	}

	// Another person under a known name stands out, and the name alone does not choose them.
	ada.give(client.GiveRequest{Person: contact})
	ada.waitName(bob, "Bob")
	if _, err := r.store.SQL().Exec("UPDATE members SET name = 'Robert' WHERE name = 'Bob'"); err != nil {
		t.Fatal(err)
	}
	eve := partner(t, s, "Bob", "laptop", false)
	second := ada.give(client.GiveRequest{Person: eve.rights().Contact})
	if !second.Person.Suspicious {
		t.Fatalf("got %+v", second)
	}
	give(client.GiveRequest{Service: "ssh", Person: "Bob"}, output.CodeInvalidRequest)
	if _, err := ada.Compared(t.Context(), eve.rights().Code); err != nil {
		t.Fatal(err)
	}
	if again := ada.give(client.GiveRequest{Person: "Bob"}); again.ID != second.ID || again.Person.Suspicious {
		t.Fatalf("got %+v", again)
	}
}

// The server trusts no client: only the machine itself gives its rights and takes them back.
func TestServerChecksTheRight(t *testing.T) {
	r, s := inviting(t)
	ada, bob := newKey(t), newKey(t)
	for name, key := range map[string]protocol.PrivateKey{"Ada": ada, "Bob": bob} {
		if err := server.Admit(t.Context(), r.store, key.Public(), name, "laptop"); err != nil {
			t.Fatal(err)
		}
	}
	store := machine(t)
	mustJoin(t, store, invite(t, s, "Bob", true).Shell, "phone")
	phone, err := client.MachineKey(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	put := func(signer protocol.PrivateKey, id byte, member protocol.MemberID, only protocol.MachineID) protocol.Message {
		signed, err := protocol.SignGrant(protocol.Grant{ID: protocol.GrantID{id}, Owner: signer.Public().Machine(), Service: "ssh",
			Member: member, Machine: only, Created: 1}, signer)
		if err != nil {
			t.Fatal(err)
		}
		return &protocol.GrantPut{Request: 7, Grant: signed}
	}
	revoke := &protocol.GrantRevoke{Request: 7, Grant: protocol.GrantID{1}}
	toBob, all := bob.Public().Member(), protocol.MachineID{}
	for _, c := range []struct {
		name   string
		sender protocol.PrivateKey
		m      protocol.Message
		want   protocol.Code
	}{
		{"a right of another machine", bob, put(ada, 1, toBob, all), protocol.CodeRefused},
		{"a waiting machine", phone, put(phone, 1, ada.Public().Member(), all), protocol.CodeRefused},
		{"for nobody", ada, put(ada, 1, newKey(t).Public().Member(), all), protocol.CodeRefused},
		{"for a waiting machine", ada, put(ada, 1, toBob, phone.Public().Machine()), protocol.CodeRefused},
		{"for a machine of somebody else", ada, put(ada, 1, toBob, ada.Public().Machine()), protocol.CodeRefused},
		{"the right one", ada, put(ada, 1, toBob, bob.Public().Machine()), 0},
		{"the same again", ada, put(ada, 1, toBob, bob.Public().Machine()), 0},
		{"a taken ID", bob, put(bob, 1, ada.Public().Member(), all), protocol.CodeRefused},
		{"taken back by the other side", bob, revoke, protocol.CodeRefused},
		{"taken back", ada, revoke, 0},
		{"taken back twice", ada, revoke, 0},
		{"given again after that", ada, put(ada, 1, toBob, bob.Public().Machine()), protocol.CodeRefused},
	} {
		if got := request(t, r, c.sender, c.m); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// A server cannot count a machine to another person later, whose contact text would then go round.
func TestPersonOfAMachineStays(t *testing.T) {
	r, s := inviting(t)
	ada := partner(t, s, "Ada", "tower", false)
	ada.stop()
	other := newKey(t)
	if err := server.Admit(t.Context(), r.store, other.Public(), "Eve", "laptop"); err != nil {
		t.Fatal(err)
	}
	eve, tower := other.Public().Member(), ada.key.Public().Machine()
	if _, err := r.store.SQL().Exec("UPDATE machines SET member = ? WHERE id = ?", eve[:], tower[:]); err != nil {
		t.Fatal(err)
	}
	relay, _, err := client.LoadRelay(t.Context(), ada.store)
	if err != nil || relay.Member != ada.key.Public().Member() {
		t.Fatalf("got %+v, err %v", relay, err)
	}
	c := client.New(relay, ada.key, "v0.1.0")
	c.SetPause(once)
	run(t, c)
	wantProblem(t, c, client.Unreachable)
}
