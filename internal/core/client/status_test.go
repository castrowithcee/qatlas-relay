package client

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/handshake"
	"github.com/castrowithcee/qatlas-relay/internal/core/mux"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
)

func TestExplain(t *testing.T) {
	own := protocol.Range{Min: 2, Max: 3}
	reject := func(r protocol.Reject) error { return fmt.Errorf("dial: %w", &handshake.RejectedError{Reject: r}) }
	ended := func(c protocol.Code) error { return &mux.Error{Code: c, Remote: true, Link: true} }
	for _, c := range []struct {
		name string
		err  error
		want failure
	}{
		{"client too old", reject(protocol.Reject{Code: protocol.CodeVersion, Versions: protocol.Range{Min: 4, Max: 5}, NeededRelease: "9.0.0"}),
			failure{Problem: Problem{Reason: ClientTooOld, Release: "9.0.0"}, long: true}},
		{"server too old", reject(protocol.Reject{Code: protocol.CodeVersion, Versions: protocol.Range{Min: 1, Max: 1}}),
			failure{Problem: Problem{Reason: ServerTooOld, Release: protocol.FirstRelease(2)}, long: true}},
		{"asked to wait", reject(protocol.Reject{Code: protocol.CodeSlowDown, RetryAfter: 30}),
			failure{Problem: Problem{Reason: TooMany}, after: 30 * time.Second}},
		{"asked to wait for ever", reject(protocol.Reject{Code: protocol.CodeSlowDown, RetryAfter: 1 << 31}),
			failure{Problem: Problem{Reason: TooMany}, after: longWait}},
		{"asked to wait without a time", ended(protocol.CodeSlowDown), failure{Problem: Problem{Reason: TooMany}, long: true}},
		{"removed", ended(protocol.CodeRemoved), failure{Problem: Problem{Reason: Gone}, long: true, final: true}},
		{"removed, says somebody", reject(protocol.Reject{Code: protocol.CodeRemoved}), failure{Problem: Problem{Reason: Gone}, long: true}},
		{"replaced", ended(protocol.CodeReplaced), failure{Problem: Problem{Reason: Replaced}, long: true}},
		{"restart", ended(protocol.CodeShutdown), failure{Problem: Problem{Reason: Stopping}}},
		{"timeout here", &mux.Error{Code: protocol.CodeRemoved, Link: true},
			failure{Problem: Problem{Reason: Unreachable, Detail: "connection ended by this side: removed"}}},
		{"no network", errors.New("no route"), failure{Problem: Problem{Reason: Unreachable, Detail: "no route"}}},
	} {
		if got := explain(c.err, own); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestWaitIsBounded(t *testing.T) {
	for range 1000 {
		if d := (failure{}).wait(firstWait); d < 0 || d >= firstWait {
			t.Fatalf("first wait %v", d)
		}
		if d := (failure{after: longWait}).wait(mostWait); d != longWait {
			t.Fatalf("demanded wait %v", d)
		}
		if d := (failure{long: true}).wait(firstWait); d < 0 || d >= longWait {
			t.Fatalf("long wait %v", d)
		}
	}
}

func TestShortHost(t *testing.T) {
	for host, want := range map[string]string{"laptop": "laptop", "mac-1.cloud.example.org": "mac-1",
		strings.Repeat("ä", 40): strings.Repeat("ä", 32), strings.Repeat("a", 70): strings.Repeat("a", 64)} {
		if got := shortHost(host); got != want {
			t.Errorf("%s: got %s, want %s", host, got, want)
		}
	}
}
