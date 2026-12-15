package cli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// With RootEnv set no service is ever changed, so these calls are harmless also as root.
func TestServiceRefusals(t *testing.T) {
	t.Setenv(state.RootEnv, t.TempDir())
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"service", "install", "server"}, "--yes"},
		{[]string{"service", "install", "server", "--yes"}, "a service cannot be changed"},
		{[]string{"service", "install", "client"}, "a service cannot be changed"},
		{[]string{"service", "remove", "client"}, "a service cannot be changed"},
		{[]string{"service", "install", "other"}, "Use client or server."},
		{[]string{"service", "run", "other"}, "Use client or server."},
		{[]string{"service", "install"}, "accepts 1 arg"},
	} {
		code, out, errOut := run(t, c.args...)
		// Other systems refuse earlier.
		if code == 0 || out != "" || !strings.Contains(errOut, c.want) && !strings.Contains(errOut, "only under Linux") {
			t.Errorf("%q: code %d, output %q, stderr %q", c.args, code, out, errOut)
		}
	}
}
