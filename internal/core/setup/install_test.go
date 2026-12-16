package setup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/acmefake"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/testwait"
)

// routeOf finds the domain and the address of the relay in the route of Caddy or Traefik.
var routeOf = map[proxy.Kind]struct {
	file string
	text *regexp.Regexp
}{
	proxy.Caddy:   {"etc/caddy/qrelay.caddy", regexp.MustCompile(`(?s)\n(\S+) \{\n\treverse_proxy (\S+)\n`)},
	proxy.Traefik: {"etc/traefik/conf.d/qrelay.yml", regexp.MustCompile("(?s)Host\\(`(.+?)`\\).*url: http://(\\S+)")},
}

// bareMachine is a Debian without a proxy. The service runs the real server, and an installed proxy passes on what
// the written route says.
type bareMachine struct {
	machine
	t       *testing.T
	root    string
	running []proxy.Process
	entry   string // where port 443 really is
	direct  bool   // the relay holds port 443
	stuck   bool   // no proxy starts
	refuse  bool   // the relay does not start on port 443
	broken  bool   // it passes nothing on
	stop    func() // ends the server, nil while none runs
}

func newBareMachine(t *testing.T) *bareMachine {
	t.Helper()
	b := &bareMachine{t: t, root: t.TempDir()}
	t.Setenv(state.RootEnv, b.root)
	b.put("etc/os-release", "ID=debian\n")
	ca, err := acmefake.New(func() (net.Conn, error) { return net.Dial("tcp", b.entry) })
	if err != nil {
		t.Fatal(err)
	}
	authority := httptest.NewServer(ca)
	t.Cleanup(authority.Close)
	t.Setenv(server.DirectoryEnv, authority.URL+"/")
	b.machine = machine{
		proxies: proxy.Host{Root: b.root, Run: b.run, HTTP: http.DefaultClient, Releases: fakeTraefik(t),
			Processes: func() ([]proxy.Process, error) { return b.running, nil }},
		changeable: func() error { return nil },
		installed:  func(context.Context) bool { return b.stop != nil },
		install:    b.start,
		remove: func(context.Context) (string, error) {
			if b.stop != nil {
				b.stop()
				b.stop, b.direct = nil, false
			}
			return "state", nil
		},
		freePort: func(ip string) (string, error) {
			l, err := net.Listen("tcp", ip+":0")
			if err != nil {
				return "", err
			}
			return l.Addr().String(), l.Close()
		},
		probe: func(ctx context.Context, address, via string) (protocol.PublicKey, error) {
			if via != "" {
				via = b.entry
			}
			return probe(ctx, address, via)
		},
		timeout: testwait.Scaled(time.Second),
	}
	t.Cleanup(func() { _, _ = b.remove(context.Background()) })
	return b
}

func (b *bareMachine) put(path, text string) {
	full := filepath.Join(b.root, path)
	if err := errors.Join(os.MkdirAll(filepath.Dir(full), 0o755), os.WriteFile(full, []byte(text), 0o644)); err != nil {
		b.t.Fatal(err)
	}
}

// start runs the server with the configuration that the setup wrote.
func (b *bareMachine) start(ctx context.Context) error {
	if b.stop != nil {
		b.stop()
		b.direct = false
	}
	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		return err
	}
	settings, err := server.LoadSettings(ctx, store, state.ModeSystem)
	if err != nil {
		return err
	}
	address, certificates := settings.Listen, (*tls.Config)(nil)
	if settings.Direct {
		if len(b.running) > 0 || b.refuse || address != ":443" {
			return errors.Join(errors.New("port 443 is taken"), store.Close())
		}
		address, certificates = "127.0.0.1:0", server.Certificates(settings.Domain, b.root)
	}
	l, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	if b.direct = settings.Direct; b.direct {
		b.entry = l.Addr().String()
	}
	running, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.New(settings, store, "v0.1.0").Serve(running, l, certificates) }()
	b.stop = sync.OnceFunc(func() { cancel(); _ = errors.Join(<-done, store.Close()) })
	return nil
}

// run plays the package source and the service manager.
func (b *bareMachine) run(_ context.Context, c proxy.Command) (string, error) {
	line := strings.Join(c.Argv, " ")
	switch {
	case c.Argv[0] == "ss" && b.direct:
		return `LISTEN 0 4096 *:443 *:* users:(("qrelay",pid=9,fd=3),("systemd",pid=1,fd=40))`, nil
	case c.Argv[0] == "ss" && len(b.running) > 0:
		return `LISTEN 0 4096 *:443 *:* users:(("` + b.running[0].Name + `",pid=7,fd=3))`, nil
	case strings.HasPrefix(line, "systemctl is-enabled "):
		return "enabled\n", nil
	case strings.HasSuffix(line, "-t any-version caddy"):
		b.put("etc/caddy/Caddyfile", ":80 {\n}\n")
		return "", b.serve(proxy.Caddy)
	case strings.HasPrefix(line, "systemctl enable") && b.stuck:
		return "", errors.New("exit status 1")
	case line == "systemctl enable --quiet --now caddy.service":
		return "", b.serve(proxy.Caddy)
	case strings.HasPrefix(line, "systemctl enable --quiet --now traefik"):
		return "", b.serve(proxy.Traefik)
	case strings.HasSuffix(line, " purge caddy"):
		b.running = nil
		return "", os.RemoveAll(filepath.Join(b.root, "etc/caddy"))
	case strings.HasPrefix(line, "systemctl disable --quiet --now "):
		b.running = nil
	case strings.HasPrefix(line, "id "):
		return "", errors.New("no such user")
	}
	return "", nil
}

// serve starts a proxy that has port 443 from now on.
func (b *bareMachine) serve(kind proxy.Kind) error {
	if b.direct || len(b.running) > 0 && b.running[0].Name != string(kind) {
		return errors.New("port 443 is taken")
	}
	args := []string{"run", "--config", "/etc/caddy/Caddyfile"}
	if kind == proxy.Traefik {
		args = []string{"--configFile=/etc/traefik/traefik.yml"}
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, _ := os.ReadFile(filepath.Join(b.root, routeOf[kind].file))
		route := routeOf[kind].text.FindStringSubmatch(string(text))
		if route == nil || route[1] != r.Host || b.broken {
			http.NotFound(w, r)
			return
		}
		forward := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: route[2]})
		forward.Transport = &http.Transport{DisableKeepAlives: true}
		forward.ServeHTTP(w, r)
	}))
	b.t.Cleanup(s.Close)
	b.entry = s.Listener.Addr().String()
	b.running = []proxy.Process{{Name: string(kind), Executable: "/usr/bin/" + string(kind), Args: args,
		Cgroup: "0::/system.slice/" + string(kind) + ".service\n"}}
	return nil
}

// login connects a client to the domain and waits until the relay lets it in.
func (b *bareMachine) login(domain string) {
	b.t.Helper()
	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		b.t.Fatal(err)
	}
	defer store.Close()
	settings, err := server.LoadSettings(b.t.Context(), store, state.ModeSystem)
	if err != nil {
		b.t.Fatal(err)
	}
	key, err := protocol.GenerateKey()
	if err != nil {
		b.t.Fatal(err)
	}
	if err := server.Admit(b.t.Context(), store, key.Public(), "Ada "+key.Public().Machine().SecurityCode(), "laptop"); err != nil {
		b.t.Fatal(err)
	}
	before := http.DefaultTransport
	defer func() { http.DefaultTransport = before }()
	// The certificate of the test is not the one of the domain.
	http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, b.entry)
		}}
	c := client.New(client.Relay{Address: "https://" + domain, ServerKey: settings.Key.Public()}, key, "v0.1.0")
	ctx, cancel := context.WithCancel(b.t.Context())
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	testwait.Until(b.t, 20*time.Second, "the client to log in", func() bool { return c.Status().Phase == client.Connected })
}

// fakeTraefik serves a release of Traefik.
func fakeTraefik(t *testing.T) string {
	t.Helper()
	var archive bytes.Buffer
	packed := gzip.NewWriter(&archive)
	files := tar.NewWriter(packed)
	err := files.WriteHeader(&tar.Header{Name: "traefik", Mode: 0o755, Typeflag: tar.TypeReg})
	if err := errors.Join(err, files.Close(), packed.Close()); err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/latest":
			http.Redirect(w, r, "/tag/v3.1.0", http.StatusFound)
		case strings.HasSuffix(r.URL.Path, "_checksums.txt"):
			fmt.Fprintf(w, "%x  traefik_v3.1.0_linux_%s.tar.gz\n", sha256.Sum256(archive.Bytes()), runtime.GOARCH)
		default:
			_, _ = w.Write(archive.Bytes())
		}
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func TestAClientLogsInThroughAnInstalledProxy(t *testing.T) {
	for kind, route := range routeOf {
		t.Run(string(kind), func(t *testing.T) {
			b := newBareMachine(t)
			var none *proxy.NoneError
			if _, err := b.prepare(t.Context(), Request{Domain: "relay.example"}); !errors.As(err, &none) {
				t.Fatalf("got %v", err)
			}
			p, err := b.prepare(t.Context(), Request{Domain: "relay.example", Install: kind})
			if err != nil {
				t.Fatal(err)
			}
			if b.running != nil {
				t.Fatal("the plan installed the proxy")
			}
			got, err := b.apply(t.Context(), p, true)
			if err != nil || got.Warning != "" || got.Proxy != string(kind) {
				t.Fatalf("got %+v, err %v", got, err)
			}
			b.login("relay.example")

			// From now on it is the proxy of the machine, also for another domain.
			if _, err := b.prepare(t.Context(), Request{Domain: "relay.example", Install: kind}); err == nil {
				t.Fatal("a second proxy would be installed")
			}
			if p, err = b.prepare(t.Context(), Request{Domain: "new.example"}); err != nil {
				t.Fatal(err)
			}
			if _, err := b.apply(t.Context(), p, true); err != nil {
				t.Fatal(err)
			}
			b.login("new.example")

			if _, err := b.removeAll(t.Context()); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(b.root, route.file)); !errors.Is(err, os.ErrNotExist) || len(b.running) != 1 {
				t.Fatalf("route: %v, running %v", err, b.running)
			}
		})
	}
}

func TestAFailedInstallationLeavesNoServer(t *testing.T) {
	for kind := range routeOf {
		t.Run(string(kind), func(t *testing.T) {
			b := newBareMachine(t)
			p, err := b.prepare(t.Context(), Request{Domain: "relay.example", Install: kind})
			if err != nil {
				t.Fatal(err)
			}
			b.broken = true
			_, err = b.apply(t.Context(), p, true)
			if err == nil || strings.Contains(err.Error(), "failed as well") {
				t.Fatalf("got %v", err)
			}
			config, err := server.LoadConfig(state.ModeSystem)
			if err != nil || config.Domain != "" || b.stop != nil || b.running != nil {
				t.Fatalf("left: %+v, err %v, running %v", config, err, b.running)
			}
			for _, dir := range []string{"etc/caddy", "etc/traefik"} {
				if _, err := os.Stat(filepath.Join(b.root, dir)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s is left: %v", dir, err)
				}
			}
		})
	}
}
