package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// With RootEnv set nothing is switched.
func TestSwitchRefusals(t *testing.T) {
	t.Setenv(state.RootEnv, t.TempDir())
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"service", "switch", "system"}, "--yes"},
		{[]string{"service", "switch", "user"}, "--yes"},
		{[]string{"service", "switch", "other", "--yes"}, "Use user or system."},
		{[]string{"service", "switch", "system", "--yes"}, "a client cannot be set up"},
		{[]string{"service", "move", "in", t.TempDir()}, "a service cannot be changed"},
	} {
		if code, out, errOut := run(t, c.args...); code == 0 || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%q: code %d, output %q, stderr %q", c.args, code, out, errOut)
		}
	}
}

func TestSwitchTellsWhatItDid(t *testing.T) {
	for want, done := range map[string]service.Moved{
		"starts with the machine":     {Mode: state.ModeSystem},
		"starts whenever you sign in": {Mode: state.ModeUser},
		"that it runs: /own/qrelay":   {Mode: state.ModeUser, Program: "/own/qrelay", Another: true},
		"could not be deleted":        {Mode: state.ModeSystem, Left: errors.New("no rights")},
	} {
		var table, data strings.Builder
		if err := errors.Join(writeMoved(&table, output.FormatTable, done), writeMoved(&data, output.FormatJSON, done)); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(table.String(), want) || !strings.Contains(data.String(), `"mode":"`+string(done.Mode)+`"`) {
			t.Errorf("got %q and %q, want %q", table.String(), data.String(), want)
		}
	}
}
