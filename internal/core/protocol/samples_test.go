package protocol

import (
	"bytes"
	"testing"
)

// testKey makes a key from a fixed seed, so encodings are the same in every run.
func testKey(t testing.TB, seed byte) PrivateKey {
	t.Helper()
	k, err := ParsePrivateKey(append([]byte{0, 1}, bytes.Repeat([]byte{seed}, 32)...))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func must[T any](t testing.TB) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func filled(seed byte) (out [32]byte) {
	copy(out[:], bytes.Repeat([]byte{seed}, 32))
	return out
}

func testGrant(t testing.TB) Signed {
	owner, guest := testKey(t, 1), testKey(t, 2)
	return must[Signed](t)(SignGrant(Grant{ID: GrantID{1, 2, 3}, Owner: owner.Public().Machine(), Service: "ssh",
		Member: guest.Public().Member(), Machine: guest.Public().Machine(), Created: 1700000000}, owner))
}

func testEndorsement(t testing.TB, root, signer PrivateKey, machine PublicKey) Signed {
	return must[Signed](t)(SignEndorsement(Endorsement{Member: root.Public().Member(), Signer: signer.Public().Machine(),
		Machine: machine, Created: 1700000000}, signer))
}

func accessAsk(change func(*AccessAsk)) *AccessAsk {
	m := &AccessAsk{Request: 8, Access: AccessID{7, 8, 9}, Asked: filled(11), For: filled(12), Service: "ssh", Reason: "Backups für Mai"}
	change(m)
	return m
}

func accessSeen(state AccessState, ended uint64) *AccessSeen {
	return &AccessSeen{Access: AccessID{7, 8, 9}, Asker: AccessPerson{filled(13), "Anna"}, Asked: AccessPerson{filled(11), "Jörg"},
		For: AccessPerson{filled(12), "Eve"}, Service: "ssh", Reason: "Backups für Mai", State: state,
		Created: 1700000000, Expires: 1702592000, Ended: ended}
}

// samples holds one filled message of every type.
func samples(t testing.TB) map[string]Message {
	first, second := testKey(t, 1), testKey(t, 2)
	link := testEndorsement(t, first, first, second.Public())
	grant := testGrant(t)
	identity := must[[]byte](t)(EncodeIdentity(Identity{Key: second.Public(),
		Proof: MemberProof{Root: first.Public(), Links: []Signed{link}}, Intent: IntentLogin, Release: "0.1.0"}))
	return map[string]Message{
		"hello": &Hello{Versions: Range{1, 3}, Suites: []Suite{SuiteV1, 9}, Random: filled(3), X25519: filled(4),
			MLKEM: bytes.Repeat([]byte{5}, MLKEMKeySize)},
		"hello-reply": &HelloReply{Version: 1, Suite: SuiteV1, Random: filled(6), X25519: filled(7),
			MLKEM: bytes.Repeat([]byte{8}, MLKEMCiphertextSize)},
		"auth": &Auth{Identity: identity, Signature: second.Sign("test", identity), Finished: filled(9)},
		"reject": &Reject{Code: CodeVersion, Versions: Range{2, 4}, NeededRelease: "0.2.0",
			RetryAfter: 30},
		"open-service": &OpenService{Target: first.Public().Machine(), Service: "ssh", From: second.Public().Machine()},
		"ok":           &OK{Request: 7},
		"failed":       &Failed{Request: 7, Code: CodeRefused},
		"welcome": &Welcome{Relay: "Example relay", Operator: "Jörg", Release: "0.1.0", Member: first.Public().Member(),
			MemberName: "Anna", MachineName: "laptop", MaxStreams: 256, OperatorMember: second.Public().Member()},
		"welcome-needed": &Welcome{Relay: "Example relay", Operator: "Anna", Release: "0.3.0", Member: first.Public().Member(),
			MemberName: "Anna", MachineName: "laptop", MaxStreams: 256, NeededRelease: "0.2.0"},
		"welcome-history": &Welcome{Relay: "Example relay", Operator: "Anna", Release: "0.3.0", Member: first.Public().Member(),
			MemberName: "Anna", MachineName: "laptop", MaxStreams: 256, HistoryDays: 30},
		"join":         &Join{Request: 1, Secret: filled(10), MachineName: "laptop"},
		"joined":       &Joined{Request: 1, Member: first.Public().Member(), Waiting: true},
		"synced":       &Synced{},
		"member-seen":  &MemberSeen{Root: first.Public(), Name: "Anna"},
		"member-gone":  &MemberGone{Member: first.Public().Member()},
		"machine-seen": &MachineSeen{Member: first.Public().Member(), Key: second.Public(), Name: "server", Online: true, Links: []Signed{link}},
		"machine-gone": &MachineGone{Machine: second.Public().Machine()},
		"services":     &Services{Request: 2, Names: []string{"ssh", "web"}},
		"grant-put":    &GrantPut{Request: 3, Grant: grant},
		"grant-seen":   &GrantSeen{Owner: first.Public(), Grant: grant},
		"grant-revoke": &GrantRevoke{Request: 4, Grant: GrantID{1, 2, 3}},
		"grant-gone":   &GrantGone{Grant: GrantID{1, 2, 3}, ByOperator: true},
		"endorse-request": &EndorseRequest{Machine: second.Public(),
			Name: "server"},
		"endorse": &Endorse{Request: 5, Endorsement: link},
		"leave":   &Leave{Request: 6, Machine: second.Public().Machine()},
		"group-seen": &GroupSeen{Group: GroupID{4, 5, 6}, Name: "Family",
			Members: []MemberID{first.Public().Member(), second.Public().Member()}},
		"group-gone":        &GroupGone{Group: GroupID{4, 5, 6}},
		"access-ask":        accessAsk(func(*AccessAsk) {}),
		"access-ask-short":  accessAsk(func(m *AccessAsk) { m.Reason = "" }),
		"access-end":        &AccessEnd{Request: 9, Access: AccessID{7, 8, 9}, State: AccessDeclined},
		"access-seen":       accessSeen(AccessOpen, 0),
		"access-seen-ended": accessSeen(AccessFulfilled, 1700000060),
		"access-gone":       &AccessGone{Access: AccessID{7, 8, 9}},
	}
}

// frameSamples holds one frame of every type.
func frameSamples() map[string]Frame {
	return map[string]Frame{
		"frame-open":     {Type: FrameOpen, Stream: 1, Kind: KindTCP, Payload: []byte("open")},
		"frame-data":     {Type: FrameData, Stream: 1, Payload: []byte("data")},
		"frame-window":   {Type: FrameWindow, Stream: 1, Credit: 65536},
		"frame-fin":      {Type: FrameFin, Stream: 1},
		"frame-reset":    {Type: FrameReset, Stream: 2, Code: CodeRefused},
		"frame-ping":     {Type: FramePing, Token: 42},
		"frame-pong":     {Type: FramePong, Token: 42},
		"frame-go-away":  {Type: FrameGoAway, Code: CodeShutdown, Last: 9},
		"frame-datagram": {Type: FrameDatagram, Stream: 3, Payload: []byte("packet")},
	}
}
