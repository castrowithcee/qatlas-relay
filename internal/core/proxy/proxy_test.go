package proxy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// world is a machine below a temporary folder whose proxies are played by the test.
type world struct {
	Host
	t       *testing.T
	procs   []Process
	calls   []string
	fail    string // a command that contains it fails
	owners  string // what ss prints
	docker  map[string]string
	cgroups map[int]string
	users   map[string]string // user IDs, set where an installation may change the machine
	warning string            // what nginx -T prints besides the configuration
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, docker: map[string]string{}, cgroups: map[int]string{}}
	w.Host = Host{Root: t.TempDir(), Run: w.run, Processes: func() ([]Process, error) { return slices.Clone(w.procs), nil },
		Cgroup: func(pid int) (string, error) { return w.cgroups[pid], nil }}
	return w
}

func (w *world) run(_ context.Context, c Command) (string, error) {
	line := strings.Join(c.Argv, " ")
	w.calls = append(w.calls, line)
	if w.fail != "" && strings.Contains(line, w.fail) {
		return "", errors.New("exit status 1: refused")
	}
	switch {
	case c.Argv[0] == "ss":
		return w.owners, nil
	case strings.HasPrefix(line, "docker inspect"):
		text, ok := w.docker[c.Argv[len(c.Argv)-1]]
		if !ok {
			return "", errors.New("no such container")
		}
		return text, nil
	case strings.HasSuffix(line, " -T"):
		return w.nginxDump(), nil
	case w.users != nil:
		return w.installs(c)
	}
	return "", nil
}

// nginxDump prints the files as nginx -T does, with everything in conf.d.
func (w *world) nginxDump() string {
	out := w.warning + "\n# configuration file /etc/nginx/nginx.conf:\n" + w.read("/etc/nginx/nginx.conf")
	files, _ := filepath.Glob(filepath.Join(w.Root, "etc/nginx/conf.d/*.conf"))
	for _, f := range files {
		name := strings.TrimPrefix(f, w.Root)
		out += "\n# configuration file " + filepath.ToSlash(name) + ":\n" + w.read(name)
	}
	return out
}

func (w *world) write(path, text string) {
	w.t.Helper()
	full := filepath.Join(w.Root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o640); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) read(path string) string {
	b, err := os.ReadFile(filepath.Join(w.Root, path))
	if err != nil {
		return ""
	}
	return string(b)
}

// files returns the content of every file, to see whether something changed.
func (w *world) files() map[string]string {
	out := map[string]string{}
	err := fs.WalkDir(os.DirFS(w.Root), ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out[path] = w.read(path)
		}
		return err
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

func same(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func (w *world) plan(r Route, old *Record) (Plan, error) {
	w.t.Helper()
	p, err := w.Find(w.t.Context(), "")
	if err != nil {
		w.t.Fatal(err)
	}
	return w.Plan(w.t.Context(), p, r, old)
}

func (w *world) called(part string) bool {
	return slices.ContainsFunc(w.calls, func(c string) bool { return strings.Contains(c, part) })
}

func wantCode(t *testing.T, err error, code output.Code, text string) {
	t.Helper()
	var e *core.Error
	if !errors.As(err, &e) || e.Code != code || e.NextStep == "" || !strings.Contains(e.Message, text) {
		t.Fatalf("got %v, want %s with %q", err, code, text)
	}
}

var (
	caddyProcess = Process{PID: 1, Name: "caddy", Executable: "/usr/bin/caddy", UID: 998,
		Args: []string{"run", "--environ", "--config", "/etc/caddy/Caddyfile"}}
	nginxProcess   = Process{PID: 2, Name: "nginx", Executable: "/usr/sbin/nginx", Args: strings.Fields("master process /usr/sbin/nginx -g daemon on;")}
	nginxWorker    = Process{PID: 3, Name: "nginx", Executable: "/usr/sbin/nginx", Args: strings.Fields("worker process")}
	traefikProcess = Process{PID: 4, Name: "traefik", Executable: "/usr/local/bin/traefik"}
)

// proxies are the three proxies as programs of the system, each with a site of somebody else.
var proxies = map[Kind]func(w *world){
	Caddy: func(w *world) {
		w.procs = []Process{caddyProcess}
		w.write("/etc/caddy/Caddyfile", "other.example {\n\trespond hello\n}\n")
	},
	Nginx: func(w *world) {
		w.procs = []Process{nginxProcess, nginxWorker}
		w.write("/etc/nginx/nginx.conf", "http {\n\tinclude /etc/nginx/mime.types;\n\tinclude conf.d/*.conf;\n}\n")
		w.write("/etc/nginx/conf.d/other.conf", "server {\n\tlisten 443 ssl;\n\tserver_name other.example;\n}\n")
		w.write("/etc/letsencrypt/live/relay.example/fullchain.pem", "certificate")
	},
	Traefik: func(w *world) {
		w.procs = []Process{traefikProcess}
		w.write("/etc/traefik/traefik.yml", "entryPoints:\n  web:\n    address: \":80\"\n  websecure:\n    address: \":443\"\n"+
			"certificatesResolvers:\n  leTest:\n    acme:\n      email: a@example.org\nproviders:\n  file:\n    directory: /etc/traefik/dynamic\n")
		w.write("/etc/traefik/dynamic/other.yml", "http:\n  routers:\n    other:\n      rule: Host(`other.example`)\n      service: other\n")
	},
}

var route = Route{Domain: "relay.example", Target: "127.0.0.1:4480"}

func TestRouteOfEachProxy(t *testing.T) {
	for kind, setUp := range proxies {
		t.Run(string(kind), func(t *testing.T) {
			w := newWorld(t)
			setUp(w)
			before := w.files()
			plan, err := w.plan(route, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !same(before, w.files()) || w.called("reload") {
				t.Fatal("the plan changed something")
			}
			for _, text := range []string{"relay.example", "127.0.0.1:4480", plan.Record.File} {
				if !strings.Contains(plan.Preview(), text) {
					t.Errorf("the preview misses %q:\n%s", text, plan.Preview())
				}
			}
			if err := w.Apply(t.Context(), plan); err != nil {
				t.Fatal(err)
			}
			after := w.files()
			for path, text := range before {
				if !strings.HasPrefix(after[path], text) {
					t.Errorf("an entry of %s changed:\n%s", path, after[path])
				}
			}

			// A second setup finds nothing to do and still knows what to take back.
			again, err := w.plan(route, &plan.Record)
			if err != nil || len(again.Changes) != 0 || again.Record != plan.Record {
				t.Fatalf("again: %+v, err %v", again, err)
			}
			if err := w.Remove(t.Context(), again.Record); err != nil {
				t.Fatal(err)
			}
			if !same(before, w.files()) {
				t.Fatalf("left after the removal: %v", w.files())
			}
		})
	}
}

func TestARefusingProxyStaysAsItWas(t *testing.T) {
	for kind, step := range map[Kind][]string{Caddy: {"validate", "reload"}, Nginx: {"-s reload"}} {
		for _, fail := range step {
			w := newWorld(t)
			proxies[kind](w)
			before := w.files()
			plan, err := w.plan(route, nil)
			if err != nil {
				t.Fatal(err)
			}
			w.fail = fail
			wantCode(t, w.Apply(t.Context(), plan), output.CodeInvalidRequest, "does not accept the route")
			if !same(before, w.files()) {
				t.Errorf("%s, %s: left %v", kind, fail, w.files())
			}
			if fail == "validate" && w.called("reload") {
				t.Errorf("%s loaded a refused configuration", kind)
			}
		}
	}

	// nginx accepts a second server of the same name and ignores it.
	w := newWorld(t)
	proxies[Nginx](w)
	before := w.files()
	plan, err := w.plan(route, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.warning = `nginx: [warn] conflicting server name "relay.example" on 0.0.0.0:443, ignored`
	wantCode(t, w.Apply(t.Context(), plan), output.CodeInvalidRequest, "conflicting server name")
	if !same(before, w.files()) || w.called("-s reload") {
		t.Errorf("left %v after %v", w.files(), w.calls)
	}

	// Traefik has no check of its own, so a conflict shows before anything is written.
	w = newWorld(t)
	proxies[Traefik](w)
	w.write("/etc/traefik/dynamic/mine.yml", "http:\n  routers:\n    mine:\n      rule: Host(`relay.example`)\n")
	before = w.files()
	_, err = w.plan(route, nil)
	wantCode(t, err, output.CodeInvalidRequest, "already has a route")
	if !same(before, w.files()) {
		t.Errorf("left %v", w.files())
	}
}

func TestUndo(t *testing.T) {
	for kind, setUp := range proxies {
		w := newWorld(t)
		setUp(w)
		before := w.files()
		plan, err := w.plan(route, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(w.Apply(t.Context(), plan), w.Undo(t.Context(), plan)); err != nil || !same(before, w.files()) {
			t.Errorf("%s: err %v, left %v", kind, err, w.files())
		}
	}
}

func TestNothingIsOverwritten(t *testing.T) {
	w := newWorld(t)
	proxies[Caddy](w)
	w.write("/etc/caddy/qrelay.caddy", "mine")
	_, err := w.plan(route, nil)
	wantCode(t, err, output.CodeInvalidRequest, "does not belong to qrelay")

	w = newWorld(t)
	proxies[Caddy](w)
	plan, err := w.plan(route, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.write("/etc/caddy/Caddyfile", "changed.example {\n}\n")
	wantCode(t, w.Apply(t.Context(), plan), output.CodeInvalidRequest, "changed in the meantime")
	if got := w.read("/etc/caddy/Caddyfile"); got != "changed.example {\n}\n" || w.read("/etc/caddy/qrelay.caddy") != "" {
		t.Fatalf("got %q", got)
	}
}

func TestCaddyUsesAnImportedFolder(t *testing.T) {
	for text, want := range map[string]string{
		"import conf.d/*\n":                          "/etc/caddy/conf.d/qrelay.caddy",
		"import /srv/sites/*.caddy\n":                "/srv/sites/qrelay.caddy",
		"import sites/*.conf\n":                      "",
		"(common) {\n\theader X 1\n}\nimport common": "",
		"other.example {\n\timport parts/*\n}\n":     "",
		"# import conf.d/*\n":                        "",
	} {
		if got := importedAs(text, "/etc/caddy"); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestTraefikSettings(t *testing.T) {
	args := func(more ...string) []string {
		return append([]string{"--entryPoints.secure.address=:443", "--providers.file.directory", "/routes"}, more...)
	}
	for name, c := range map[string]struct {
		args, env []string
		resolver  string
		want      string // part of the file
		refused   string
	}{
		"no certificate": {args: args(), want: "tls: {}"},
		"one resolver":   {args: args("--certificatesresolvers.le.acme.tlschallenge=true"), want: "certResolver: le"},
		"entry point":    {args: args("--entrypoints.secure.http.tls=true"), want: "service: qrelay\n"},
		"two resolvers":  {args: args("--certificatesresolvers.a.acme.email=x", "--certificatesresolvers.b.acme.email=x"), refused: "a, b"},
		"a named one":    {args: args("--certificatesresolvers.a.acme.email=x", "--certificatesresolvers.b.acme.email=x"), resolver: "b", want: "certResolver: b"},
		"environment":    {env: []string{"TRAEFIK_ENTRYPOINTS_web_ADDRESS=:443/tcp", "TRAEFIK_PROVIDERS_FILE_DIRECTORY=/routes"}, want: "- web"},
		"no folder":      {args: []string{"--entrypoints.web.address=:443"}, refused: "watches no folder"},
		"no entry point": {args: []string{"--entrypoints.web.address=:80", "--providers.file.directory=/routes"}, refused: "no entry point"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			p := traefikProcess
			p.Args, p.Env = c.args, c.env
			w.procs = []Process{p}
			w.write("/routes/other.yml", "")
			r := route
			r.Resolver = c.resolver
			plan, err := w.plan(r, nil)
			if c.refused != "" {
				wantCode(t, err, output.CodeInvalidRequest, c.refused)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if text := string(plan.Changes[0].After); !strings.Contains(text, c.want) || name == "entry point" && strings.Contains(text, "tls") {
				t.Errorf("got:\n%s", text)
			}
		})
	}
}

func TestNginxNeedsACertificate(t *testing.T) {
	w := newWorld(t)
	proxies[Nginx](w)
	r := route
	r.Domain = "new.example"
	_, err := w.plan(r, nil)
	wantCode(t, err, output.CodeInvalidRequest, "needs a certificate")
	r.Certificate, r.Key = "/etc/ssl/new.pem", "/etc/ssl/new.key"
	plan, err := w.plan(r, nil)
	if err != nil || !strings.Contains(string(plan.Changes[0].After), "ssl_certificate /etc/ssl/new.pem;") {
		t.Fatalf("got %+v, err %v", plan, err)
	}
}

func TestRouteRefusesWhatCouldMeanMore(t *testing.T) {
	for _, r := range []Route{{}, {Domain: "relay"}, {Domain: "a b.example"}, {Domain: "relay.example {"}, {Domain: "-a.example"},
		{Domain: "Relay.example"}, {Domain: "relay.example", Certificate: "/a;b", Key: "/k"}, {Domain: "relay.example", Certificate: "/a"},
		{Domain: "relay.example", Resolver: "a b"}} {
		wantCode(t, r.Check(), output.CodeUsage, "")
	}
	if err := (Route{Domain: "relay-1.example.org"}).Check(); err != nil {
		t.Fatal(err)
	}
}

// inspected is a container as docker describes it.
func inspected(name, network, ports, mounts string) string {
	return fmt.Sprintf(`[{"Name":"/%s","State":{"Pid":77},"HostConfig":{"NetworkMode":"%s"},"Mounts":[%s],"NetworkSettings":{"Ports":{%s},
		"Networks":{"web":{"Gateway":"172.18.0.1","IPAddress":"172.18.0.5","IPPrefixLen":16}}}}]`, name, network, mounts, ports)
}

func TestFind(t *testing.T) {
	web := `"8443/tcp":[{"HostIp":"0.0.0.0","HostPort":"443"}]`
	inside := func(p Process, id string) Process { p.Container = id; return p }
	person := caddyProcess
	person.UID = 1000
	for name, c := range map[string]struct {
		procs   []Process
		owners  string
		docker  map[string]string
		want    Kind
		find    string
		refused string
	}{
		"nothing":              {refused: "no reverse proxy"},
		"the only one":         {procs: []Process{nginxProcess, nginxWorker}, find: "nginx"},
		"program of a person":  {procs: []Process{person}, refused: "no reverse proxy"},
		"who has the port":     {procs: []Process{caddyProcess, nginxProcess}, owners: `LISTEN 0 511 *:443 *:* users:(("nginx",pid=2,fd=6))`, find: "nginx"},
		"somebody else has it": {procs: []Process{caddyProcess}, owners: `LISTEN 0 511 *:443 *:* users:(("other",pid=9,fd=6))`, refused: "port 443 is in use by other on *:443, so caddy cannot serve it"},
		"has one address":      {procs: []Process{caddyProcess}, owners: `LISTEN 0 511 127.0.0.2:443 0.0.0.0:* users:(("other",pid=9,fd=6))`, refused: "in use by other on 127.0.0.2:443, so caddy"},
		"both have an address": {procs: []Process{caddyProcess}, owners: "LISTEN 0 511 127.0.0.2:443 0.0.0.0:* users:((\"other\",pid=9,fd=6))\n" +
			"LISTEN 0 511 127.0.0.1:443 0.0.0.0:* users:((\"caddy\",pid=1,fd=6))", find: "caddy"},
		"named, but kept from it": {procs: []Process{caddyProcess, inside(traefikProcess, "a")}, want: Caddy, docker: map[string]string{"a": inspected("edge", "web", web, "")},
			owners: `LISTEN 0 511 0.0.0.0:443 0.0.0.0:* users:(("docker-proxy",pid=9,fd=6))`, refused: "in use by docker-proxy on 0.0.0.0:443, so caddy"},
		"two":                     {procs: []Process{caddyProcess, nginxProcess}, refused: "several"},
		"two, one named":          {procs: []Process{caddyProcess, nginxProcess}, want: Caddy, find: "caddy"},
		"container on the port":   {procs: []Process{inside(traefikProcess, "a"), inside(nginxProcess, "b")}, docker: map[string]string{"a": inspected("edge", "web", web, ""), "b": inspected("app", "web", "", "")}, find: "traefik in the container edge"},
		"container, host network": {procs: []Process{inside(caddyProcess, "a")}, docker: map[string]string{"a": inspected("edge", "host", "", "")}, find: "caddy in the container edge"},
		"unreadable container":    {procs: []Process{inside(caddyProcess, "a")}, refused: "no such container"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.procs, w.owners = c.procs, c.owners
			if c.docker != nil {
				w.docker = c.docker
			}
			p, err := w.Find(t.Context(), c.want)
			if c.refused != "" {
				var e *core.Error
				if !errors.As(err, &e) || !strings.Contains(e.Message, c.refused) || e.NextStep == "" {
					t.Fatalf("got %v, want %q", err, c.refused)
				}
				return
			}
			if err != nil || p.String() != c.find {
				t.Fatalf("got %s, err %v, want %s", p, err, c.find)
			}
		})
	}
}

func TestContainer(t *testing.T) {
	w := newWorld(t)
	p := caddyProcess
	p.Container = "a"
	w.procs = []Process{p}
	web := `"443/tcp":[{"HostIp":"192.0.2.1","HostPort":"443"}]`
	w.docker["a"] = inspected("edge", "web", web, `{"Source":"/srv/caddy","Destination":"/etc/caddy"}`)
	w.write("/srv/caddy/Caddyfile", "other.example {\n}\n")
	found, err := w.Find(t.Context(), "")
	if err != nil || found.Listen != "172.18.0.1" || found.Entry != "192.0.2.1:443" || len(found.Sources) != 1 || found.Sources[0].String() != "172.18.0.0/16" {
		t.Fatalf("got %+v, err %v", found, err)
	}
	plan, err := w.plan(route, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Apply(t.Context(), plan); err != nil {
		t.Fatal(err)
	}
	if w.read("/srv/caddy/qrelay.caddy") == "" || !w.called("docker exec edge caddy validate --config /etc/caddy/Caddyfile") {
		t.Fatalf("files %v, calls %q", w.files(), w.calls)
	}

	// A way out of the mounted folder leads nowhere.
	w.procs[0].Args = []string{"run", "--config", "/etc/caddy/../../secret"}
	_, err = w.plan(route, nil)
	wantCode(t, err, output.CodeInvalidRequest, "is not mounted")
	w.procs[0].Args = caddyProcess.Args

	// A single mounted file cannot be replaced from outside.
	w.docker["a"] = inspected("edge", "web", web, `{"Source":"/srv/caddy/Caddyfile","Destination":"/etc/caddy/Caddyfile"}`)
	_, err = w.plan(route, nil)
	wantCode(t, err, output.CodeInvalidRequest, "is not mounted")
}

// TestForgedContainer is a program that only names its control group like the container of the proxy.
func TestForgedContainer(t *testing.T) {
	w := newWorld(t)
	p := caddyProcess
	p.Container, p.Cgroup, p.UID = "a", "/user.slice/docker-a.scope", 1000
	w.procs = []Process{p}
	w.cgroups[77] = "/system.slice/docker-a.scope"
	w.docker["a"] = inspected("edge", "host", "", "")
	if found, err := w.Find(t.Context(), ""); err == nil {
		t.Fatalf("found %+v", found)
	}
	w.procs[0].Cgroup = w.cgroups[77]
	if _, err := w.Find(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
}

func TestContainerOf(t *testing.T) {
	id := strings.Repeat("0a", 32)
	for text, want := range map[string]struct {
		id      string
		foreign bool
	}{
		"0::/system.slice/docker-" + id + ".scope":  {id, false},
		"12:pids:/docker/" + id:                     {id, false},
		"0::/machine.slice/libpod-" + id + ".scope": {id, true},
		"0::/system.slice/caddy.service":            {"", false},
	} {
		if got, foreign := containerOf(text); got != want.id || foreign != want.foreign {
			t.Errorf("%s: got %q, %v", text, got, foreign)
		}
	}
}
