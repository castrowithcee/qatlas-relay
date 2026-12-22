package shares

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

const (
	// probeTimeout bounds the connection to one service in a check of the own ones.
	probeTimeout = 5 * time.Second
	// probes at once keep a check of protocol.MaxServices services that all time out within protocol.CheckTimeout.
	probes = 64
)

// Health is the result of the check of a share for its owner. Reason and Message say what is wrong and never leave this
// machine.
type Health struct {
	Name string `json:"name"`
	core.Check
	Reason  Reason `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// Probe checks whether the share called name takes connections, or all of them by name where name is empty. It needs no
// relay.
func Probe(ctx context.Context, store *state.Store, name string) ([]Health, error) {
	ctx, cancel := context.WithTimeout(ctx, protocol.CheckTimeout)
	defer cancel()
	list, err := List(ctx, store)
	if err != nil {
		return nil, err
	}
	if name != "" {
		list = slices.DeleteFunc(list, func(s Share) bool { return s.Name != name })
		if len(list) == 0 {
			return nil, unshared(name)
		}
	}
	out := make([]Health, len(list))
	slots := make(chan struct{}, probes)
	var running sync.WaitGroup
	for i, s := range list {
		slots <- struct{}{}
		running.Go(func() {
			defer func() { <-slots }()
			out[i] = probe(ctx, store, s.Name)
		})
	}
	running.Wait()
	return out, nil
}

func probe(ctx context.Context, store *state.Store, name string) Health {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	h := Health{Name: name, Check: core.Check{State: core.NoAnswer}, Reason: Unanswered}
	found, shared, err := find(ctx, store, name)
	if err == nil && !shared {
		err = unshared(name)
	}
	var conn Local
	if err == nil {
		conn, err = dial(ctx, found)
	}
	if err != nil {
		var refused *Invalid
		if errors.As(err, &refused) {
			h.Reason = refused.Reason
		}
		h.Message = err.Error()
		return h
	}
	_ = conn.Close()
	h.State, h.Reason = core.Reachable, ""
	return h
}
