package server

import (
	"crypto/tls"
	"os"
	"path/filepath"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// DirectoryEnv names another certificate authority than Let's Encrypt by its ACME directory, such as one of a test.
const DirectoryEnv = "QRELAY_ACME_DIRECTORY"

// Certificates is the TLS configuration of a server that has port 443 to itself. It gets the certificate for the
// domain with the first connection, renews it and keeps it in the folder of the state. The authority checks the domain
// on port 443 as well, so no other port is needed.
func Certificates(domain, stateDir string) *tls.Config {
	m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(domain),
		Cache: autocert.DirCache(filepath.Join(stateDir, "certificates"))}
	if directory := os.Getenv(DirectoryEnv); directory != "" {
		m.Client = &acme.Client{DirectoryURL: directory}
	}
	config := m.TLSConfig()
	config.MinVersion = tls.VersionTLS12
	// The upgrade to WebSocket exists only in HTTP/1.1.
	config.NextProtos = []string{"http/1.1", acme.ALPNProto}
	return config
}
