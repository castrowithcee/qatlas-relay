package client

import (
	"errors"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// Phase is what the client does about its connection.
type Phase string

const (
	// Unset means that this machine belongs to no relay yet.
	Unset      Phase = "not set up"
	Connecting Phase = "connecting"
	Connected  Phase = "connected"
	// Waiting means that the last attempt or connection failed and the next attempt follows at Status.Retry.
	Waiting Phase = "waiting"
	// Removed means that the relay removed this machine. The client does not connect again on its own.
	Removed Phase = "removed"
)

// Status is the connection of the client to its relay.
type Status struct {
	Phase   Phase  `json:"phase"`
	Address string `json:"address,omitempty"`
	// Relay and ServerRelease are what the server said about itself.
	Relay         string `json:"relay,omitempty"`
	ServerRelease string `json:"server_release,omitempty"`
	// NeededRelease is what this machine needs soon: the server announced that it will drop the running version.
	NeededRelease string `json:"needed_release,omitempty"`
	// HistoryDays says that the server keeps a history of connections, for this many days, and is 0 without one. It
	// is the word of the server, known while the client is connected.
	HistoryDays uint32     `json:"history_days,omitempty"`
	Retry       *time.Time `json:"retry,omitempty"`
	// Person is the name of the member this machine belongs to, and Code the security code of this machine.
	Person string `json:"person,omitempty"`
	Code   string `json:"code,omitempty"`
	// Unconfirmed says that this machine uses no right of the person until another machine of theirs confirms it.
	Unconfirmed bool `json:"unconfirmed,omitempty"`
	// Machines are the machines of the person, as long as this one is connected and confirmed.
	Machines []Machine `json:"machines,omitempty"`
	// WaitingRequests counts the open access requests that ask the person, as long as this one is connected.
	WaitingRequests int `json:"waiting_requests,omitempty"`
	// Problem is why there is no connection.
	Problem *Problem `json:"problem,omitempty"`
}

// Reason names a problem; the surfaces word it.
type Reason string

const (
	Unreachable  Reason = "unreachable"   // no connection, or it broke; Detail says how
	WrongServer  Reason = "wrong-server"  // another server answers at the address
	NotAdmitted  Reason = "not-admitted"  // the server does not know this machine
	TooMany      Reason = "slow-down"     // too many failed attempts
	ClientTooOld Reason = "client-old"    // this machine needs Release
	ServerTooOld Reason = "server-old"    // the server needs Release
	Replaced     Reason = "replaced"      // the key of this machine connected from elsewhere
	Gone         Reason = "removed"       // the machine was removed
	Stopping     Reason = "server-stops"  // the server stops or restarts
	Other        Reason = "refused-other" // any other refusal; Detail names it
)

// Problem is why the client is not connected.
type Problem struct {
	Reason Reason `json:"reason"`
	// Release is the first release that works, if it is known.
	Release string `json:"release,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// String says it in one English sentence.
func (p Problem) String() string {
	switch p.Reason {
	case Unreachable:
		return "The server cannot be reached: " + p.Detail
	case WrongServer:
		return "Another server than the one this machine joined answers at the address."
	case NotAdmitted:
		return "The server does not admit this machine."
	case TooMany:
		return "The server asks to wait after too many failed attempts."
	case ClientTooOld:
		return "This qrelay is too old for the server." + needs(p.Release)
	case ServerTooOld:
		return "The server is too old for this qrelay. Ask its operator to update it." + needs(p.Release)
	case Replaced:
		return "Another connection with the key of this machine replaced this one. Does a copy of this machine run?"
	case Gone:
		return "This machine was removed from the relay."
	case Stopping:
		return "The server stops or restarts."
	}
	return "The server refused the connection: " + p.Detail
}

func needs(release string) string {
	if release == "" {
		return ""
	}
	return fmt.Sprintf(" It needs release %s or newer.", release)
}

const (
	firstWait = time.Second
	mostWait  = time.Minute
	// longWait is for refusals that do not go away by themselves. It also bounds what a refusal can demand,
	// because the sender has not proven who it is.
	longWait = 10 * time.Minute
)

// failure is an ended attempt or connection.
type failure struct {
	Problem
	after time.Duration // wait at least this long
	long  bool          // the cause does not go away by itself
	final bool          // do not connect again
}

// explain turns the error that ended an attempt or a connection into what the client does next.
func explain(err error, own protocol.Range) failure {
	var rejected *handshake.RejectedError
	var ended *mux.Error
	switch {
	case errors.As(err, &rejected):
		f := refusal(rejected.Code)
		f.final = false // anyone on the way could have said so
		f.after = min(longWait, time.Duration(rejected.RetryAfter)*time.Second)
		f.long = f.long && rejected.RetryAfter == 0
		if rejected.Code == protocol.CodeVersion {
			f.Problem = outdated(rejected.Reject, own)
		}
		return f
	case errors.As(err, &ended) && ended.Remote:
		return refusal(ended.Code)
	case errors.Is(err, errWrongServer):
		return failure{Problem: Problem{Reason: WrongServer}}
	}
	return failure{Problem: Problem{Reason: Unreachable, Detail: err.Error()}}
}

func refusal(code protocol.Code) failure {
	switch code {
	case protocol.CodeVersion:
		return failure{Problem: Problem{Reason: ClientTooOld}, long: true}
	case protocol.CodeNotAdmitted:
		return failure{Problem: Problem{Reason: NotAdmitted}, long: true}
	case protocol.CodeSlowDown:
		return failure{Problem: Problem{Reason: TooMany}, long: true}
	case protocol.CodeReplaced:
		return failure{Problem: Problem{Reason: Replaced}, long: true}
	case protocol.CodeRemoved:
		return failure{Problem: Problem{Reason: Gone}, long: true, final: true}
	case protocol.CodeShutdown:
		return failure{Problem: Problem{Reason: Stopping}}
	}
	return failure{Problem: Problem{Reason: Other, Detail: code.String()}}
}

// outdated says which side has to update after a refusal for lack of a common version.
func outdated(r protocol.Reject, own protocol.Range) Problem {
	if e := (&protocol.VersionError{Local: own, Remote: r.Versions}); r.Versions.Max > 0 && e.RemoteTooOld() {
		return Problem{Reason: ServerTooOld, Release: protocol.FirstRelease(own.Min)}
	}
	return Problem{Reason: ClientTooOld, Release: r.NeededRelease}
}
