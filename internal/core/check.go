package core

// Reachability says whether a shared service takes connections, and if not, where it stops.
type Reachability string

const (
	Reachable      Reachability = "reachable"
	NoAnswer       Reachability = "no-answer"       // the machine answers, its service does not
	MachineOffline Reachability = "machine-offline" // the machine of the service is not connected to the relay
	ClientOffline  Reachability = "client-offline"  // this client is not connected to the relay
	NotCheckable   Reachability = "not-checkable"   // somebody on the way needs an update, see Check.Update
)

// Side names who needs an update before a service can be checked.
type Side string

const (
	UpdateServer Side = "server"
	UpdatePeer   Side = "peer" // the client of the machine with the service
)

// Check is the result of a check of a service.
type Check struct {
	State  Reachability `json:"state"`
	Update Side         `json:"update,omitempty"`
}
