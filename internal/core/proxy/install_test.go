package proxy

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/output"
)

const debian = "PRETTY_NAME=\"Debian GNU/Linux\"\nID=debian\n"

// newBareWorld is a Debian without a proxy. Its package manager and its services only exist as far as the
// installation looks at them, and the releases of Traefik come from a server of the test.
func newBareWorld(t *testing.T) *world {
	w := newWorld(t)
	w.write("/etc/os-release", debian)
	w.users = map[string]string{}
	w.Arch = "amd64"
	w.HTTP = http.DefaultClient
	w.Releases = releases(t, "v3.9.1", false)
	return w
}

// installs plays what the system does for an installation.
func (w *world) installs(c Command) (string, error) {
	line := strings.Join(c.Argv, " ")
	switch {
	case strings.Contains(line, " install ") && strings.HasSuffix(line, " caddy"):
		w.write("/etc/caddy/Caddyfile", ":80 {\n\tfile_server\n}\n")
		w.procs = []Process{caddyProcess}
	case strings.HasSuffix(line, " purge caddy"):
		w.procs = nil
		return "", os.RemoveAll(filepath.Join(w.Root, "etc/caddy"))
	case line == "systemctl enable --quiet --now traefik":
		p := traefikProcess
		p.Args = []string{"--configFile=/etc/traefik/traefik.yml"}
		w.procs = []Process{p}
	case line == "systemctl disable --quiet --now traefik":
		w.procs = nil
	case c.Argv[0] == "id":
		if uid, ok := w.users[c.Argv[2]]; ok {
			return uid + "\n", nil
		}
		return "", errors.New("no such user")
	case c.Argv[0] == "useradd":
		w.users[c.Argv[len(c.Argv)-1]] = "997"
	case c.Argv[0] == "userdel":
		delete(w.users, c.Argv[1])
	}
	return "", nil
}

// releases serves one release of Traefik like its vendor, with a wrong checksum if forged.
func releases(t *testing.T, version string, forged bool) string {
	t.Helper()
	var archive bytes.Buffer
	packed := gzip.NewWriter(&archive)
	files := tar.NewWriter(packed)
	for _, f := range [][2]string{{"LICENSE.md", "license"}, {"traefik", "the program"}} {
		if err := files.WriteHeader(&tar.Header{Name: f[0], Mode: 0o755, Size: int64(len(f[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := files.Write([]byte(f[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(files.Close(), packed.Close()); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(archive.Bytes())
	if forged {
		sum[0]++
	}
	name := fmt.Sprintf("traefik_%s_linux_%s.tar.gz", version, runtime.GOARCH)
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/tag/"+version, http.StatusFound)
	})
	mux.HandleFunc("/download/"+version+"/"+name, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive.Bytes()) })
	mux.HandleFunc("/download/"+version+"/traefik_"+version+"_checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%064d  traefik_%s_linux_386.tar.gz\n%x  %s\n", 0, version, sum, name)
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s.URL
}

// wantPreviewed fails unless the person has seen every change of plan before.
func wantPreviewed(t *testing.T, preview, plan Plan) {
	t.Helper()
	for _, c := range plan.Changes {
		_, want := c.Effect()
		if !slices.ContainsFunc(preview.Changes, func(p Change) bool {
			_, text := p.Effect()
			return p.Path == c.Path && text == want
		}) {
			t.Errorf("the preview misses the change of %s:\n%s", c.Path, want)
		}
	}
}

func TestInstallation(t *testing.T) {
	for _, kind := range []Kind{Caddy, Traefik} {
		t.Run(string(kind), func(t *testing.T) {
			w := newBareWorld(t)
			before := w.files()
			preview, err := w.PlanInstallation(t.Context(), kind, route)
			if err != nil {
				t.Fatal(err)
			}
			if !same(before, w.files()) || w.called("install") || w.called("enable") {
				t.Fatal("the plan changed something")
			}
			if text := preview.Preview(); !strings.Contains(text, "Installs "+preview.Install.String()+" from "+preview.Install.Source) ||
				strings.Contains(text, "does not update") != (kind == Traefik) {
				t.Errorf("preview:\n%s", text)
			}

			done, err := w.Install(t.Context(), *preview.Install)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := w.plan(route, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := w.Apply(t.Context(), plan); err != nil {
				t.Fatal(err)
			}
			wantPreviewed(t, preview, plan)
			if err := errors.Join(w.Undo(t.Context(), plan), done.Back(t.Context())); err != nil {
				t.Fatal(err)
			}
			wantSame(t, w, before)
			if there, _ := occupied(filepath.Join(w.Root, "etc/traefik")); there {
				t.Error("a folder is left")
			}
		})
	}
}

func TestInstalledCaddyComesFromItsVendor(t *testing.T) {
	w := newBareWorld(t)
	plan, err := w.PlanInstallation(t.Context(), Caddy, route)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Install(t.Context(), *plan.Install); err != nil {
		t.Fatal(err)
	}
	if !w.called("-t any-version caddy") || !strings.Contains(w.read(caddyList), "[signed-by="+caddyKeyring+"] https://dl.cloudsmith.io/") ||
		!strings.HasPrefix(w.read(caddyKeyring), "-----BEGIN PGP PUBLIC KEY BLOCK-----") {
		t.Fatalf("calls %v, files %v", w.calls, w.files())
	}

	// A source that is there already stays alone.
	w = newBareWorld(t)
	w.write("/etc/apt/sources.list.d/mine.sources", "URIs: https://dl.cloudsmith.io/public/caddy/stable/deb/debian\n")
	if plan, err = w.PlanInstallation(t.Context(), Caddy, route); err != nil || len(plan.Install.Files) != 0 {
		t.Fatalf("files %v, err %v", plan.Install.Files, err)
	}
}

func TestInstalledTraefik(t *testing.T) {
	w := newBareWorld(t)
	plan, err := w.PlanInstallation(t.Context(), Traefik, route)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Install(t.Context(), *plan.Install); err != nil {
		t.Fatal(err)
	}
	if got := w.read(traefikProgram); got != "the program" {
		t.Fatalf("program %q", got)
	}
	if info, err := os.Stat(filepath.Join(w.Root, traefikProgram)); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v, err %v", info, err)
	}
	var config map[string]any
	if err := yaml.Unmarshal([]byte(w.read("/etc/traefik/traefik.yml")), &config); err != nil {
		t.Fatal(err)
	}
	keys := traefikKeys{}
	flatten(keys, "", config)
	if keys.get("providers.file.directory") != traefikRoutes || keys.get("certificatesResolvers."+traefikResolver+".acme.storage") != traefikState+"/acme.json" {
		t.Fatalf("got %v", keys)
	}
}

// TestAFailedInstallationLeavesNothing breaks every step once.
func TestAFailedInstallationLeavesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		kind Kind
		fail string
		mess func(w *world)
	}{
		"update":       {kind: Caddy, fail: " update "},
		"package":      {kind: Caddy, fail: " install "},
		"caddy start":  {kind: Caddy, fail: "enable --quiet --now caddy"},
		"user":         {kind: Traefik, fail: "useradd"},
		"start":        {kind: Traefik, fail: "enable --quiet --now traefik"},
		"person":       {kind: Traefik, mess: func(w *world) { w.users["traefik"] = "1000" }},
		"wrong sum":    {kind: Traefik, mess: func(w *world) { w.Releases = releases(w.t, "v3.9.1", true) }},
		"gone release": {kind: Traefik, mess: func(w *world) { w.Releases = releases(w.t, "v3.9.2", false) }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newBareWorld(t)
			before := w.files()
			plan, err := w.PlanInstallation(t.Context(), c.kind, route)
			if err != nil {
				t.Fatal(err)
			}
			w.fail = c.fail
			if c.mess != nil {
				c.mess(w)
			}
			users := len(w.users)
			_, err = w.Install(t.Context(), *plan.Install)
			wantCode(t, err, output.CodeRuntime, string(c.kind)+" was not installed")
			if !same(before, w.files()) || len(w.users) != users || len(w.procs) != 0 {
				t.Fatalf("left: %v, users %v", w.files(), w.users)
			}
		})
	}
}

func TestInstallationRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		kind Kind
		mess func(w *world)
		code output.Code
		text string
	}{
		"nginx":          {Nginx, func(*world) {}, output.CodeUsage, "does not install nginx"},
		"another system": {Caddy, func(w *world) { w.write("/etc/os-release", "ID=fedora\n") }, output.CodeInvalidRequest, "only on Debian, Ubuntu and RHEL"},
		"port in use": {Caddy, func(w *world) {
			w.owners = `LISTEN 0 511 *:443 *:* users:(("apache2",pid=7,fd=4),("apache2",pid=8,fd=4))`
		}, output.CodeInvalidRequest, "port 443 is in use by apache2"},
		"old Caddy":    {Caddy, func(w *world) { w.write("/etc/caddy/Caddyfile", "") }, output.CodeInvalidRequest, "/etc/caddy exists"},
		"old Traefik":  {Traefik, func(w *world) { w.write("/var/lib/traefik/acme.json", "") }, output.CodeInvalidRequest, "/var/lib/traefik exists"},
		"next Traefik": {Traefik, func(w *world) { w.Releases = releases(w.t, "v4.0.0", false) }, output.CodeRuntime, "only Traefik 3"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newBareWorld(t)
			c.mess(w)
			_, err := w.PlanInstallation(t.Context(), c.kind, route)
			wantCode(t, err, c.code, c.text)
		})
	}
	// What appears between the question and the answer stays untouched.
	w := newBareWorld(t)
	plan, err := w.PlanInstallation(t.Context(), Traefik, route)
	if err != nil {
		t.Fatal(err)
	}
	w.write("/var/lib/traefik/acme.json", "mine")
	before := w.files()
	if _, err := w.Install(t.Context(), *plan.Install); err == nil || !same(before, w.files()) {
		t.Fatalf("err %v, files %v", err, w.files())
	}
}

// wantSame fails unless the machine is as it was, without users and proxies.
func wantSame(t *testing.T, w *world, before map[string]string) {
	t.Helper()
	if !same(before, w.files()) || len(w.users) != 0 || len(w.procs) != 0 {
		t.Fatalf("left: %v, users %v", w.files(), w.users)
	}
}

func TestStepsGoBackInOrder(t *testing.T) {
	var got []int
	var s Steps
	for i := range 3 {
		s.Add(func(ctx context.Context) error {
			got = append(got, i)
			return errors.Join(ctx.Err(), fmt.Errorf("step %d", i))
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.Back(ctx); err == nil || errors.Is(err, context.Canceled) || !slices.Equal(got, []int{2, 1, 0}) {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestStopAndStart(t *testing.T) {
	container := caddyProcess
	container.Container = strings.Repeat("a", 64)
	for name, c := range map[string]struct {
		process     Process
		enabled     string
		stop, start []string
	}{
		"service": {process: caddyProcess, enabled: "enabled\n",
			stop: []string{"systemctl disable --quiet --now caddy.service"}, start: []string{"systemctl reset-failed caddy.service", "systemctl enable --quiet --now caddy.service"}},
		"service that does not start with the machine": {process: caddyProcess, enabled: "static\n",
			stop: []string{"systemctl stop caddy.service"}, start: []string{"systemctl reset-failed caddy.service", "systemctl start caddy.service"}},
		"container": {process: container,
			stop:  []string{"docker update --restart=no web", "docker stop web"},
			start: []string{"docker update --restart=on-failure:3 web", "docker start web"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			c.process.Cgroup = "0::/system.slice/caddy.service\n"
			w.procs = []Process{c.process}
			w.cgroups[77] = c.process.Cgroup
			w.docker[container.Container] = strings.Replace(inspected("web", "host", "", ""), `"NetworkMode"`,
				`"RestartPolicy":{"Name":"on-failure","MaximumRetryCount":3},"NetworkMode"`, 1)
			run := w.Run
			w.Run = func(ctx context.Context, cmd Command) (string, error) {
				if slices.Contains(cmd.Argv, "is-enabled") {
					return c.enabled, nil
				}
				return run(ctx, cmd)
			}
			p, err := w.Find(t.Context(), Any)
			if err != nil {
				t.Fatal(err)
			}
			s, err := w.Stoppable(t.Context(), p)
			if err != nil {
				t.Fatal(err)
			}
			for _, step := range []struct {
				do   func(context.Context, Stopped) error
				want []string
			}{{w.Stop, c.stop}, {w.Start, c.start}} {
				w.calls = nil
				if err := step.do(t.Context(), s); err != nil || !slices.Equal(w.calls, step.want) {
					t.Fatalf("calls %q, want %q, err %v", w.calls, step.want, err)
				}
			}
			// One that does not stop goes on.
			w.calls, w.fail = nil, c.stop[len(c.stop)-1]
			if err := w.Stop(t.Context(), s); err == nil || !w.called(c.start[len(c.start)-1]) {
				t.Fatalf("calls %q, err %v", w.calls, err)
			}
		})
	}
}

func TestOnlyAServiceIsStopped(t *testing.T) {
	w := newWorld(t)
	p := caddyProcess
	p.Cgroup = "0::/user.slice/session-1.scope\n"
	w.procs = []Process{p}
	found, err := w.Find(t.Context(), Any)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Stoppable(t.Context(), found)
	wantCode(t, err, output.CodeInvalidRequest, "no service of systemd")
}
