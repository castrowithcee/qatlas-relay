package ports

import (
	"net"
	"os/user"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/client"
)

// The system tells the user behind a connection, and without a permission nothing is asked of the client.
func TestOwnerOfAConnection(t *testing.T) {
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	var seen string
	h := &Host{Client: func() *client.Client { return nil }, Enter: func(opener, user string) (string, error) {
		seen = user
		return "", nil
	}}
	l, err := listen(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	out, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	in, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	_, refused := h.enter(t.Context(), Port{}, in.(*net.TCPConn))
	if seen != me.Uid || refused == nil || refused.Reason != Unreachable || refused.User != me.Uid {
		t.Fatalf("the system says %q, want %q; refusal %+v", seen, me.Uid, refused)
	}
}
