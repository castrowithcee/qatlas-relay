package proxy

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

const nginxFile = "qrelay.conf"

// nginxConfig are the arguments that make nginx use the configuration of the running one.
func nginxConfig(p Proxy) []string {
	if c := option(p.process.Args, "-c"); c != "" {
		return []string{"-c", c}
	}
	return nil
}

var (
	nginxPart    = regexp.MustCompile(`(?m)^# configuration file (\S+):$`)
	nginxInclude = regexp.MustCompile(`(?m)^\s*include\s+["']?([^\s;"']+)["']?\s*;`)
	// These folders are included where servers are defined, others are not.
	nginxFolders = []string{"conf.d", "http.d", "sites-enabled"}
)

func (h Host) planNginx(ctx context.Context, p Proxy, r Route) (Plan, error) {
	if r.Certificate == "" {
		live := "/etc/letsencrypt/live/" + r.Domain
		if b, err := read(h.path(live + "/fullchain.pem")); err != nil || b == nil || p.Container != "" {
			return Plan{}, &core.Error{Code: output.CodeInvalidRequest, Message: "nginx needs a certificate for " + r.Domain,
				NextStep: "Get one, for example with certbot, and name its files with --certificate and --key."}
		}
		r.Certificate, r.Key = live+"/fullchain.pem", live+"/privkey.pem"
	}
	config, err := h.command(ctx, p, append(nginxConfig(p), "-T")...)
	if err != nil {
		return Plan{}, &core.Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf("the configuration of %s has an error already: %v", p, err),
			NextStep: "Fix it, then repeat the command."}
	}
	file := nginxPlace(config)
	if file == "" {
		return Plan{}, &core.Error{Code: output.CodeInvalidRequest, Message: p.String() + " includes no folder for the files of servers",
			NextStep: "Add \"include /etc/nginx/conf.d/*.conf;\" to the http block of nginx, then repeat the command."}
	}
	own, err := h.hostPath(p, file)
	if err != nil {
		return Plan{}, err
	}
	var plan Plan
	return plan, plan.add(own, nginxServer(r, p.port, strings.Contains(config, "listen [::]:")))
}

// nginxPlace returns the path of a new file that the configuration printed by nginx -T includes.
func nginxPlace(config string) string {
	main := nginxPart.FindStringSubmatch(config)
	if main == nil {
		return ""
	}
	for _, folder := range nginxFolders {
		for _, m := range nginxInclude.FindAllStringSubmatch(config, -1) {
			pattern := m[1]
			if !path.IsAbs(pattern) {
				pattern = path.Join(path.Dir(main[1]), pattern)
			}
			own := path.Join(path.Dir(pattern), nginxFile)
			if ok, err := path.Match(pattern, own); ok && err == nil && path.Base(path.Dir(pattern)) == folder {
				return own
			}
		}
	}
	return ""
}

// nginxServer replaces X-Forwarded-For, so only the address nginx itself saw counts.
func nginxServer(r Route, port string, ipv6 bool) string {
	listen := "\tlisten " + port + " ssl;\n"
	if ipv6 {
		listen += "\tlisten [::]:" + port + " ssl;\n"
	}
	return marker + "server {\n" + listen + fmt.Sprintf(`	server_name %s;
	ssl_certificate %s;
	ssl_certificate_key %s;

	location / {
		proxy_pass http://%s;
		proxy_http_version 1.1;
		proxy_set_header Upgrade $http_upgrade;
		proxy_set_header Connection "upgrade";
		proxy_set_header Host $host;
		proxy_set_header X-Forwarded-For $remote_addr;
		proxy_read_timeout 120s;
		proxy_send_timeout 120s;
		proxy_buffering off;
	}
}
`, r.Domain, r.Certificate, r.Key, r.Target)
}

// validateNginx also proves that nginx reads the new file and that no other server has the same name.
func (h Host) validateNginx(ctx context.Context, p Proxy, r Record) error {
	out, err := h.command(ctx, p, append(nginxConfig(p), "-T")...)
	if err != nil || r.File == "" {
		return err
	}
	read := false
	for _, m := range nginxPart.FindAllStringSubmatch(out, -1) {
		own, err := h.hostPath(p, m[1])
		read = read || err == nil && own == r.File
	}
	if !read {
		return errors.New("nginx does not read " + r.File)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "conflicting server name") {
			return errors.New(strings.TrimSpace(line))
		}
	}
	return nil
}

// Target is the address of the relay for the configuration of a proxy.
func Target(ip, port string) string { return net.JoinHostPort(ip, port) }
