package protocol

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// readVectors reads the encodings that a version added. Once a release speaks it, a changed line breaks that release
// and a new encoding needs a new version.
func readVectors(t *testing.T, version Version) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile(fmt.Sprintf("testdata/vectors-v%d.txt", version))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
		if name, value, ok := strings.Cut(line, " "); ok && name != "#" {
			b, err := hex.DecodeString(value)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			out[name] = b
		}
	}
	return out
}

func checkVector(t *testing.T, vectors map[string][]byte, name string, got []byte) {
	t.Helper()
	if want, ok := vectors[name]; !ok || !bytes.Equal(got, want) {
		t.Errorf("encoding differs from the vector, got:\n%s %x", name, got)
	}
}

func TestMessageVectors(t *testing.T) {
	covered := map[Type]bool{}
	for name, m := range samples(t) {
		covered[m.Type()] = true
		got, err := Encode(m)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		checkVector(t, readVectors(t, Since(m.Type())), name, got)
		back, err := Decode(got)
		if err != nil || !reflect.DeepEqual(back, m) {
			t.Errorf("%s: decoded %+v, want %+v, err %v", name, back, m, err)
		}
	}
	for typ, empty := range messages {
		if !covered[typ] || empty().Type() != typ {
			t.Errorf("message type %d: sample %v, type %d", typ, covered[typ], empty().Type())
		}
	}
}

func TestFrameVectors(t *testing.T) {
	vectors := readVectors(t, 1)
	covered := 0
	for name, f := range frameSamples() {
		got, err := AppendFrame(nil, f)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		checkVector(t, vectors, name, got)
		back, err := ParseFrame(got)
		if err != nil || !reflect.DeepEqual(back, f) {
			t.Errorf("%s: parsed %+v, want %+v, err %v", name, back, f, err)
		}
		covered++
	}
	if covered != int(FrameDatagram) {
		t.Errorf("%d frame types covered, want %d", covered, FrameDatagram)
	}
}

func TestCheckVectors(t *testing.T) {
	vectors := readVectors(t, CheckVersion)
	frame, err := AppendFrame(nil, Frame{Type: FrameOpen, Stream: 1, Kind: KindCheck, Payload: []byte("open")})
	if err != nil {
		t.Fatal(err)
	}
	checkVector(t, vectors, "frame-open-check", frame)
	checkVector(t, vectors, "stream-prologue-check", StreamPrologue(KindCheck, testKey(t, 1).Public().Machine(), "ssh"))
}

func TestIdentityVectors(t *testing.T) {
	vectors := readVectors(t, 1)
	key := testKey(t, 1).Public()
	machine, member := key.Machine(), key.Member()
	checkVector(t, vectors, "key", key.Encode())
	checkVector(t, vectors, "machine-id", machine[:])
	checkVector(t, vectors, "member-id", member[:])
	checkVector(t, vectors, "member-code", []byte(member.SecurityCode()))
	checkVector(t, vectors, "stream-prologue", StreamPrologue(KindTCP, machine, "ssh"))
	if machine.SecurityCode() == member.SecurityCode() || len(member.SecurityCode()) != 29 {
		t.Errorf("codes %s and %s", machine.SecurityCode(), member.SecurityCode())
	}
	invite := Invite{Address: "https://relay.example.com/path", ServerKey: key, Secret: filled(10)}
	checkVector(t, vectors, "invite", []byte(must[string](t)(invite.Encode())))
}

func TestNegotiate(t *testing.T) {
	cases := []struct {
		local, remote Range
		want          Version
		remoteOld     bool
	}{
		{Range{1, 1}, Range{1, 1}, 1, false},
		{Range{1, 3}, Range{2, 5}, 3, false},
		{Range{2, 5}, Range{1, 3}, 3, false},
		{Range{1, 9}, Range{4, 4}, 4, false},
		{Range{3, 4}, Range{1, 2}, 0, true},
		{Range{1, 2}, Range{3, 4}, 0, false},
	}
	for _, c := range cases {
		got, err := Negotiate(c.local, c.remote)
		var mismatch *VersionError
		if got != c.want || (c.want == 0) != errors.As(err, &mismatch) {
			t.Errorf("%v with %v: %d, %v", c.local, c.remote, got, err)
		}
		if mismatch != nil && mismatch.RemoteTooOld() != c.remoteOld {
			t.Errorf("%v with %v: wrong side to update: %v", c.local, c.remote, err)
		}
	}
	for _, bad := range []Range{{0, 1}, {2, 1}, {}} {
		if _, err := Negotiate(Supported, bad); !errors.Is(err, ErrMalformed) {
			t.Errorf("range %v: %v", bad, err)
		}
	}
}

func TestRejectVersionNamesRelease(t *testing.T) {
	old := RejectVersion(Range{1, 4}, &VersionError{Local: Range{1, 4}, Remote: Range{0, 0}})
	if old.Code != CodeVersion || old.NeededRelease != FirstRelease(1) || old.NeededRelease == "" {
		t.Errorf("old peer: %+v", old)
	}
	if r := RejectVersion(Range{1, 1}, &VersionError{Local: Range{1, 1}, Remote: Range{2, 2}}); r.NeededRelease != "" {
		t.Errorf("new peer: %+v", r)
	}
	for v := Supported.Min; v <= Supported.Max; v++ {
		if FirstRelease(v) == "" {
			t.Errorf("version %d has no release", v)
		}
	}
}

func TestDecodeRules(t *testing.T) {
	cases := []struct {
		name, hex string
		want      string // part of the error; empty when the data is fine
	}{
		{"optional unknown field", "0080" + "01000400000007" + "c80001ff", ""},
		{"required unknown field", "0080" + "01000400000007" + "020001ff", "unknown and required"},
		{"missing field", "0080", "want 4 to 4"},
		{"wrong size", "0080" + "0100020007", "want 4 to 4"},
		{"zero value", "0080" + "01000400000000", "zero value"},
		{"empty field", "0080" + "010000", "is empty"},
		{"repeated field", "0080" + "01000400000007" + "01000400000007", "out of order"},
		{"cut header", "0080" + "0100", "truncated"},
		{"cut value", "0080" + "010004000000", "truncated"},
		{"no type", "00", "message of 1 bytes"},
		{"flag out of range", "008e" + "01001001020300000000000000000000000000" + "02000102", "flag 2"},
		{"escape sequence in a name", "008a" + "01000400000001" + "02000400021b5b", "name"},
		{"cut list entry", "008a" + "01000400000001" + "020003000573", "truncated entry"},
		{"leave without target", "0091" + "01000400000001", "either"},
		{"unknown state", "0095" + "01000400000001" + "0200100102030000000000000000000000000" + "0" + "0300020005", "state 5"},
		{"open is no end", "0095" + "01000400000001" + "02001001020300000000000000000000000000" + "0300020001", "state 1"},
	}
	for _, c := range cases {
		b, err := hex.DecodeString(c.hex)
		if err != nil {
			t.Fatal(c.name, err)
		}
		_, err = Decode(b)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (!errors.Is(err, ErrMalformed) || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: want %q, got %v", c.name, c.want, err)
		}
	}
	var unknown *UnknownTypeError
	if _, err := Decode([]byte{0x7f, 0xff}); !errors.As(err, &unknown) || unknown.Type != 0x7fff {
		t.Errorf("unknown type: %v", err)
	}
}

func TestEncodeRefusesInvalid(t *testing.T) {
	for name, m := range map[string]Message{
		"missing number": &OK{},
		"long name":      &MemberSeen{Root: testKey(t, 1).Public(), Name: strings.Repeat("a", MaxName+1)},
		"control char":   &MemberSeen{Root: testKey(t, 1).Public(), Name: "a\nb"},
		"bidi override":  &MemberSeen{Root: testKey(t, 1).Public(), Name: "a‮b"},
		"empty entry":    &Services{Request: 1, Names: []string{""}},
		"too many":       &Services{Request: 1, Names: make([]string, MaxServices+1)},
		"both targets":   &Leave{Request: 1, Machine: filled(1), Person: true},
		"missing grant":  &GrantPut{Request: 1},
		"long reason":    accessAsk(func(m *AccessAsk) { m.Reason = strings.Repeat("a", MaxReason+1) }),
		"reason lines":   accessAsk(func(m *AccessAsk) { m.Reason = "a\nb" }),
		"escape reason":  accessAsk(func(m *AccessAsk) { m.Reason = "a\x1b[2Jb" }),
		"reason no text": accessAsk(func(m *AccessAsk) { m.Reason = "a\xff" }),
		"long service":   accessAsk(func(m *AccessAsk) { m.Service = strings.Repeat("a", MaxName+1) }),
		"bidi service":   accessAsk(func(m *AccessAsk) { m.Service = "a\u202eb" }),
		"no service":     accessAsk(func(m *AccessAsk) { m.Service = "" }),
		"nobody asked":   accessAsk(func(m *AccessAsk) { m.Asked = MemberID{} }),
		"open but ended": accessSeen(AccessOpen, 1),
		"without an end": accessSeen(AccessDeclined, 0),
	} {
		if b, err := Encode(m); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %x, %v", name, b, err)
		}
	}
}

func TestParseFrameRefusesInvalid(t *testing.T) {
	big := append([]byte{2, 0, 0, 0, 1}, make([]byte, MaxFramePayload+1)...)
	for name, b := range map[string][]byte{
		"short":               {1, 0, 0, 0},
		"unknown type":        {10, 0, 0, 0, 1},
		"type zero":           {0, 0, 0, 0, 1},
		"data on the link":    {2, 0, 0, 0, 0, 1},
		"ping on a stream":    {6, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1},
		"open without kind":   {1, 0, 0, 0, 1},
		"empty data":          {2, 0, 0, 0, 1},
		"window of zero":      {3, 0, 0, 0, 1, 0, 0, 0, 0},
		"fin with content":    {4, 0, 0, 0, 1, 1},
		"reset without code":  {5, 0, 0, 0, 1, 0, 0},
		"payload over limits": big,
	} {
		if f, err := ParseFrame(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %+v, %v", name, f, err)
		}
	}
}

func TestGrant(t *testing.T) {
	owner, guest, other := testKey(t, 1).Public(), testKey(t, 2).Public(), testKey(t, 3)
	s := testGrant(t)
	g, err := OpenGrant(s, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Allows(guest.Member(), guest.Machine(), "ssh") {
		t.Error("grant does not allow what it names")
	}
	if g.Allows(guest.Member(), guest.Machine(), "web") || g.Allows(guest.Member(), other.Public().Machine(), "ssh") ||
		g.Allows(owner.Member(), guest.Machine(), "ssh") {
		t.Error("grant allows more than it names")
	}
	g.Machine = MachineID{}
	if !g.Allows(guest.Member(), other.Public().Machine(), "ssh") {
		t.Error("grant without a machine does not cover all machines of the member")
	}
	if _, err := SignGrant(g, other); !errors.Is(err, ErrUntrusted) {
		t.Errorf("another machine signed the grant: %v", err)
	}
	forged := must[Signed](t)(sign(&g, labelGrant, other))
	if _, err := OpenGrant(forged, owner); !errors.Is(err, ErrUntrusted) {
		t.Errorf("forged grant: %v", err)
	}
	if _, err := OpenGrant(forged, other.Public()); !errors.Is(err, ErrUntrusted) {
		t.Errorf("grant under another machine's key: %v", err)
	}
	s.Body = bytes.Clone(s.Body)
	s.Body[len(s.Body)-1] ^= 1
	if _, err := OpenGrant(s, owner); !errors.Is(err, ErrUntrusted) {
		t.Errorf("changed grant: %v", err)
	}
}

func TestMemberProof(t *testing.T) {
	first, second, third, foreign := testKey(t, 1), testKey(t, 2), testKey(t, 3), testKey(t, 4)
	one := testEndorsement(t, first, first, second.Public())
	two := testEndorsement(t, first, second, third.Public())
	cases := []struct {
		name    string
		proof   MemberProof
		machine PublicKey
		ok      bool
	}{
		{"first machine", MemberProof{Root: first.Public()}, first.Public(), true},
		{"second machine", MemberProof{first.Public(), []Signed{one}}, second.Public(), true},
		{"third machine", MemberProof{first.Public(), []Signed{one, two}}, third.Public(), true},
		{"no proof", MemberProof{}, first.Public(), false},
		{"without endorsement", MemberProof{Root: first.Public()}, foreign.Public(), false},
		{"endorsed by a stranger", MemberProof{first.Public(), []Signed{testEndorsement(t, first, foreign, second.Public())}}, second.Public(), false},
		{"endorsement for another person", MemberProof{first.Public(), []Signed{testEndorsement(t, foreign, first, second.Public())}}, second.Public(), false},
		{"missing link", MemberProof{first.Public(), []Signed{two}}, third.Public(), false},
		{"proof of another machine", MemberProof{first.Public(), []Signed{one}}, foreign.Public(), false},
	}
	for _, c := range cases {
		member, err := c.proof.Verify(c.machine)
		if c.ok && (err != nil || member != first.Public().Member()) || !c.ok && !errors.Is(err, ErrUntrusted) {
			t.Errorf("%s: %x, %v", c.name, member, err)
		}
	}
	grant := testGrant(t)
	if err := first.Public().Verify(labelEndorsement, grant.Body, grant.Signature); !errors.Is(err, ErrUntrusted) {
		t.Errorf("signature counts for another purpose: %v", err)
	}
}

func TestIdentityWithoutProof(t *testing.T) {
	want := Identity{Key: testKey(t, 1).Public(), Intent: IntentJoin}
	got, err := DecodeIdentity(must[[]byte](t)(EncodeIdentity(want)))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v, err %v", got, want, err)
	}
}

func TestInvite(t *testing.T) {
	want := Invite{Address: "https://relay.example.com", ServerKey: testKey(t, 1).Public(), Secret: filled(10)}
	text := must[string](t)(want.Encode())
	if got, err := ParseInvite(" " + text + "\n"); err != nil || got != want {
		t.Errorf("got %+v, err %v", got, err)
	}
	if strings.Trim(text, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.") != "" {
		t.Errorf("invitation needs quoting: %s", text)
	}
	for _, bad := range []string{"", "qrelay2." + text[8:], text[:len(text)-3], text[:20] + "A" + text[21:], text + "AAAA"} {
		if _, err := ParseInvite(bad); bad != text && !errors.Is(err, ErrMalformed) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestCheckAddress(t *testing.T) {
	for address, ok := range map[string]bool{
		"https://relay.example.com": true, "https://relay.example.com:8443/relay": true,
		"http://127.0.0.1:8080": true, "http://[::1]:8080": true, "http://localhost:1": true,
		"http://relay.example.com": false, "https://": false, "relay.example.com": false,
		"https://user" + "@relay.example.com": false, "https://relay.example.com?a=b": false,
		"https://relay.example.com#x": false, "ftp://relay.example.com": false, "http://localhost.example.com": false,
	} {
		if err := CheckAddress(address); (err == nil) != ok {
			t.Errorf("%s: %v", address, err)
		}
	}
}

func TestSecretsStayOutOfOutput(t *testing.T) {
	key := testKey(t, 10)
	invite := Invite{Address: "https://relay.example.com", ServerKey: testKey(t, 1).Public(), Secret: filled(10)}
	for _, v := range []any{key, &key, invite, &invite, &Join{Secret: filled(10)}} {
		for _, format := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
			got := strings.ToLower(fmt.Sprintf(format, v))
			if strings.Contains(got, "0a0a0a") || strings.Contains(got, "10 10 10") || strings.Contains(got, "0xa, 0xa") {
				t.Errorf("%s of %T shows the secret: %s", format, v, got)
			}
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, m := range samples(f) {
		f.Add(must[[]byte](f)(Encode(m)))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := Decode(data)
		if err != nil {
			return
		}
		// Whatever was accepted has one encoding, apart from ignored optional fields.
		again := must[[]byte](t)(Encode(m))
		back, err := Decode(again)
		if err != nil || !reflect.DeepEqual(back, m) {
			t.Fatalf("decoded %+v, then %+v, err %v", m, back, err)
		}
	})
}

func FuzzParseFrame(f *testing.F) {
	for _, s := range frameSamples() {
		f.Add(must[[]byte](f)(AppendFrame(nil, s)))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		frame, err := ParseFrame(data)
		if err != nil {
			return
		}
		if again, err := AppendFrame(nil, frame); err != nil || !bytes.Equal(again, data) {
			t.Fatalf("frame %x encodes to %x, err %v", data, again, err)
		}
	})
}

func TestContact(t *testing.T) {
	key := testKey(t, 1).Public()
	c := Contact{Member: key.Member(), Machine: key.Machine()}
	text := c.Encode()
	if strings.Trim(strings.TrimPrefix(text, contactPrefix), "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") != "" {
		t.Errorf("a shell could read something else: %s", text)
	}
	if got, err := ParseContact(" " + text + "\n"); err != nil || got != c {
		t.Errorf("got %+v, err %v", got, err)
	}
	for _, bad := range []string{"", text[:len(text)-1], text[:20] + "x" + text[21:], strings.TrimPrefix(text, contactPrefix), contactPrefix} {
		if _, err := ParseContact(bad); !errors.Is(err, ErrMalformed) {
			t.Errorf("%q: got %v", bad, err)
		}
	}
}

// Whatever version 1 does not have is known as such, so no connection that speaks version 1 carries it.
func TestSince(t *testing.T) {
	for typ := range messages {
		want := Version(1)
		if typ > TypeGroupGone {
			want = 2
		}
		if got := Since(typ); got != want {
			t.Errorf("message type %d since version %d, want %d", typ, got, want)
		}
	}
}
