package proxy

import (
	"fmt"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

const (
	caddyFile   = "qrelay.caddy"
	caddyImport = "\n" + marker + "import " + caddyFile + "\n"
)

// caddyText is the route. Caddy gets the certificate itself and puts the address of the client into X-Forwarded-For.
func caddyText(r Route) string {
	return fmt.Sprintf("%s%s {\n\treverse_proxy %s\n}\n", marker, r.Domain, r.Target)
}

// config is the Caddyfile as the proxy names it.
func (p Proxy) config() string {
	file := option(p.process.Args, "--config", "-config", "-c")
	if file == "" {
		file = "Caddyfile"
	}
	if !path.IsAbs(file) {
		file = path.Join(p.process.Dir, file)
	}
	return file
}

func (h Host) planCaddy(p Proxy, r Route) (Plan, error) {
	config := p.config()
	main, err := h.hostPath(p, config)
	if err != nil {
		return Plan{}, err
	}
	text, err := read(main)
	if err != nil {
		return Plan{}, err
	}
	if text == nil || strings.HasSuffix(config, ".json") || strings.Contains(" "+strings.Join(p.process.Args, " ")+" ", " --resume ") {
		return Plan{}, &core.Error{Code: output.CodeInvalidRequest, Message: p.String() + " does not run from a Caddyfile",
			NextStep: "Start Caddy with a Caddyfile, then repeat the command."}
	}
	var plan Plan
	file := path.Join(path.Dir(config), caddyFile)
	imported := importedAs(string(text), path.Dir(config))
	if imported != "" {
		file = imported
	}
	own, err := h.hostPath(p, file)
	if err != nil {
		return Plan{}, err
	}
	if err := plan.add(own, caddyText(r)); err != nil {
		return Plan{}, err
	}
	if imported == "" {
		plan.Record.Main, plan.Record.Added = main, caddyImport
		plan.Changes = append(plan.Changes, Change{Path: main, Before: text, After: append(text[:len(text):len(text)], plan.Record.Added...)})
	}
	return plan, nil
}

// importedAs returns the path under which the Caddyfile already imports the file of qrelay on its top level.
func importedAs(text, dir string) string {
	depth := 0
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if depth == 0 && len(f) == 2 && f[0] == "import" {
			pattern := f[1]
			if !path.IsAbs(pattern) {
				pattern = path.Join(dir, pattern)
			}
			own := path.Join(path.Dir(pattern), caddyFile)
			if ok, err := path.Match(pattern, own); ok && err == nil && !strings.ContainsAny(path.Dir(pattern), "*?[{") {
				return own
			}
		}
		// Braces of blocks stand at the end of a line or alone; those of placeholders are closed in the same line.
		depth += strings.Count(line, "{") - strings.Count(line, "}")
	}
	return ""
}
