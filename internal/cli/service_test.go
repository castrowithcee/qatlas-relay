package cli

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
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
		{[]string{"service", "install", "client", "--mode", "system"}, "a service cannot be changed"},
		{[]string{"service", "remove", "client", "--mode", "system"}, "a service cannot be changed"},
		{[]string{"service", "install", "client"}, "a client cannot be set up"},
		{[]string{"service", "remove", "client"}, "a client cannot be set up"},
		{[]string{"service", "install", "client", "--mode", "other"}, "Use user or system."},
		{[]string{"service", "install", "server", "--mode", "user"}, "only as a service of the system"},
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

func TestSetupTellsWhoseClientRuns(t *testing.T) {
	for want, write := range map[string]func(io.Writer) error{
		"starts whenever you sign in": func(w io.Writer) error {
			return writeInstalled(w, output.FormatTable, service.Installed{Name: "qrelay", Mode: state.ModeUser})
		},
		`"mode":"user"`: func(w io.Writer) error {
			return writeInstalled(w, output.FormatJSON, service.Installed{Name: "qrelay", Mode: state.ModeUser})
		},
		"nothing was set up": func(w io.Writer) error { return keepSystemClient(w, output.FormatTable) },
		`"kept":true`:        func(w io.Writer) error { return keepSystemClient(w, output.FormatJSON) },
	} {
		var out strings.Builder
		if err := write(&out); err != nil || !strings.Contains(out.String(), want) || strings.Contains(out.String(), "administrator") {
			t.Errorf("got %q, want %q, err %v", out.String(), want, err)
		}
	}
}

func TestInstallTellsAboutTheUpdater(t *testing.T) {
	for want, done := range map[string]service.Installed{
		"The job qrelay-update of the system updates it with administrator rights": {Name: "qrelay", Program: "/usr/local/bin/qrelay", Updater: service.UpdaterName},
		"It does not update itself: others can change it.":                         {Name: "qrelay", NoUpdater: "others can change it"},
	} {
		var table, data strings.Builder
		if err := errors.Join(writeInstalled(&table, output.FormatTable, done), writeInstalled(&data, output.FormatJSON, done)); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(table.String(), want) || !strings.Contains(data.String(), `"updater":"`+done.Updater+`"`) {
			t.Errorf("got %q and %q, want %q", table.String(), data.String(), want)
		}
	}
	for _, command := range [][]string{{"service", "--help"}, {"update", "auto", "--help"}} {
		if code, out, _ := run(t, command...); code != 0 || !strings.Contains(out, service.UpdaterName) || !strings.Contains(out, "administrator rights") {
			t.Errorf("%q does not tell about the job, code %d", command, code)
		}
	}
}
