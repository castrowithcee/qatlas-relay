package server

import (
	"context"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// passStreams connects the streams that the client of p opens to services of other machines until its session ends.
func (s *Server) passStreams(p *peer) {
	var open sync.WaitGroup
	defer open.Wait()
	for {
		stream, err := p.session.Accept(context.Background())
		if err != nil {
			return
		}
		open.Go(func() {
			onward, f, code := s.onward(p, stream)
			if code != 0 {
				stream.Reset(code)
				return
			}
			defer f.release()
			// A check is no connection to show, but it counts for the limits, or data could get around them on its stream.
			// Its deadline keeps it from holding up an update.
			if stream.Kind() == protocol.KindCheck {
				defer time.AfterFunc(protocol.CheckTimeout, func() { stream.Reset(protocol.CodeTimeout) }).Stop()
			} else {
				defer s.track(f)()
			}
			mux.Pass(stream, onward, &f.count, f.pace)
		})
	}
}

// onward opens the way from the server to the service that stream of p asks for and says who it connects, or returns
// the code of the refusal. Only whoever has a right learns whether the machine is there.
func (s *Server) onward(p *peer, stream *mux.Stream) (*mux.Stream, *flow, protocol.Code) {
	m, err := protocol.Decode(stream.Body())
	request, ok := m.(*protocol.OpenService)
	if err != nil || !ok {
		return nil, nil, protocol.CodeProtocol
	}
	allowed, err := mayReach(context.Background(), s.store, p.id, request.Target, request.Service)
	switch {
	case err != nil:
		return nil, nil, protocol.CodeInternal
	case !allowed:
		return nil, nil, protocol.CodeRefused
	}
	s.mu.Lock()
	target := s.peers[request.Target]
	s.mu.Unlock()
	if target == nil {
		return nil, nil, protocol.CodeOffline
	}
	if stream.Kind() == protocol.KindCheck && target.version < protocol.CheckVersion {
		return nil, nil, protocol.CodeUnsupported
	}
	request.From = p.id
	body, err := protocol.Encode(request)
	if err != nil {
		return nil, nil, protocol.CodeInternal
	}
	pace, release, code := s.admit(context.Background(), p.member)
	if code != 0 {
		return nil, nil, code
	}
	onward, err := target.session.Open(stream.Kind(), body)
	if err != nil {
		release()
		return nil, nil, protocol.CodeOffline // the connection ends, or the server does
	}
	return onward, &flow{from: p.party, to: target.party, service: request.Service, pace: pace, release: release}, 0
}

// mayReach reports whether a right lets the machine caller reach a service that the machine target shares now.
func mayReach(ctx context.Context, store *state.Store, caller, target protocol.MachineID, service string) (allowed bool, err error) {
	err = store.SQL().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM grants
		JOIN machines ON machines.member = grants.member AND machines.links IS NOT NULL
		JOIN services ON services.machine = grants.owner AND services.name = grants.service
		WHERE machines.id = ?1 AND grants.owner = ?2 AND grants.service = ?3 AND grants.ended IS NULL
			AND (grants.machine IS NULL OR grants.machine = ?1))`, caller[:], target[:], service).Scan(&allowed)
	return allowed, err
}
