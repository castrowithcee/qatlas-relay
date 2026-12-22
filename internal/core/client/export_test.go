package client

import (
	"context"
	"net/http"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// SetVersions makes c speak the versions of another release.
func (c *Client) SetVersions(r protocol.Range) { c.versions = r }

// SetTransport makes c connect through t.
func (c *Client) SetTransport(t http.RoundTripper) { c.transport = t }

// SetPause replaces the waiting between two attempts.
func (c *Client) SetPause(f func(context.Context, time.Duration)) { c.pause = f }

// Sees reports whether the server shows c a machine at the moment.
func (c *Client) Sees(id protocol.MachineID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.last.machines[id]
	return ok
}

func (c *Client) SetCheckTimeout(d time.Duration) { c.checkTimeout = d }

// Probe checks without looking for a right first, so the server alone decides.
func (c *Client) Probe(ctx context.Context, target protocol.MachineID, service string) (core.Check, error) {
	return c.probe(ctx, "", Destination{Service: service}, target)
}
