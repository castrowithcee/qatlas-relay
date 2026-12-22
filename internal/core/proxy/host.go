// Package proxy finds the reverse proxy that runs on this machine and gives the relay a route in it. It writes a
// file of its own, changes nothing that is there already, and takes everything back when the proxy does not accept
// the result.
package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// Kind names a reverse proxy by its program.
type Kind string

const (
	Caddy   Kind = "caddy"
	Traefik Kind = "traefik"
	Nginx   Kind = "nginx"
	// Any stands for whichever proxy there is.
	Any Kind = "any"
)

var kinds = []Kind{Caddy, Traefik, Nginx}

// ParseKind returns the proxy named s; empty stands for no choice.
func ParseKind(s string) (Kind, error) {
	if s == "" {
		return "", nil
	}
	for _, k := range append([]Kind{Any}, kinds...) {
		if string(k) == s {
			return k, nil
		}
	}
	return "", &core.Error{Code: output.CodeUsage, Message: "unknown reverse proxy \"" + s + "\"", NextStep: "Use caddy, traefik, nginx or any."}
}

// Process is a running program as the kernel shows it.
type Process struct {
	PID        int
	Name       string
	Executable string
	Args       []string // without the program itself
	Env        []string
	Dir        string
	UID, GID   uint32
	Container  string // ID of the Docker container it runs in, as its control group names it
	Cgroup     string // its whole control group
	// Foreign marks a process in a container of another engine.
	Foreign bool
}

// Command is a program to run. With As it runs with the user, the environment and the folder of that process, so a
// proxy reads its configuration as the running one does.
type Command struct {
	Argv []string
	As   *Process
}

// Host is the machine the package acts on; tests replace it.
type Host struct {
	Root      string // prepended to every path, empty outside of tests
	Run       func(ctx context.Context, c Command) (string, error)
	Processes func() ([]Process, error)
	// Cgroup returns the control group of any process.
	Cgroup func(pid int) (string, error)
	// Leaving are programs that give up their ports before a proxy starts, so they do not count as their owners.
	Leaving []string
	// Releases is where Traefik publishes its program, and HTTP fetches it.
	Releases string
	HTTP     *http.Client
	// Arch is the architecture of the machine as Go names it.
	Arch string
}

// ThisHost is the machine qrelay runs on.
func ThisHost() Host {
	return Host{Run: run, Processes: processes, Cgroup: cgroupOf, Releases: traefikReleases, HTTP: &http.Client{Timeout: 15 * time.Minute},
		Arch: runtime.GOARCH}
}

func (h Host) path(p string) string { return filepath.Join(h.Root, p) }

// run returns what the command printed on both streams, also when it fails.
func run(ctx context.Context, c Command) (string, error) {
	cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if c.As != nil {
		cmd.Env, cmd.Dir = c.As.Env, c.As.Dir
		runAs(cmd, c.As)
	}
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("%s: %w: %s", strings.Join(c.Argv, " "), err, lastLines(out.String(), 5))
	}
	return out.String(), err
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// processes lists the proxies that run. It skips what ends meanwhile.
func processes() ([]Process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var out []Process
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join("/proc", e.Name())
		name, err := os.ReadFile(filepath.Join(dir, "comm"))
		if err != nil || !isProxy(strings.TrimSpace(string(name))) {
			continue
		}
		p, err := readProcess(dir, pid, strings.TrimSpace(string(name)))
		if err == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

func isProxy(name string) bool {
	return slices.Contains(kinds, Kind(name))
}

func readProcess(dir string, pid int, name string) (Process, error) {
	p := Process{PID: pid, Name: name}
	cmdline, err1 := os.ReadFile(filepath.Join(dir, "cmdline"))
	environ, err2 := os.ReadFile(filepath.Join(dir, "environ"))
	var err3 error
	p.Cgroup, err3 = cgroupOf(pid)
	status, err4 := os.ReadFile(filepath.Join(dir, "status"))
	var err5, err6 error
	p.Executable, err5 = os.Readlink(filepath.Join(dir, "exe"))
	p.Dir, err6 = os.Readlink(filepath.Join(dir, "cwd"))
	if err := errors.Join(err1, err2, err3, err4, err5, err6); err != nil {
		return p, err
	}
	// An update may have replaced the file of the running program.
	p.Executable = strings.TrimSuffix(p.Executable, " (deleted)")
	p.Args = splitArgs(string(cmdline))
	p.Env = strings.FieldsFunc(string(environ), func(r rune) bool { return r == 0 })
	p.UID, p.GID = idOf(string(status), "Uid:"), idOf(string(status), "Gid:")
	p.Container, p.Foreign = containerOf(p.Cgroup)
	return p, nil
}

func cgroupOf(pid int) (string, error) {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "cgroup"))
	return string(b), err
}

// splitArgs drops the program. nginx replaces its arguments with a title in one piece.
func splitArgs(cmdline string) []string {
	args := strings.Split(strings.TrimRight(cmdline, "\x00"), "\x00")
	if len(args) == 1 && strings.HasPrefix(args[0], "nginx: ") {
		return strings.Fields(strings.TrimPrefix(args[0], "nginx: "))
	}
	return args[1:]
}

func idOf(status, key string) uint32 {
	for _, line := range strings.Split(status, "\n") {
		if f := strings.Fields(line); len(f) > 2 && f[0] == key {
			id, _ := strconv.ParseUint(f[2], 10, 32) // the effective one
			return uint32(id)
		}
	}
	return 0
}

var containerID = regexp.MustCompile(`(docker[-/])?([0-9a-f]{64})`)

func containerOf(cgroup string) (id string, foreign bool) {
	m := containerID.FindStringSubmatch(cgroup)
	if m == nil {
		return "", false
	}
	return m[2], m[1] == ""
}
