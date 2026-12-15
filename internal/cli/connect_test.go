package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Standard output belongs to the data of the service, so an error never shows there.
func TestConnectNeedsTheClient(t *testing.T) {
	userHome(t)
	t.Setenv(state.RootEnv, t.TempDir())
	for _, c := range []struct {
		args string
		code int
		want string
	}{
		{"connect ssh Ada tower", 1, "no client runs"},
		{"--output json connect ssh Ada tower --mode user", 1, "client"},
		{"connect ssh Ada", 2, "accepts 3 arg"},
	} {
		code, out, errOut := run(t, strings.Fields(c.args)...)
		if code != c.code || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: code %d, output %q, stderr %q", c.args, code, out, errOut)
		}
	}
}
