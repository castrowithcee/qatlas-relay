package shares

import (
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/e2e"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// checked asks the machine of x about service the way another one does.
func (x *target) checked(name string) protocol.Code {
	x.t.Helper()
	id := x.host.Local.Key.Public().Machine()
	body, err := protocol.Encode(&protocol.OpenService{Target: id, Service: name, From: x.caller.Key.Public().Machine()})
	if err != nil {
		x.t.Fatal(err)
	}
	st, err := x.server.Open(protocol.KindCheck, body)
	if err != nil {
		x.t.Fatal(err)
	}
	conn, err := e2e.Open(st, x.caller, protocol.KindCheck, id, name)
	if err != nil {
		x.t.Fatal(err)
	}
	defer conn.Close()
	code, err := conn.Result()
	if err != nil {
		x.t.Fatal(err)
	}
	if err := conn.CloseWrite(); err != nil {
		x.t.Fatal(err)
	}
	return code
}

const wait = 10 * time.Second

func closedPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func wantCode(t *testing.T, err error, want output.Code) {
	t.Helper()
	var e *core.Error
	if !errors.As(err, &e) || e.Code != want {
		t.Errorf("want %s, got %v", want, err)
	}
}

func TestCheckOfASharedService(t *testing.T) {
	x := newTarget(t)
	got := make(chan int64, 4)
	address, calls := service(t, "127.0.0.1:0", func(c *net.TCPConn) {
		defer c.Close()
		n, _ := io.Copy(io.Discard, c)
		got <- n
	})
	x.share("seen", address)
	x.share("gone", closedPort(t))
	for name, want := range map[string]protocol.Code{"seen": 0, "gone": protocol.CodeUnreachable, "none": protocol.CodeRefused} {
		if code := x.checked(name); code != want {
			t.Errorf("%s: want %v, got %v", name, want, code)
		}
	}
	testwait.Until(t, wait, "the connection to end", func() bool { return len(got) == 1 })
	if n := <-got; n != 0 || calls() != 1 {
		t.Errorf("the service got %d bytes over %d connections", n, calls())
	}
}

func TestProbeOwnShares(t *testing.T) {
	store := newStore(t)
	address, calls := service(t, "127.0.0.1:0", echo)
	for _, s := range []Share{{Name: "up", Target: address}, {Name: "gone", Target: closedPort(t)}} {
		if _, err := Add(t.Context(), store, s); err != nil {
			t.Fatal(err)
		}
	}
	list, err := Probe(t.Context(), store, "")
	if err != nil || len(list) != 2 || calls() > 1 {
		t.Fatalf("got %+v, err %v", list, err)
	}
	if list[0].Name != "gone" || list[0].State != core.NoAnswer || list[0].Reason != Unanswered || list[0].Message == "" {
		t.Errorf("got %+v", list[0])
	}
	if want := (Health{Name: "up", Check: core.Check{State: core.Reachable}}); list[1] != want {
		t.Errorf("got %+v", list[1])
	}
	if one, err := Probe(t.Context(), store, "up"); err != nil || len(one) != 1 || one[0].Name != "up" {
		t.Errorf("got %+v, err %v", one, err)
	}
	_, err = Probe(t.Context(), store, "none")
	wantCode(t, err, output.CodeNotFound)
}
