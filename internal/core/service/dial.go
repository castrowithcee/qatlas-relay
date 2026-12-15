package service

import (
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// DialClient returns the way to the running client of mode.
func DialClient(mode state.Mode) control.Dialer { return thisHost().dialClient(mode) }

func (h host) dialClient(state.Mode) control.Dialer { return control.DialService(h.endpoint) }
