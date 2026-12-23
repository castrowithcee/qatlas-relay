package server

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

// rateInterval is how often the server notes how far each connection got. A rate covers one to two of them.
const rateInterval = time.Second

// Party is a person on one of their machines, with the names that held when the machine connected.
type Party struct {
	PersonID    protocol.MemberID  `json:"-"`
	Person      string             `json:"person"`
	PersonCode  string             `json:"person_code"`
	MachineID   protocol.MachineID `json:"-"`
	Machine     string             `json:"machine"`
	MachineCode string             `json:"machine_code"`
}

// Live is what runs through the server now.
type Live struct {
	Machines    []ConnectedMachine `json:"machines"`
	Connections []Connection       `json:"connections"`
}

// ConnectedMachine is a machine that is connected to the server.
type ConnectedMachine struct {
	Party
	Since time.Time `json:"since"`
}

// Connection is a running connection from a machine to a service of another one. Sent goes to the service, received
// comes from it; both count the encrypted bytes, and the rates are bytes per second.
type Connection struct {
	From          Party     `json:"from"`
	To            Party     `json:"to"`
	Service       string    `json:"service"`
	Since         time.Time `json:"since"`
	SentBytes     int64     `json:"sent_bytes"`
	ReceivedBytes int64     `json:"received_bytes"`
	SentRate      int64     `json:"sent_rate"`
	ReceivedRate  int64     `json:"received_rate"`
}

// flow is a running connection. Only count changes without Server.mu.
// It holds one of the connections of its person until release, and pace holds it to their speed.
type flow struct {
	from, to     Party
	service      string
	since        time.Time
	count        mux.Count
	older, newer mark // the last two notes of how far it got
	pace         mux.Pace
	release      func()
	recorded     mark // where the history of it starts; zero while it is not recorded
}

type mark struct {
	at             time.Time
	sent, received int64
}

func party(id protocol.MachineID, m Machine) Party {
	return Party{PersonID: m.Member, Person: m.MemberName, PersonCode: m.Member.SecurityCode(),
		MachineID: id, Machine: m.Name, MachineCode: id.SecurityCode()}
}

// track lists f as running. The returned function undoes it.
func (s *Server) track(f *flow) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	f.since = time.Now()
	f.older, f.newer = mark{at: f.since}, mark{at: f.since}
	s.flows[f] = true
	s.begun(f)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.flows, f)
		s.ended(f)
	}
}

// measure notes the progress of the connections until ctx ends.
func (s *Server) measure(ctx context.Context) {
	tick := time.NewTicker(rateInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			s.sample(now)
		}
	}
}

func (s *Server) sample(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for f := range s.flows {
		f.older, f.newer = f.newer, mark{at: now, sent: f.count.Sent.Load(), received: f.count.Received.Load()}
	}
}

// Live returns the connected machines by name and the running connections, the oldest first.
func (s *Server) Live() Live { return s.live(time.Now()) }

func (s *Server) live(now time.Time) Live {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Live{Machines: []ConnectedMachine{}, Connections: []Connection{}}
	for _, p := range s.peers {
		out.Machines = append(out.Machines, ConnectedMachine{Party: p.party, Since: p.since})
	}
	for f := range s.flows {
		c := Connection{From: f.from, To: f.to, Service: f.service, Since: f.since,
			SentBytes: f.count.Sent.Load(), ReceivedBytes: f.count.Received.Load()}
		// A younger connection counts as one interval old, so its first bytes make no huge rate.
		seconds := max(now.Sub(f.older.at), rateInterval).Seconds()
		c.SentRate = int64(float64(c.SentBytes-f.older.sent) / seconds)
		c.ReceivedRate = int64(float64(c.ReceivedBytes-f.older.received) / seconds)
		out.Connections = append(out.Connections, c)
	}
	slices.SortFunc(out.Machines, func(a, b ConnectedMachine) int {
		return cmp.Or(strings.Compare(a.Person, b.Person), strings.Compare(a.Machine, b.Machine), strings.Compare(a.MachineCode, b.MachineCode))
	})
	slices.SortFunc(out.Connections, func(a, b Connection) int {
		return cmp.Or(a.Since.Compare(b.Since), strings.Compare(a.From.MachineCode, b.From.MachineCode))
	})
	return out
}

// ShownBytes writes a number of bytes for a person.
func ShownBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value, unit := float64(n)/1024, 0
	for ; value >= 1024 && unit < 3; unit++ {
		value /= 1024
	}
	return fmt.Sprintf("%.1f %s", value, []string{"KiB", "MiB", "GiB", "TiB"}[unit])
}
