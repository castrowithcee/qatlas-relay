package client

import (
	"context"
	"net/http"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// SetVersions makes c speak the versions of another release.
func (c *Client) SetVersions(r protocol.Range) { c.versions = r }

// SetTransport makes c connect through t.
func (c *Client) SetTransport(t http.RoundTripper) { c.transport = t }

// SetPause replaces the waiting between two attempts.
func (c *Client) SetPause(f func(context.Context, time.Duration)) { c.pause = f }
