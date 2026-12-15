package control

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/ports"
)

// Requests about the ports of this machine that lead to services of others. Those who manage the client see and close
// every port, everyone else their own.
const (
	OpPorts     Operation = "ports"
	OpOpenPort  Operation = "port.open"  // takes a PortRequest and returns a ports.Port
	OpClosePort Operation = "port.close" // takes the number of the port
)

// PortRequest asks for a port to a service. Without a number the client chooses one.
type PortRequest struct {
	Port int `json:"port,omitempty"`
	client.Destination
}

// Ports lists the ports with their state.
func Ports(ctx context.Context, dial Dialer) ([]ports.Port, error) {
	var list []ports.Port
	err := Call(ctx, dial, OpPorts, nil, &list)
	return list, err
}

// OpenPort opens a port for the user who asks.
func OpenPort(ctx context.Context, dial Dialer, r PortRequest) (ports.Port, error) {
	var out ports.Port
	err := Call(ctx, dial, OpOpenPort, r, &out)
	return out, err
}

// ClosePort closes a port and forgets it.
func ClosePort(ctx context.Context, dial Dialer, number int) error {
	return Call(ctx, dial, OpClosePort, number, new(any))
}
