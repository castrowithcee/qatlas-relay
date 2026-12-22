package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// Config says how the server is reached. The administrator writes it; the service, which the network reaches, only
// reads it. It holds no secret.
type Config struct {
	// Domain is the name the clients connect to, empty before the setup.
	Domain   string `json:"domain,omitempty"`
	Relay    string `json:"relay"`    // name of the relay
	Operator string `json:"operator"` // name of the person who runs it
	Listen   string `json:"listen"`   // address of the listener
	// Proxies are the networks of the reverse proxy in front of the server. Only its word about the source of a
	// connection counts.
	Proxies []netip.Prefix `json:"proxies"`
	// Direct is a server that has port 443 to itself and gets its certificate on its own.
	Direct bool `json:"direct,omitempty"`
	// Route is what the setup changed in the reverse proxy, nil without one.
	Route *proxy.Record `json:"route,omitempty"`
	// Parked is the way through the proxy that lost port 443, kept to switch back.
	Parked *Parked `json:"parked,omitempty"`
	// ConnectAllowed says that the setup turned on the SELinux switch that lets the proxy reach the relay.
	ConnectAllowed bool `json:"selinux_connect,omitempty"`
}

// Parked is a stopped proxy whose route to the relay is still in place, with the part of the configuration for it.
type Parked struct {
	Proxy   proxy.Stopped  `json:"proxy"`
	Domain  string         `json:"domain"`
	Listen  string         `json:"listen"`
	Sources []netip.Prefix `json:"sources"`
	// Entry is the address on which the proxy takes HTTPS connections.
	Entry string       `json:"entry"`
	Route proxy.Record `json:"route"`
	// Confined says that SELinux held the proxy as a web server, which it needs the switch for.
	Confined bool `json:"confined,omitempty"`
}

// configFormat is the version of the file. A newer one is not read.
const configFormat = 1

type configFile struct {
	Format int `json:"format"`
	Config
}

const configName = "server.json"

// DefaultPort is the port of the listener unless another program has it.
const DefaultPort = 4480

// DirectListen is the address of a server that has port 443 to itself.
const DirectListen = ":443"

// DefaultConfig makes a server that only this machine reaches.
func DefaultConfig() Config {
	return Config{Relay: "Qatlas Relay", Operator: "Operator", Listen: fmt.Sprintf("127.0.0.1:%d", DefaultPort),
		Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}}
}

func configPath(mode state.Mode) (string, error) {
	dir, err := state.ConfigDir(state.RoleServer, mode)
	return filepath.Join(dir, configName), err
}

// LoadConfig returns the configuration, or the default one where none was written.
func LoadConfig(mode state.Mode) (Config, error) {
	path, err := configPath(mode)
	if err != nil {
		return Config{}, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, err
	}
	var f configFile
	if err := json.Unmarshal(b, &f); err != nil {
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}
	if f.Format != configFormat {
		return Config{}, fmt.Errorf("%s has format %d, this qrelay reads %d", path, f.Format, configFormat)
	}
	return f.Config, nil
}

// SaveConfig replaces the configuration in one step. It takes effect with the next start.
func SaveConfig(mode state.Mode, c Config) error {
	path, err := configPath(mode)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(configFile{configFormat, c}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+configName+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(b, '\n'))
	if err := errors.Join(err, f.Chmod(0o644), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// RemoveConfig forgets the configuration.
func RemoveConfig(mode state.Mode) error {
	path, err := configPath(mode)
	if err != nil {
		return err
	}
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
