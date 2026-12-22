package proxy

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"
)

// rocky is a Rocky Linux with SELinux enforcing. Its package does to the switch, the user and the key what the real
// package and dnf do.
type rocky struct {
	*world
	on, key, group bool
}

func newRocky(t *testing.T) *rocky {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the file of the package source has colons in its name, which Windows does not allow")
	}
	r := &rocky{world: newBareWorld(t)}
	r.write("/etc/os-release", "NAME=\"Rocky Linux\"\nID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=\"9.5\"\n")
	base := r.Run
	r.Run = func(ctx context.Context, c Command) (string, error) {
		line := strings.Join(c.Argv, " ")
		if r.fail == "" || !strings.Contains(line, r.fail) {
			if out, ok, err := r.system(line); ok {
				return out, err
			}
		}
		// The key and the scriptlet of the package are there although dnf fails afterwards.
		if c.Argv[0] == "dnf" && strings.HasSuffix(line, " install caddy") {
			r.on, r.key, r.group = true, true, true
			r.users["caddy"] = "998"
			r.write("/var/lib/caddy/certificates", "made by the service")
		}
		return base(ctx, c)
	}
	return r
}

// system answers the commands about SELinux, the keys and the groups, and the removal of the package.
func (r *rocky) system(line string) (string, bool, error) {
	switch {
	case line == "getenforce":
		return "Enforcing\n", true, nil
	case strings.HasPrefix(line, "getsebool "):
		value := "off"
		if r.on {
			value = "on"
		}
		return connectBoolean + " --> " + value + "\n", true, nil
	case strings.HasPrefix(line, "setsebool "):
		r.on = strings.HasSuffix(line, " on")
	case line == "rpm -q "+coprKeyName && !r.key:
		return "", true, errors.New("not installed")
	case line == "rpm -e "+coprKeyName:
		r.key = false
	case line == "getent group caddy" && !r.group:
		return "", true, errors.New("no such group")
	case line == "groupdel caddy":
		r.group = false
	case strings.HasPrefix(line, "dnf ") && strings.HasSuffix(line, " remove caddy"):
		r.on, r.procs = false, nil
	default:
		return "", false, nil
	}
	return "", true, nil
}

func TestInstallationOnRHEL(t *testing.T) {
	for _, on := range []bool{false, true} {
		r := newRocky(t)
		r.on = on
		before := r.files()
		plan := r.previewed(t, on)
		done, err := r.Install(t.Context(), *plan.Install)
		if err != nil {
			t.Fatal(err)
		}
		if !r.called("--repo="+coprID) || !r.called("--setopt=*.gpgcheck=1") || !strings.Contains(r.read(coprRepo), "gpgkey=file://"+coprKeyFile) ||
			!strings.HasPrefix(r.read(coprKeyFile), "-----BEGIN PGP PUBLIC KEY BLOCK-----") {
			t.Fatalf("calls %v", r.calls)
		}
		if err := done.Back(t.Context()); err != nil {
			t.Fatal(err)
		}
		wantSame(t, r.world, before)
		if r.on != on || r.key || r.group {
			t.Fatalf("switch %v, key %v, group %v", r.on, r.key, r.group)
		}
	}
}

// previewed plans Caddy and checks that the preview names the files and, while it is off, the switch.
func (r *rocky) previewed(t *testing.T, on bool) Plan {
	t.Helper()
	before := r.files()
	plan, err := r.PlanInstallation(t.Context(), Caddy, route)
	if err != nil {
		t.Fatal(err)
	}
	text := plan.Preview()
	for _, want := range []string{filepath.FromSlash(coprKeyFile), filepath.FromSlash(coprRepo), "Caddyfile", "epel-9-$basearch"} {
		if !strings.Contains(text, want) {
			t.Errorf("preview misses %s:\n%s", want, text)
		}
	}
	if strings.Contains(text, ConnectCommand(true)) == on || !same(before, r.files()) || r.called("install caddy") {
		t.Fatalf("on %v, preview:\n%s", on, text)
	}
	return plan
}

func TestAFailedInstallationOnRHELLeavesNothing(t *testing.T) {
	for _, fail := range []string{" install caddy", "enable --quiet --now caddy"} {
		r := newRocky(t)
		before := r.files()
		plan, err := r.PlanInstallation(t.Context(), Caddy, route)
		if err != nil {
			t.Fatal(err)
		}
		r.fail = fail
		_, err = r.Install(t.Context(), *plan.Install)
		wantCode(t, err, output.CodeRuntime, "caddy was not installed")
		wantSame(t, r.world, before)
		if r.on || r.key || r.group {
			t.Fatalf("%s: switch %v, key %v, group %v", fail, r.on, r.key, r.group)
		}
		if _, err := os.Stat(filepath.Join(r.Root, "var/lib/caddy")); err == nil {
			t.Fatal("the state of Caddy is left")
		}
	}
}

func TestAKeyThatWasImportedStays(t *testing.T) {
	r := newRocky(t)
	r.key = true
	plan, err := r.PlanInstallation(t.Context(), Caddy, route)
	if err != nil {
		t.Fatal(err)
	}
	done, err := r.Install(t.Context(), *plan.Install)
	if err != nil {
		t.Fatal(err)
	}
	if err := done.Back(t.Context()); err != nil || !r.key {
		t.Fatalf("key %v, err %v", r.key, err)
	}
}

func TestAKnownSourceOfRHELStays(t *testing.T) {
	r := newRocky(t)
	r.write("/etc/yum.repos.d/copr.repo", "[mine]\nbaseurl=https://download.copr.fedorainfracloud.org/results/@caddy/caddy/epel-$releasever-$basearch/\n")
	plan, err := r.PlanInstallation(t.Context(), Caddy, route)
	if err != nil || len(plan.Install.Files) != 0 {
		t.Fatalf("files %v, err %v", plan.Install, err)
	}
	if _, err := r.Install(t.Context(), *plan.Install); err != nil || !r.called("--repo=mine ") {
		t.Fatalf("calls %v, err %v", r.calls, err)
	}
}

func TestInstallationOnRHELRefuses(t *testing.T) {
	const supported = "only on Debian, Ubuntu and RHEL"
	for name, c := range map[string]struct {
		release, arch string
		text          string
	}{
		"Fedora":          {"ID=fedora\nVERSION_ID=41\n", "amd64", supported},
		"RHEL 8":          {"ID=\"rhel\"\nVERSION_ID=\"8.10\"\n", "amd64", supported},
		"RHEL 11":         {"ID=\"almalinux\"\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=\"11.0\"\n", "amd64", supported},
		"Amazon Linux":    {"ID=\"amzn\"\nID_LIKE=\"fedora\"\nVERSION_ID=\"2023\"\n", "amd64", supported},
		"an architecture": {"ID=rhel\nVERSION_ID=10.0\n", "ppc64le", "no package for RHEL 10 on ppc64le"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRocky(t)
			r.write("/etc/os-release", c.release)
			r.Arch = c.arch
			before := r.files()
			_, err := r.PlanInstallation(t.Context(), Caddy, route)
			wantCode(t, err, output.CodeInvalidRequest, c.text)
			if !same(before, r.files()) {
				t.Fatal("the refusal changed something")
			}
		})
	}
	// Caddy that is there already, as from EPEL.
	r := newRocky(t)
	r.write("/usr/bin/caddy", "")
	_, err := r.PlanInstallation(t.Context(), Caddy, route)
	wantCode(t, err, output.CodeInvalidRequest, "/usr/bin/caddy exists")
	for _, release := range []string{"ID=rocky\nVERSION_ID=10.1\n", "ID=\"centos\"\nVERSION_ID=\"9\"\n"} {
		r := newRocky(t)
		r.write("/etc/os-release", release)
		for _, kind := range []Kind{Caddy, Traefik} {
			if _, err := r.PlanInstallation(t.Context(), kind, route); err != nil {
				t.Errorf("%s %q: %v", kind, release, err)
			}
		}
	}
}

// TestTheNameOfTheKeyFitsIt computes the ID of the embedded key, by which rpm names it.
func TestTheNameOfTheKeyFitsIt(t *testing.T) {
	_, armored, _ := strings.Cut(strings.ReplaceAll(string(coprKey), "\r", ""), "\n\n")
	armored, _, _ = strings.Cut(armored, "\n=")
	packet, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(armored, "\n", ""))
	if err != nil || len(packet) < 3 || packet[0] != 0x99 {
		t.Fatalf("not a public key with a two byte length, err %v", err)
	}
	// The fingerprint of a version 4 key is the SHA-1 of its first packet.
	sum := sha1.Sum(packet[:3+int(packet[1])<<8+int(packet[2])])
	if got := "gpg-pubkey-" + hex.EncodeToString(sum[len(sum)-4:]); got != coprKeyName {
		t.Fatalf("the key is %s, not %s", got, coprKeyName)
	}
}
