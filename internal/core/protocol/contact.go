package protocol

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// contactPrefix names the format; another format gets another number.
const contactPrefix = "qrelayperson1."

// Contact is what a person hands to another one to be given a right: who they are, in full, so nobody has to ask the
// server. Nothing in it is secret.
type Contact struct {
	Member  MemberID
	Machine MachineID // the machine that showed the text
}

// Encode returns the text people copy. It needs no quoting in sh and PowerShell.
func (c Contact) Encode() string {
	b := append(c.Member[:], c.Machine[:]...)
	sum := sha256.Sum256(b)
	return contactPrefix + base64.RawURLEncoding.EncodeToString(append(b, sum[:4]...))
}

// IsContact reports whether s is meant as the text of a Contact, complete or not.
func IsContact(s string) bool { return strings.HasPrefix(strings.TrimSpace(s), contactPrefix) }

// ParseContact reads the text of Encode and notices a text that was cut off or changed while copying.
func ParseContact(s string) (Contact, error) {
	var c Contact
	text, ok := strings.CutPrefix(strings.TrimSpace(s), contactPrefix)
	b, err := base64.RawURLEncoding.Strict().DecodeString(text)
	if !ok || err != nil || len(b) != len(c.Member)+len(c.Machine)+4 {
		return Contact{}, fmt.Errorf("%w: contact", ErrMalformed)
	}
	copy(c.Member[:], b)
	copy(c.Machine[:], b[len(c.Member):])
	if c.Encode() != contactPrefix+text {
		return Contact{}, fmt.Errorf("%w: contact", ErrMalformed)
	}
	return c, nil
}

// String returns the form people see and type.
func (id GrantID) String() string { return hex.EncodeToString(id[:]) }

// shortGrantID is how much of a GrantID is enough to name a grant.
const shortGrantID = 8

// Short returns the beginning of String that lists for people show.
func (id GrantID) Short() string { return id.String()[:shortGrantID] }

// Matches reports whether text names the grant: its whole form or the beginning of it, at least as long as Short.
func (id GrantID) Matches(text string) bool {
	return len(text) >= shortGrantID && strings.HasPrefix(id.String(), strings.ToLower(text))
}
