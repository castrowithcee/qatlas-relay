package proxy

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// Installation is a proxy that qrelay installs because none runs on this machine. Afterwards it is a proxy like any
// other: it stays when the relay goes, and other services can use it as well.
type Installation struct {
	Kind Kind
	// Source is where the vendor publishes the program.
	Source string
	// Version is empty where the package source decides.
	Version string
	// Files are what qrelay writes besides the program.
	Files []Change
	// Allows says that the package turns the SELinux switch on that lets web servers connect.
	Allows bool

	repo string // ID of the dnf source, empty elsewhere
}

// Updated reports whether the system updates the proxy with its other packages.
func (i Installation) Updated() bool { return i.Kind == Caddy }

// String names the program for people.
func (i Installation) String() string { return strings.TrimSpace(string(i.Kind) + " " + i.Version) }

// Steps are ways back, one for each change that was made.
type Steps []func(ctx context.Context) error

// Add puts a way back on top.
func (s *Steps) Add(step func(ctx context.Context) error) { *s = append(*s, step) }

// Back takes the changes back, the last one first. It goes on after an error and works although ctx has ended.
func (s Steps) Back(ctx context.Context) error {
	var err error
	for _, step := range slices.Backward(s) {
		err = errors.Join(err, step(context.WithoutCancel(ctx)))
	}
	return err
}

// The package source of Caddy for Debian and Ubuntu. Its key is part of qrelay, so apt accepts only packages that the
// vendor signed.
const (
	caddySource  = "https://dl.cloudsmith.io/public/caddy/stable/deb/debian"
	caddyRelease = "any-version" // its suite; naming it keeps apt from taking the package of another source
	caddyList    = "/etc/apt/sources.list.d/caddy-stable.list"
	caddyKeyring = "/usr/share/keyrings/caddy-stable-archive-keyring.asc"
)

//go:embed caddy-stable.asc
var caddyKey []byte

// PlanInstallation works out the installation of a proxy together with its route and changes nothing. The route is a
// preview: Plan makes the one to apply as soon as the proxy runs.
func (h Host) PlanInstallation(ctx context.Context, kind Kind, r Route) (Plan, error) {
	if err := r.Check(); err != nil {
		return Plan{}, err
	}
	if kind != Caddy && kind != Traefik {
		return Plan{}, &core.Error{Code: output.CodeUsage, Message: "qrelay does not install " + string(kind), NextStep: "Use caddy or traefik."}
	}
	if err := h.installable(ctx, kind); err != nil {
		return Plan{}, err
	}
	plan := Plan{Proxy: Proxy{Kind: kind, Listen: "127.0.0.1", Sources: loopback}, Install: &Installation{Kind: kind}}
	var routes []Change
	if kind == Caddy {
		if err := h.findCaddy(ctx, plan.Install); err != nil {
			return Plan{}, err
		}
		routes = []Change{{Path: h.path("/etc/caddy/" + caddyFile), After: []byte(caddyText(r))},
			{Path: h.path("/etc/caddy/Caddyfile"), Before: []byte{}, After: []byte(caddyImport)}}
	} else {
		if err := h.findTraefik(ctx, plan.Install); err != nil {
			return Plan{}, err
		}
		text, err := traefikText(r, "websecure", map[string]any{"certResolver": traefikResolver})
		if err != nil {
			return Plan{}, err
		}
		routes = []Change{{Path: h.path(traefikRoutes + "/" + traefikFile), After: []byte(text)}}
	}
	plan.Changes = append(slices.Clone(plan.Install.Files), routes...)
	return plan, nil
}

// findCaddy completes the installation with the package source of the system.
func (h Host) findCaddy(ctx context.Context, i *Installation) error {
	release, err := read(h.path("/etc/os-release"))
	if err != nil {
		return err
	}
	if major := rhelMajor(string(release)); major != "" {
		return h.findCaddyDNF(ctx, major, i)
	}
	i.Source = caddySource
	if known, err := h.knowsCaddySource(); err != nil || known {
		return err
	}
	i.Files = []Change{{Path: h.path(caddyKeyring), After: caddyKey},
		{Path: h.path(caddyList), After: fmt.Appendf(nil, "deb [signed-by=%s] %s %s main\n", caddyKeyring, caddySource, caddyRelease)}}
	return nil
}

// remains are the places a proxy uses. What is there belongs to somebody else, and an undone installation would
// delete it.
var remains = map[Kind][]string{
	Caddy: {"/usr/bin/caddy", "/usr/local/bin/caddy", "/etc/caddy", "/var/lib/caddy", "/etc/systemd/system/caddy.service"},
	Traefik: {traefikProgram, "/usr/bin/traefik", "/etc/traefik", traefikState, traefikUnit,
		"/usr/lib/systemd/system/traefik.service"},
}

// installable refuses a machine on which the proxy could not run or would meet what is there already.
func (h Host) installable(ctx context.Context, kind Kind) error {
	release, err := read(h.path("/etc/os-release"))
	if err != nil {
		return err
	}
	major := rhelMajor(string(release))
	if !isDebian(string(release)) && major == "" {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "qrelay installs a reverse proxy only on Debian, Ubuntu and RHEL 9 or 10 with related systems",
			NextStep: "Install and start Caddy, Traefik or nginx yourself, then repeat the command without --install."}
	}
	if kind == Caddy && major != "" {
		if err := h.checkCoprArch(major); err != nil {
			return err
		}
	}
	for _, port := range []string{"443", "80"} {
		if owners := h.Owners(ctx, port); len(owners) > 0 {
			return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("port %s is in use by %s", port, strings.Join(owners, ", ")),
				NextStep: "A reverse proxy needs the ports 80 and 443. Stop this program, then repeat the command."}
		}
	}
	for _, p := range remains[kind] {
		there, err := occupied(h.path(p))
		if err != nil {
			return err
		}
		if there {
			return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("%s was installed here before: %s exists", kind, p),
				NextStep: "Start it and repeat the command without --install, or remove it with its files first."}
		}
	}
	return nil
}

func isDebian(release string) bool { return hasID(release, "debian", "ubuntu") }

// hasID reports whether ID or ID_LIKE of os-release names one of ids.
func hasID(release string, ids ...string) bool {
	for _, id := range strings.Fields(osValue(release, "ID") + " " + osValue(release, "ID_LIKE")) {
		if slices.Contains(ids, id) {
			return true
		}
	}
	return false
}

// osValue returns a value of os-release without its quotes.
func osValue(release, name string) string {
	for _, line := range strings.Split(release, "\n") {
		if key, value, _ := strings.Cut(strings.TrimSpace(line), "="); key == name {
			return strings.Trim(value, `"'`)
		}
	}
	return ""
}

// occupied reports whether there is something at path. An empty folder is nothing.
func occupied(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !info.IsDir() {
		return err == nil, err
	}
	entries, err := os.ReadDir(path)
	return len(entries) > 0, err
}

// knowsCaddySource reports whether apt has the package source of Caddy already. A second entry for the same source
// with another key would stop apt for the whole machine.
func (h Host) knowsCaddySource() (bool, error) {
	dir := h.path("/etc/apt/sources.list.d")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		if ext := filepath.Ext(e.Name()); ext != ".list" && ext != ".sources" {
			continue
		}
		text, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return false, err
		}
		if strings.Contains(string(text), "dl.cloudsmith.io/public/caddy/stable/") {
			return true, nil
		}
	}
	return false, nil
}

// Install installs the proxy and starts its service. The returned steps remove it again; after an error nothing of it
// is left.
func (h Host) Install(ctx context.Context, i Installation) (Steps, error) {
	// The way back deletes what the proxy uses, so nothing of somebody else may be there.
	if err := h.installable(ctx, i.Kind); err != nil {
		return nil, err
	}
	var done Steps
	install := h.installTraefik
	if i.Kind == Caddy {
		install = h.installCaddy
	} else {
		done.Add(h.cleanTraefik)
	}
	err := h.writeNew(i.Files, &done)
	if err == nil {
		err = install(ctx, i, &done)
	}
	if err == nil {
		return done, nil
	}
	err = errors.Join(err, done.Back(ctx))
	return nil, &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("%s was not installed: %v", i.Kind, err),
		NextStep: "Fix the cause and repeat the command, or install and start a reverse proxy yourself."}
}

// writeNew writes files that do not exist yet.
func (h Host) writeNew(files []Change, done *Steps) error {
	for _, f := range files {
		if there, err := occupied(f.Path); err != nil || there {
			return errors.Join(err, fmt.Errorf("%s exists already", f.Path))
		}
		if err := os.MkdirAll(filepath.Dir(f.Path), 0o755); err != nil {
			return err
		}
		done.Add(func(context.Context) error { return removed(f.Path) })
		if err := write(f.Path, f.After); err != nil {
			return err
		}
	}
	return nil
}

// removed removes a file that may be gone already.
func removed(path string) error {
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// apt runs apt-get without questions and without restarting other services.
func (h Host) apt(ctx context.Context, args ...string) error {
	return h.do(ctx, append([]string{"env", "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_SUSPEND=1", "apt-get", "-q", "-y",
		"-o", "DPkg::Lock::Timeout=120"}, args...)...)
}

func (h Host) do(ctx context.Context, argv ...string) error {
	_, err := h.Run(ctx, Command{Argv: argv})
	return err
}

func (h Host) installCaddy(ctx context.Context, i Installation, done *Steps) error {
	if i.repo != "" {
		return h.installCaddyDNF(ctx, i, done)
	}
	update := []string{"update"}
	if len(i.Files) > 0 {
		// Only the new source, so that another one that does not answer is no obstacle.
		update = append(update, "-o", "Dir::Etc::sourcelist="+caddyList, "-o", "Dir::Etc::sourceparts=-", "-o", "APT::Get::List-Cleanup=0")
	}
	if err := h.apt(ctx, update...); err != nil {
		return err
	}
	done.Add(func(ctx context.Context) error { return h.apt(ctx, "purge", "caddy") })
	if err := h.apt(ctx, "install", "--no-install-recommends", "-t", caddyRelease, "caddy"); err != nil {
		return err
	}
	// The package hides it when the service does not start.
	return h.do(ctx, "systemctl", "enable", "--quiet", "--now", "caddy")
}

// systemUser creates the unprivileged user of a service. It refuses the account of a person with that name.
func (h Host) systemUser(ctx context.Context, name, home string, done *Steps) error {
	if out, err := h.Run(ctx, Command{Argv: []string{"id", "-u", name}}); err == nil {
		if uid, err := strconv.Atoi(strings.TrimSpace(out)); err != nil || uid == 0 || uid > maxSystemUID {
			return fmt.Errorf("the user %s exists and is not a system user", name)
		}
		return nil
	}
	if err := h.do(ctx, "useradd", "--system", "--user-group", "--no-create-home", "--home-dir", home, "--shell", "/usr/sbin/nologin", name); err != nil {
		return err
	}
	done.Add(func(ctx context.Context) error { return h.do(ctx, "userdel", name) })
	return nil
}
