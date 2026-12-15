package main

import (
	"net"
	"net/http"
	"os"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/acmefake"
)

// acme runs a certificate authority on addr that looks for every domain on port 443 of this machine, and writes its
// root certificate to file.
func acme(addr, file string) error {
	ca, err := acmefake.New(func() (net.Conn, error) { return net.DialTimeout("tcp", "127.0.0.1:443", 5*time.Second) })
	if err != nil {
		return err
	}
	if err := os.WriteFile(file, ca.PEM(), 0o644); err != nil {
		return err
	}
	return http.ListenAndServe(addr, ca)
}
