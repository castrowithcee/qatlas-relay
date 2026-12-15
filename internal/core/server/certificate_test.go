package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/acmefake"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// serveDirect runs a server that gets its certificate from a fake authority, with the certificates below dir.
func serveDirect(t *testing.T, dir string) (*acmefake.CA, func() (net.Conn, error)) {
	t.Helper()
	t.Setenv(state.RootEnv, t.TempDir())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dial := func() (net.Conn, error) { return net.Dial("tcp", l.Addr().String()) }
	ca, err := acmefake.New(dial)
	if err != nil {
		t.Fatal(err)
	}
	authority := httptest.NewServer(ca)
	t.Cleanup(authority.Close)
	t.Setenv(DirectoryEnv, authority.URL+"/")

	store, err := state.Open(state.RoleServer, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	settings, err := LoadSettings(t.Context(), store, state.ModeSystem)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- New(settings, store, "v0.1.0").Serve(ctx, l, Certificates("relay.example", dir)) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	return ca, dial
}

// TestCertificates lets the server itself get the certificate for its domain, and for no other.
func TestCertificates(t *testing.T) {
	dir := t.TempDir()
	ca, dial := serveDirect(t, dir)
	roots := x509.NewCertPool()
	roots.AddCert(ca.Root)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, DisableKeepAlives: true,
		DialContext: func(context.Context, string, string) (net.Conn, error) { return dial() }}}
	for range 2 {
		res, err := client.Get("https://relay.example/")
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusNotFound || res.ProtoMajor != 1 {
			t.Fatalf("got %s over %s", res.Status, res.Proto)
		}
	}
	if _, err := client.Get("https://other.example/"); err == nil {
		t.Fatal("another domain got a certificate")
	}
	if n := ca.Issued(); n != 1 {
		t.Fatalf("%d certificates", n)
	}
	// A restart takes the certificate from the state.
	again, err := Certificates("relay.example", dir).GetCertificate(&tls.ClientHelloInfo{ServerName: "relay.example",
		SupportedCurves: []tls.CurveID{tls.CurveP256}, CipherSuites: []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
		SignatureSchemes: []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256}})
	if err != nil || again == nil || ca.Issued() != 1 {
		t.Fatalf("err %v, %d certificates", err, ca.Issued())
	}
}
