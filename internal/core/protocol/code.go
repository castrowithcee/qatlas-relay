package protocol

import "fmt"

// Code says why something was refused or ended. The receiver words it for people; no text travels.
type Code uint16

// Codes, from 19 on since version 2. A receiver treats an unknown code like CodeInternal.
const (
	CodeInternal       Code = 1  // the other side failed
	CodeProtocol       Code = 2  // malformed or unexpected data
	CodeVersion        Code = 3  // no common protocol version
	CodeNotAdmitted    Code = 4  // the key is not admitted, whatever the reason
	CodeSlowDown       Code = 5  // too many attempts
	CodeTimeout        Code = 6  // the other side took too long
	CodeReplaced       Code = 7  // the same key connected again
	CodeRemoved        Code = 8  // the machine was removed or left
	CodeShutdown       Code = 9  // the other side stops or restarts
	CodeTooManyStreams Code = 10 // limit of open streams reached
	CodeFlowControl    Code = 11 // more data than the window allows
	CodeUnsupported    Code = 12 // known but not switched on, such as a stream kind
	CodeRefused        Code = 13 // no right, no such service or no such machine; never says which
	CodeOffline        Code = 14 // the right exists, the machine is not connected
	CodeUnreachable    Code = 15 // the service does not answer on its machine
	CodeUntrusted      Code = 16 // the other client could not prove who it is
	CodeCanceled       Code = 17 // the side that opened the stream gave up
	CodeInvitation     Code = 18 // invitation unknown, used, expired or withdrawn; never says which
	CodeOpenAlready    Code = 19 // the same access request is open already
)

var codeNames = [...]string{
	CodeInternal: "internal error", CodeProtocol: "protocol error", CodeVersion: "no common protocol version",
	CodeNotAdmitted: "not admitted", CodeSlowDown: "too many attempts", CodeTimeout: "timeout",
	CodeReplaced: "replaced by a newer connection", CodeRemoved: "removed", CodeShutdown: "shutting down",
	CodeTooManyStreams: "too many streams", CodeFlowControl: "flow control violated",
	CodeUnsupported: "not supported", CodeRefused: "refused", CodeOffline: "offline",
	CodeUnreachable: "service unreachable", CodeUntrusted: "identity not proven", CodeCanceled: "canceled",
	CodeInvitation: "invitation not valid", CodeOpenAlready: "asked already",
}

func (c Code) String() string {
	if int(c) < len(codeNames) && codeNames[c] != "" {
		return codeNames[c]
	}
	return fmt.Sprintf("code %d", uint16(c))
}

func (c *codec) code(tag byte, v *Code) { c.uint16(tag, (*uint16)(v), true) }
