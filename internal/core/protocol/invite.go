package protocol

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// InviteSecretSize is the size of the secret that redeems an invitation once.
const InviteSecretSize = 32

// InviteSecret redeems an invitation once. Printing it shows a placeholder, so it stays out of logs.
type InviteSecret [InviteSecretSize]byte

func (InviteSecret) String() string { return "invitation secret" }

// GoString keeps the secret out of debug output.
func (s InviteSecret) GoString() string { return s.String() }

// invitePrefix names the format; another format gets another number.
const invitePrefix = "qrelay1."

// Invite is all a new client needs to reach the right server and be admitted there.
type Invite struct {
	Address   string // https URL of the server; http only on this machine
	ServerKey PublicKey
	Secret    InviteSecret
}

func (i *Invite) fields(c *codec) {
	address := []byte(i.Address)
	c.bytes(1, &address, 1, 512)
	i.Address = string(address)
	c.publicKey(2, &i.ServerKey, true)
	c.array(3, i.Secret[:], true)
	if c.err == nil {
		c.err = CheckAddress(i.Address)
	}
}

// Encode returns the text people copy. It needs no quoting in sh and PowerShell.
func (i Invite) Encode() (string, error) {
	b, err := encodeFields(&i)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return invitePrefix + base64.RawURLEncoding.EncodeToString(append(b, sum[:4]...)), nil
}

// ParseInvite reads the text of Encode and notices a text that was cut off or changed while copying. Its errors
// never repeat the text.
func ParseInvite(s string) (Invite, error) {
	text, ok := strings.CutPrefix(strings.TrimSpace(s), invitePrefix)
	if !ok {
		return Invite{}, fmt.Errorf("%w: not an invitation", ErrMalformed)
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(text)
	if err != nil || len(b) < 4 {
		return Invite{}, fmt.Errorf("%w: invitation is damaged", ErrMalformed)
	}
	body, want := b[:len(b)-4], b[len(b)-4:]
	if sum := sha256.Sum256(body); !bytes.Equal(sum[:4], want) {
		return Invite{}, fmt.Errorf("%w: invitation is damaged", ErrMalformed)
	}
	var i Invite
	if err := decodeFields(&i, body); err != nil {
		return Invite{}, err
	}
	return i, nil
}

// CheckAddress accepts an https URL without credentials, query and fragment, and plain http on loopback.
func CheckAddress(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		!printable(address) {
		return fmt.Errorf("%w: address of the server", ErrMalformed)
	}
	if u.Scheme == "https" {
		return nil
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()) {
		return nil
	}
	return fmt.Errorf("%w: address of the server must start with https", ErrMalformed)
}
