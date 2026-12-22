package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// marker is the first line of every file of this package. A file without it belongs to somebody else.
const marker = "# Route to the relay of this machine. Written by qrelay and removed with its server role.\n"

// Route is what the relay needs from the proxy.
type Route struct {
	Domain string
	Target string // address of the relay, as the proxy reaches it
	// Certificate and Key are files with the certificate of the domain. Only nginx needs them.
	Certificate, Key string
	// Resolver is the certificate resolver of Traefik, if the choice is not clear.
	Resolver string
}

var (
	label        = `[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?`
	domainText   = regexp.MustCompile(`^` + label + `(\.` + label + `)+$`)
	resolverText = regexp.MustCompile(`^[A-Za-z0-9_-]*$`)
	fileText     = regexp.MustCompile(`^(/[A-Za-z0-9._-]+)*$`)
)

// Check refuses what could mean something else in the configuration of a proxy.
func (r Route) Check() error {
	for _, c := range []struct {
		ok       bool
		what, do string
	}{
		{len(r.Domain) <= 253 && domainText.MatchString(r.Domain), "\"" + r.Domain + "\" is not a domain name", "Use a name such as relay.example.org."},
		{resolverText.MatchString(r.Resolver), "the name of the certificate resolver is not valid", "Use the name from the configuration of Traefik."},
		{fileText.MatchString(r.Certificate) && fileText.MatchString(r.Key), "the path of the certificate or its key is not valid", "Use absolute paths without spaces and special characters."},
		{(r.Certificate == "") == (r.Key == ""), "a certificate needs its key and a key its certificate", "Name both files."},
	} {
		if !c.ok {
			return &core.Error{Code: output.CodeUsage, Message: c.what, NextStep: c.do}
		}
	}
	return nil
}

// Record is what qrelay changed in a proxy, kept to take it back.
type Record struct {
	Kind      Kind   `json:"kind"`
	Container string `json:"container,omitempty"`
	// File is the file of the route.
	File string `json:"file"`
	// Main is a configuration file of the proxy that got the line Added, empty where none was needed.
	Main  string `json:"main,omitempty"`
	Added string `json:"added,omitempty"`
}

// Change is one file before and after. Before is nil for a new file.
type Change struct {
	Path          string
	Before, After []byte
}

// Plan is a route that is not written yet.
type Plan struct {
	Proxy   Proxy
	Record  Record
	Changes []Change
	// Install is set where the proxy is not there yet. The changes are only a preview then.
	Install *Installation
}

// Effect is what a change does to its file.
type Effect string

const (
	Creates  Effect = "New file"
	Appends  Effect = "Added at the end of"
	Replaces Effect = "Replaced file"
)

// Effect returns what the change does and the text it brings.
func (c Change) Effect() (Effect, string) {
	text := string(c.After)
	if c.Before == nil {
		return Creates, strings.TrimSpace(text)
	}
	if rest, ok := strings.CutPrefix(text, string(c.Before)); ok {
		return Appends, strings.TrimSpace(rest)
	}
	return Replaces, strings.TrimSpace(text)
}

// Preview shows the changes to a person.
func (p Plan) Preview() string {
	if len(p.Changes) == 0 {
		return fmt.Sprintf("The route in %s exists already.", p.Proxy)
	}
	var parts []string
	if i := p.Install; i != nil {
		text := fmt.Sprintf("Installs %s from %s as a service of the system.", i, i.Source)
		if !i.Updated() {
			text += " It becomes /usr/local/bin/traefik and runs as the system user traefik. The system does not update it, so install new versions yourself."
		}
		if i.Allows {
			text += " SELinux is enforcing, and the package allows every web server of this machine to connect, for good, also after the relay is removed: " + ConnectCommand(true)
		}
		parts = append(parts, text)
	}
	for _, c := range p.Changes {
		effect, text := c.Effect()
		parts = append(parts, fmt.Sprintf("%s %s:\n  %s", effect, c.Path, strings.ReplaceAll(text, "\n", "\n  ")))
	}
	return strings.Join(parts, "\n\n")
}

// Plan works out the route and changes nothing. old is the route of an earlier setup, or nil.
func (h Host) Plan(ctx context.Context, p Proxy, r Route, old *Record) (Plan, error) {
	if err := r.Check(); err != nil {
		return Plan{}, err
	}
	var plan Plan
	var err error
	switch p.Kind {
	case Caddy:
		plan, err = h.planCaddy(p, r)
	case Nginx:
		plan, err = h.planNginx(ctx, p, r)
	case Traefik:
		plan, err = h.planTraefik(p, r)
	}
	if err != nil {
		return Plan{}, err
	}
	plan.Proxy, plan.Record.Kind, plan.Record.Container = p, p.Kind, p.Container
	if old != nil && old.File == plan.Record.File && plan.Record.Main == "" {
		plan.Record.Main, plan.Record.Added = old.Main, old.Added
	}
	return plan, nil
}

// add puts a file of qrelay into the plan. It refuses to replace the file of somebody else.
func (p *Plan) add(path string, after string) error {
	p.Record.File = path
	before, err := read(path)
	if err != nil {
		return err
	}
	if before != nil && !bytes.HasPrefix(before, []byte(marker)) {
		return &core.Error{Code: output.CodeInvalidRequest, Message: path + " exists and does not belong to qrelay",
			NextStep: "Rename or remove this file, then repeat the command."}
	}
	if !bytes.Equal(before, []byte(after)) {
		p.Changes = append(p.Changes, Change{Path: path, Before: before, After: []byte(after)})
	}
	return nil
}

// read returns nil for a missing file.
func read(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil && b == nil {
		b = []byte{}
	}
	return b, err
}

// Apply writes the route, lets the proxy check its configuration and loads it. After an error the files are as they
// were before.
func (h Host) Apply(ctx context.Context, p Plan) error {
	for _, c := range p.Changes {
		now, err := read(c.Path)
		if err != nil {
			return err
		}
		if !bytes.Equal(now, c.Before) || (now == nil) != (c.Before == nil) {
			return &core.Error{Code: output.CodeInvalidRequest, Message: c.Path + " changed in the meantime", NextStep: "Repeat the command."}
		}
	}
	return h.change(ctx, p.Proxy, p.Record, p.Changes)
}

// Undo takes the changes of an applied plan back.
func (h Host) Undo(ctx context.Context, p Plan) error {
	restore := make([]Change, len(p.Changes))
	for i, c := range p.Changes {
		restore[len(restore)-1-i] = Change{Path: c.Path, Before: c.After, After: c.Before}
	}
	return h.change(ctx, p.Proxy, Record{}, restore)
}

// change writes files, checks them with the proxy and loads them, or puts everything back. A record names the route
// that has to be in force afterwards.
func (h Host) change(ctx context.Context, p Proxy, r Record, changes []Change) error {
	var written []Change
	back := func(reason error) error {
		for i := len(written) - 1; i >= 0; i-- {
			reason = errors.Join(reason, write(written[i].Path, written[i].Before))
		}
		return reason
	}
	for _, c := range changes {
		if err := write(c.Path, c.After); err != nil {
			return back(err)
		}
		written = append(written, c)
	}
	if err := h.validate(ctx, p, r); err != nil {
		return back(refused(p, err))
	}
	if err := h.reload(ctx, p); err != nil {
		err = back(refused(p, err))
		// The proxy may have loaded the new state in spite of the error, and the old one has to come back in any case.
		_ = h.reload(context.WithoutCancel(ctx), p)
		return err
	}
	return nil
}

func refused(p Proxy, err error) error {
	var e *core.Error
	if errors.As(err, &e) {
		return err
	}
	return &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("%s does not accept the route: %v", p, err),
		NextStep: "The configuration of the proxy is as it was before. Fix the cause and repeat the command."}
}

// write replaces a file in one step and keeps its owner and mode, or removes it where text is nil.
func write(path string, text []byte) error {
	if text == nil {
		return os.Remove(path)
	}
	// A link stays a link.
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".qrelay-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
		keepOwner(f, info)
	}
	_, err = f.Write(text)
	if err := errors.Join(err, f.Chmod(mode), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (h Host) validate(ctx context.Context, p Proxy, r Record) error {
	switch p.Kind {
	case Caddy:
		_, err := h.command(ctx, p, "validate", "--config", p.config(), "--adapter", "caddyfile")
		return err
	case Nginx:
		return h.validateNginx(ctx, p, r)
	}
	return nil // Traefik has no check; the plan looked for conflicts
}

func (h Host) reload(ctx context.Context, p Proxy) error {
	var err error
	switch p.Kind {
	case Caddy:
		_, err = h.command(ctx, p, "reload", "--config", p.config(), "--adapter", "caddyfile")
	case Nginx:
		_, err = h.command(ctx, p, append(nginxConfig(p), "-s", "reload")...)
	}
	return err // Traefik watches its folder
}

// Remove takes a route back. Without the running proxy it only removes the files.
func (h Host) Remove(ctx context.Context, r Record) error {
	var changes []Change
	if r.Main != "" {
		before, err := read(r.Main)
		if err != nil {
			return err
		}
		if after := bytes.Replace(before, []byte(r.Added), nil, 1); !bytes.Equal(before, after) {
			changes = append(changes, Change{Path: r.Main, Before: before, After: after})
		}
	}
	before, err := read(r.File)
	if err != nil {
		return err
	}
	if bytes.HasPrefix(before, []byte(marker)) {
		changes = append(changes, Change{Path: r.File, Before: before})
	}
	if len(changes) == 0 {
		return nil
	}
	p, err := h.Find(ctx, r.Kind)
	if err == nil && p.Container == r.Container {
		return h.change(ctx, p, Record{}, changes)
	}
	for _, c := range changes {
		if err := write(c.Path, c.After); err != nil {
			return err
		}
	}
	return nil
}
