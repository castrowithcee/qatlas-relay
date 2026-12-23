package cli

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// fakeSetupForUser replaces the setup of the own client and counts what it changed.
func fakeSetupForUser(t *testing.T, lingering bool, adminCommand string) (installs, enables *int) {
	t.Helper()
	installs, enables = new(int), new(int)
	real := ownSetup
	t.Cleanup(func() { ownSetup = real })
	ownSetup.check = func(context.Context) (bool, error) { return lingering, nil }
	ownSetup.install = func(context.Context) (service.Installed, error) {
		*installs++
		done := service.Installed{Name: "qrelay", Mode: state.ModeUser, Start: service.AtSignIn}
		if lingering {
			done.Start = service.AtBoot
		}
		return done, nil
	}
	ownSetup.atBoot = func(context.Context) (string, error) { *enables++; return adminCommand, nil }
	return installs, enables
}

func TestStartAtBoot(t *testing.T) {
	install := []string{"service", "install", "client", "--mode", "user", "--at-boot"}

	installs, enables := fakeSetupForUser(t, false, "")
	if code, _, errOut := run(t, install...); code == 0 || !strings.Contains(errOut, "--yes") || *installs != 0 || *enables != 0 {
		t.Fatalf("without a confirmation: code %d, %d setups, %d enabled, %q", code, *installs, *enables, errOut)
	}
	if code, out, errOut := run(t, append(install, "--yes")...); code != 0 || !strings.Contains(out, "whenever the machine boots") || *enables != 1 {
		t.Fatalf("code %d, output %q, stderr %q", code, out, errOut)
	}
}

func TestStartAtBootRefusedByTheSystem(t *testing.T) {
	install := []string{"service", "install", "client", "--mode", "user", "--at-boot"}
	installs, enables := fakeSetupForUser(t, false, "loginctl enable-linger 1000")
	for _, format := range [][]string{{"--yes"}, {"--yes", "--output", "json"}} {
		code, out, errOut := run(t, append(install, format...)...)
		if code != 0 || !strings.Contains(out, "loginctl enable-linger 1000") || strings.Contains(out, "machine boots and") {
			t.Fatalf("refused by the system: code %d, output %q, stderr %q", code, out, errOut)
		}
	}
	if *installs != 2 || *enables != 2 {
		t.Fatalf("%d setups, %d enabled", *installs, *enables)
	}
}

func TestStartAtBootWithoutAChange(t *testing.T) {
	install := []string{"service", "install", "client", "--mode", "user", "--at-boot"}
	_, enables := fakeSetupForUser(t, true, "")
	if code, out, errOut := run(t, install...); code != 0 || !strings.Contains(out, "machine boots") || *enables != 0 {
		t.Fatalf("lingering already: code %d, output %q, stderr %q", code, out, errOut)
	}

	for _, args := range [][]string{{"server", "--at-boot"}, {"client", "--mode", "system", "--at-boot"}} {
		code, _, errOut := run(t, append([]string{"service", "install"}, args...)...)
		if code == 0 || !strings.Contains(errOut, "--at-boot is for your own client") && !strings.Contains(errOut, "only under Linux") {
			t.Errorf("%q: code %d, stderr %q", args, code, errOut)
		}
	}
}

func TestRemovingTellsThatLingeringStays(t *testing.T) {
	const disable = "loginctl disable-linger 1000"
	for name, write := range map[string]func(io.Writer, output.Format, string) error{
		"remove": func(w io.Writer, f output.Format, d string) error {
			return writeServiceRemoved(w, f, state.RoleClient, state.ModeUser, "dir", d)
		},
		"leave": func(w io.Writer, f output.Format, d string) error {
			return writeLeft(w, f, service.Left{Mode: state.ModeUser, DisableLinger: d})
		},
		"switch": func(w io.Writer, f output.Format, d string) error {
			return writeMoved(w, f, service.Moved{Mode: state.ModeSystem, DisableLinger: d})
		},
	} {
		for _, format := range []output.Format{output.FormatTable, output.FormatJSON} {
			var on, off strings.Builder
			if err := write(&on, format, disable); err != nil || !strings.Contains(on.String(), disable) {
				t.Errorf("%s: %q, err %v", name, on.String(), err)
			}
			if err := write(&off, format, ""); err != nil || strings.Contains(off.String(), "loginctl") {
				t.Errorf("%s: %q, err %v", name, off.String(), err)
			}
		}
	}
}
