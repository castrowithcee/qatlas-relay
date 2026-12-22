package proxy

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// The package source of Caddy for RHEL and related systems, the COPR repository of its vendor. Its packages are signed
// and its key is part of qrelay; the metadata is not signed.
const (
	coprBase = "https://download.copr.fedorainfracloud.org/results/@caddy/caddy/"
	coprID   = "copr:copr.fedorainfracloud.org:group_caddy:caddy"
	// The name that "dnf copr enable" gives the file, so that it finds this one instead of adding the source again.
	coprRepo    = "/etc/yum.repos.d/_copr:copr.fedorainfracloud.org:group_caddy:caddy.repo"
	coprKeyFile = "/etc/pki/rpm-gpg/RPM-GPG-KEY-caddy-stable"
	coprKeyName = "gpg-pubkey-d605147e" // of the key in the database of rpm
)

//go:embed caddy-copr.asc
var coprKey []byte

// coprArches are the architectures that the source has packages for, by their names in Go.
var coprArches = map[string]string{"amd64": "x86_64", "arm64": "aarch64"}

// rhelMajor returns "9" or "10" on RHEL and related systems of that version, and nothing elsewhere.
func rhelMajor(release string) string {
	if !hasID(release, "rhel", "centos", "rocky", "almalinux") {
		return ""
	}
	major, _, _ := strings.Cut(osValue(release, "VERSION_ID"), ".")
	if major != "9" && major != "10" {
		return ""
	}
	return major
}

func (h Host) checkCoprArch(major string) error {
	if coprArches[h.Arch] != "" {
		return nil
	}
	return &core.Error{Code: output.CodeInvalidRequest,
		Message:  fmt.Sprintf("the package source of Caddy has no package for RHEL %s on %s", major, h.Arch),
		NextStep: "Use --install traefik instead, or install and start Caddy yourself and repeat the command without --install."}
}

// findCaddyDNF completes the installation for dnf. It keeps a source that is there already.
func (h Host) findCaddyDNF(ctx context.Context, major string, i *Installation) error {
	id, err := h.knownCopr()
	if err != nil {
		return err
	}
	base := coprBase + "epel-" + major + "-$basearch/"
	i.Source, i.repo, i.Allows = base, id, h.ConnectBlocked(ctx)
	if id != "" {
		return nil
	}
	i.repo = coprID
	i.Files = []Change{{Path: h.path(coprKeyFile), After: coprKey},
		{Path: h.path(coprRepo), After: fmt.Appendf(nil, "[%s]\nname=Caddy (COPR @caddy/caddy)\nbaseurl=%s\ngpgcheck=1\nrepo_gpgcheck=0\ngpgkey=file://%s\nenabled=1\n",
			coprID, base, coprKeyFile)}}
	return nil
}

// knownCopr returns the ID under which dnf has the source of Caddy already, as after "dnf copr enable", or nothing.
func (h Host) knownCopr() (string, error) {
	dir := h.path("/etc/yum.repos.d")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".repo" {
			continue
		}
		text, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return "", err
		}
		section := ""
		for _, line := range strings.Split(string(text), "\n") {
			switch line = strings.TrimSpace(line); {
			case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
				section = line[1 : len(line)-1]
			case !strings.HasPrefix(line, "#") && section != "" && strings.Contains(line, "copr.fedorainfracloud.org/results/@caddy/caddy/"):
				return section, nil
			}
		}
	}
	return "", nil
}

// installCaddyDNF installs the package from its source alone, so EPEL does not offer its older one.
func (h Host) installCaddyDNF(ctx context.Context, i Installation, done *Steps) error {
	h.keepSwitch(ctx, done)
	h.keepAccount(ctx, done)
	if _, err := h.Run(ctx, Command{Argv: []string{"rpm", "-q", coprKeyName}}); err != nil {
		done.Add(func(ctx context.Context) error {
			if _, err := h.Run(ctx, Command{Argv: []string{"rpm", "-q", coprKeyName}}); err != nil {
				return nil // dnf did not get as far as importing it
			}
			return h.do(ctx, "rpm", "-e", coprKeyName)
		})
	}
	done.Add(func(ctx context.Context) error {
		return h.dnf(ctx, "--disablerepo=*", "--setopt=clean_requirements_on_remove=False", "remove", "caddy")
	})
	if err := h.dnf(ctx, "--repo="+i.repo, "--setopt=*.gpgcheck=1", "--setopt=install_weak_deps=False", "install", "caddy"); err != nil {
		return err
	}
	return h.do(ctx, "systemctl", "enable", "--quiet", "--now", "caddy")
}

// keepSwitch puts the SELinux switch back as it was: the package turns it on when installed and off when removed.
func (h Host) keepSwitch(ctx context.Context, done *Steps) {
	value := h.output(ctx, "getsebool", connectBoolean)
	if value == "" {
		return
	}
	on := strings.HasSuffix(value, "--> on")
	done.Add(func(ctx context.Context) error { return h.AllowConnect(ctx, on) })
}

// keepAccount removes what the package leaves behind: its folders, which were empty or missing before, and the user
// and group it created.
func (h Host) keepAccount(ctx context.Context, done *Steps) {
	exists := func(ctx context.Context, argv ...string) bool {
		_, err := h.Run(ctx, Command{Argv: argv})
		return err == nil
	}
	user, group := exists(ctx, "id", "-u", "caddy"), exists(ctx, "getent", "group", "caddy")
	done.Add(func(ctx context.Context) error {
		err := errors.Join(os.RemoveAll(h.path("/etc/caddy")), os.RemoveAll(h.path("/var/lib/caddy")))
		if !user && exists(ctx, "id", "-u", "caddy") {
			err = errors.Join(err, h.do(ctx, "userdel", "caddy"))
		}
		if !group && exists(ctx, "getent", "group", "caddy") {
			err = errors.Join(err, h.do(ctx, "groupdel", "caddy"))
		}
		return err
	})
}

// dnf runs dnf without questions.
func (h Host) dnf(ctx context.Context, args ...string) error {
	return h.do(ctx, append([]string{"dnf", "-q", "-y"}, args...)...)
}
