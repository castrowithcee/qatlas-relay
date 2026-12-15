package proxy

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

const traefikFile = "qrelay.yml"

func (h Host) planTraefik(p Proxy, r Route) (Plan, error) {
	static, err := h.traefikStatic(p)
	if err != nil {
		return Plan{}, err
	}
	folder := static.get("providers.file.directory")
	if folder == "" || static.get("providers.file.watch") == "false" {
		return Plan{}, &core.Error{Code: output.CodeInvalidRequest, Message: p.String() + " watches no folder for routes",
			NextStep: "Set providers.file.directory in the static configuration of Traefik, restart it and repeat the command."}
	}
	entry := static.entryPoint(p.port)
	if entry == "" {
		return Plan{}, &core.Error{Code: output.CodeInvalidRequest, Message: p.String() + " has no entry point for port 443",
			NextStep: "Add one to the static configuration of Traefik, restart it and repeat the command."}
	}
	tls, err := traefikTLS(static, entry, r.Resolver)
	if err != nil {
		return Plan{}, err
	}
	if !path.IsAbs(folder) {
		folder = path.Join(p.process.Dir, folder)
	}
	own, err := h.hostPath(p, path.Join(folder, traefikFile))
	if err != nil {
		return Plan{}, err
	}
	if err := traefikConflict(filepath.Dir(own), r.Domain); err != nil {
		return Plan{}, err
	}
	text, err := traefikText(r, entry, tls)
	if err != nil {
		return Plan{}, err
	}
	var plan Plan
	return plan, plan.add(own, text)
}

// traefikText is the file of the route.
func traefikText(r Route, entry string, tls map[string]any) (string, error) {
	router := map[string]any{"rule": "Host(`" + r.Domain + "`)", "entryPoints": []string{entry}, "service": "qrelay"}
	if tls != nil {
		router["tls"] = tls
	}
	text, err := yaml.Marshal(map[string]any{"http": map[string]any{
		"routers": map[string]any{"qrelay": router},
		"services": map[string]any{"qrelay": map[string]any{"loadBalancer": map[string]any{
			"servers": []any{map[string]any{"url": "http://" + r.Target}}}}},
	}})
	return marker + string(text), err
}

// traefikTLS is the tls part of the router, or nil where the entry point has one for all.
func traefikTLS(static traefikKeys, entry, resolver string) (map[string]any, error) {
	var resolvers []string
	for key := range static {
		parts := strings.Split(key, ".")
		if len(parts) > 1 && strings.EqualFold(parts[0], "certificatesResolvers") && !slices.Contains(resolvers, parts[1]) {
			resolvers = append(resolvers, parts[1])
		}
		if strings.HasPrefix(strings.ToLower(key)+".", "entrypoints."+strings.ToLower(entry)+".http.tls.") && resolver == "" {
			return nil, nil
		}
	}
	slices.Sort(resolvers)
	switch {
	case resolver != "":
		return map[string]any{"certResolver": resolver}, nil
	case len(resolvers) == 1:
		return map[string]any{"certResolver": resolvers[0]}, nil
	case len(resolvers) > 1:
		return nil, &core.Error{Code: output.CodeInvalidRequest, Message: "Traefik has several certificate resolvers: " + strings.Join(resolvers, ", "),
			NextStep: "Name one with --cert-resolver."}
	}
	return map[string]any{}, nil
}

// traefikKeys is a static configuration with keys such as "entryPoints.web.address". Only the names people gave keep
// their case in Traefik.
type traefikKeys map[string]string

func (t traefikKeys) get(key string) string {
	for k, v := range t {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

// entryPoint returns the name of the entry point for a port, or nothing.
func (t traefikKeys) entryPoint(port string) string {
	for key, address := range t {
		parts := strings.Split(key, ".")
		if len(parts) == 3 && strings.EqualFold(parts[0], "entryPoints") && strings.EqualFold(parts[2], "address") &&
			strings.HasSuffix(strings.TrimSuffix(address, "/tcp"), ":"+port) {
			return parts[1]
		}
	}
	return ""
}

// startKeys reads the settings from the arguments and the environment.
func startKeys(p Process) traefikKeys {
	out := traefikKeys{}
	for i, a := range p.Args {
		key, value, ok := strings.Cut(a, "=")
		if !strings.HasPrefix(key, "--") {
			continue
		}
		if !ok {
			value = "true"
			if i+1 < len(p.Args) && !strings.HasPrefix(p.Args[i+1], "-") {
				value = p.Args[i+1]
			}
		}
		out[strings.TrimPrefix(key, "--")] = value
	}
	for _, e := range p.Env {
		key, value, _ := strings.Cut(e, "=")
		if rest, ok := strings.CutPrefix(key, "TRAEFIK_"); ok {
			out[strings.ToLower(strings.ReplaceAll(rest, "_", "."))] = value
		}
	}
	return out
}

// traefikStatic returns the static configuration. Traefik takes it from its arguments, its environment or a file.
func (h Host) traefikStatic(p Proxy) (traefikKeys, error) {
	out := startKeys(p.process)
	files := []string{"/etc/traefik/traefik.yml", "/etc/traefik/traefik.yaml", "/etc/traefik/traefik.toml"}
	named := out.get("configFile")
	if named != "" {
		files = []string{named}
	}
	for _, file := range files {
		if !path.IsAbs(file) {
			file = path.Join(p.process.Dir, file)
		}
		// Traefik reads its own file, so a single mounted one is fine here.
		text, err := h.readMounted(p, file)
		if err != nil {
			return nil, err
		}
		if text == nil {
			continue
		}
		if strings.HasSuffix(file, ".toml") {
			return nil, &core.Error{Code: output.CodeInvalidRequest, Message: "qrelay cannot read the static configuration of Traefik in TOML",
				NextStep: "Write it in YAML, or add the route to the relay yourself."}
		}
		var tree map[string]any
		if err := yaml.Unmarshal(text, &tree); err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		flatten(out, "", tree)
		return out, nil
	}
	if named != "" {
		return nil, &core.Error{Code: output.CodeNotFound, Message: "the static configuration " + named + " of " + p.String() + " cannot be read",
			NextStep: "Mount it from this machine, then repeat the command."}
	}
	return out, nil
}

func (h Host) readMounted(p Proxy, file string) ([]byte, error) {
	for _, m := range p.mounts {
		if m.Destination == file {
			return read(h.path(m.Source))
		}
	}
	host, err := h.hostPath(p, file)
	var unmounted *core.Error
	if errors.As(err, &unmounted) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return read(host)
}

func flatten(out traefikKeys, prefix string, v any) {
	tree, ok := v.(map[string]any)
	if !ok {
		out[prefix] = fmt.Sprint(v)
		return
	}
	if prefix != "" {
		out[prefix] = "true"
		prefix += "."
	}
	for k, v := range tree {
		flatten(out, prefix+k, v)
	}
}

// traefikConflict refuses a domain or a name that another file of the folder uses. Traefik would drop both.
func traefikConflict(folder, domain string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == traefikFile || !slices.Contains([]string{".yml", ".yaml", ".toml"}, filepath.Ext(e.Name())) {
			continue
		}
		file := filepath.Join(folder, e.Name())
		text, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		var tree struct {
			HTTP struct {
				Routers  map[string]struct{ Rule string }
				Services map[string]any
			}
		}
		taken := strings.Contains(string(text), "`"+domain+"`")
		if filepath.Ext(file) != ".toml" && yaml.Unmarshal(text, &tree) == nil {
			_, router := tree.HTTP.Routers["qrelay"]
			_, service := tree.HTTP.Services["qrelay"]
			taken = taken || router || service
		}
		if taken {
			return &core.Error{Code: output.CodeInvalidRequest, Message: file + " already has a route for " + domain + " or with the name qrelay",
				NextStep: "Remove it or choose another domain, then repeat the command."}
		}
	}
	return nil
}
