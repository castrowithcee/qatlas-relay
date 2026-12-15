// Package acmefake is a certificate authority that speaks as much ACME as the relay needs and, like Let's Encrypt,
// looks for its answer on the TLS port of the domain. It is for tests and the scenario only: it trusts every request.
package acmefake

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// CA issues certificates for a domain that answers the challenge at its address.
type CA struct {
	// Root is the certificate of the authority.
	Root *x509.Certificate
	key  *ecdsa.PrivateKey
	dial func() (net.Conn, error)

	mu     sync.Mutex
	domain string
	valid  bool
	chain  []byte
	issued int
}

// New makes an authority that reaches every domain through dial.
func New(dial func() (net.Conn, error)) (*CA, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test authority"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return nil, err
	}
	root, err := x509.ParseCertificate(der)
	return &CA{Root: root, key: key, dial: dial}, err
}

// PEM is the root certificate as a file holds it.
func (c *CA) PEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Root.Raw})
}

// Issued counts the certificates.
func (c *CA) Issued() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.issued
}

// ServeHTTP answers below /, which is the directory.
func (c *CA) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	base := "http://" + r.Host
	w.Header().Set("Replay-Nonce", rand.Text())
	payload, err := payloadOf(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch r.URL.Path {
	case "/":
		answer(w, http.StatusOK, map[string]string{"newNonce": base + "/nonce", "newAccount": base + "/account",
			"newOrder": base + "/order", "revokeCert": base + "/revoke", "keyChange": base + "/key"})
	case "/nonce":
	case "/account":
		w.Header().Set("Location", base+"/account/1")
		answer(w, http.StatusCreated, map[string]string{"status": "valid"})
	case "/order":
		var order struct{ Identifiers []struct{ Value string } }
		if err := json.Unmarshal(payload, &order); err != nil || len(order.Identifiers) != 1 {
			http.Error(w, "one domain is expected", http.StatusBadRequest)
			return
		}
		c.domain, c.valid, c.chain = order.Identifiers[0].Value, false, nil
		w.Header().Set("Location", base+"/order/1")
		answer(w, http.StatusCreated, c.order(base))
	case "/order/1":
		answer(w, http.StatusOK, c.order(base))
	case "/authorization", "/challenge":
		if r.URL.Path == "/challenge" {
			c.valid = c.challenge() == nil
		}
		c.authorization(w, r.URL.Path, base)
	case "/finalize":
		if err := c.issue(payload); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		w.Header().Set("Location", base+"/order/1")
		answer(w, http.StatusOK, c.order(base))
	case "/certificate":
		_, _ = w.Write(c.chain)
	default:
		http.NotFound(w, r)
	}
}

// payloadOf returns the content of a signed request without checking the signature.
func payloadOf(r *http.Request) ([]byte, error) {
	if r.Method != http.MethodPost {
		return nil, nil
	}
	var signed struct{ Payload string }
	if err := json.NewDecoder(r.Body).Decode(&signed); err != nil {
		return nil, err
	}
	return base64.RawURLEncoding.DecodeString(signed.Payload)
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (c *CA) order(base string) map[string]any {
	out := map[string]any{"status": "pending", "identifiers": []map[string]string{{"type": "dns", "value": c.domain}},
		"authorizations": []string{base + "/authorization"}, "finalize": base + "/finalize"}
	switch {
	case c.chain != nil:
		out["status"], out["certificate"] = "valid", base+"/certificate"
	case c.valid:
		out["status"] = "ready"
	}
	return out
}

func (c *CA) authorization(w http.ResponseWriter, path, base string) {
	status := "pending"
	if c.valid {
		status = "valid"
	}
	challenge := map[string]string{"type": "tls-alpn-01", "url": base + "/challenge", "token": "token", "status": status}
	if path == "/challenge" {
		answer(w, http.StatusOK, challenge)
		return
	}
	answer(w, http.StatusOK, map[string]any{"status": status, "identifier": map[string]string{"type": "dns", "value": c.domain},
		"challenges": []any{challenge}})
}

// challenge looks for the certificate that only the server of the domain can show.
func (c *CA) challenge() error {
	conn, err := c.dial()
	if err != nil {
		return err
	}
	defer conn.Close()
	const protocol = "acme-tls/1"
	secure := tls.Client(conn, &tls.Config{ServerName: c.domain, NextProtos: []string{protocol}, InsecureSkipVerify: true})
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if err := secure.Handshake(); err != nil {
		return err
	}
	state := secure.ConnectionState()
	if names := state.PeerCertificates[0].DNSNames; state.NegotiatedProtocol != protocol || strings.Join(names, ",") != c.domain {
		return fmt.Errorf("got the protocol %q and a certificate for %v", state.NegotiatedProtocol, names)
	}
	return nil
}

func (c *CA) issue(payload []byte) error {
	var request struct{ CSR string }
	if err := json.Unmarshal(payload, &request); err != nil || !c.valid {
		return fmt.Errorf("the domain is not proven (%w)", err)
	}
	der, err := base64.RawURLEncoding.DecodeString(request.CSR)
	if err != nil {
		return err
	}
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return err
	}
	c.issued++
	template := &x509.Certificate{SerialNumber: big.NewInt(int64(c.issued + 1)), DNSNames: []string{c.domain},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(12 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if der, err = x509.CreateCertificate(rand.Reader, template, c.Root, csr.PublicKey, c.key); err != nil {
		return err
	}
	c.chain = append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), c.PEM()...)
	return nil
}
