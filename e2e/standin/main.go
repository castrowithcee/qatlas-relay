// Command standin supports the scenario: it finds free ports, probes addresses and prepares the state of a server
// and its clients where no command of qrelay does it yet.
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/castrowithcee/qatlas-relay/internal/core/busy"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/protocol"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "standin:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		args = []string{""}
	}
	// The name with the number of its arguments.
	switch fmt.Sprintf("%s/%d", args[0], len(args)-1) {
	case "ports/1":
		return ports(args[1], out)
	case "probe/1":
		return probe(args[1])
	case "listen/1":
		return listen(args[1])
	case "acme/2":
		return acme(args[1], args[2])
	case "server-key/0":
		return serverKey(out)
	case "join/2":
		return join(args[1], args[2], out)
	case "admit/2":
		return admit(args[1], args[2])
	case "services/0":
		return services(out)
	case "field/1":
		return field(args[1], os.Stdin, out)
	case "stream/1":
		return stream(args[1], out)
	case "echo/1":
		return echo(args[1])
	case "talk/2":
		return talk(args[1], args[2], out)
	case "reach/3":
		return reach(args[1], args[2], args[3], out)
	}
	return fmt.Errorf("usage: standin ports <count> | probe <addr> | listen <addr> | acme <addr> <root file> | server-key | join <address> <server key> | admit <key> <name> | services | field <name> | stream <file> | echo <addr> | talk <addr> <text> | reach <key> <service> <text>")
}

func probe(addr string) error {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	return c.Close()
}

// field prints a field of the JSON object in.
func field(name string, in io.Reader, out io.Writer) error {
	var object map[string]any
	if err := json.NewDecoder(in).Decode(&object); err != nil {
		return err
	}
	value, ok := object[name]
	if !ok {
		return fmt.Errorf("the object has no field %s", name)
	}
	_, err := fmt.Fprintln(out, value)
	return err
}

// ports holds all listeners until the end, so the printed ports differ.
func ports(count string, out io.Writer) error {
	n, err := strconv.Atoi(count)
	if err != nil {
		return err
	}
	for range n {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
		defer l.Close()
		if _, err := fmt.Fprintln(out, l.Addr().(*net.TCPAddr).Port); err != nil {
			return err
		}
	}
	return nil
}

// stream stands in for a stream to a service that runs through the client, until the file end exists.
func stream(end string, out io.Writer) error {
	dir, err := state.Dir(state.RoleClient, mode())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	streams, err := busy.Open(dir)
	if err != nil {
		return err
	}
	defer streams.Close()
	if !streams.Enter() {
		return errors.New("an update keeps streams away")
	}
	defer streams.Leave()
	if _, err := fmt.Fprintln(out, "running"); err != nil {
		return err
	}
	for {
		if _, err := os.Stat(end); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// modeEnv makes the stand-in work on the state of a system service, as "system".
const modeEnv = "STANDIN_MODE"

func mode() state.Mode {
	if os.Getenv(modeEnv) == string(state.ModeSystem) {
		return state.ModeSystem
	}
	return state.ModeUser
}

// listen makes the server of this home listen on addr.
func listen(addr string) error {
	config := server.DefaultConfig()
	config.Listen = addr
	return server.SaveConfig(mode(), config)
}

// serverKey prints the key of the server.
func serverKey(out io.Writer) error {
	return with(state.RoleServer, func(ctx context.Context, store *state.Store) error {
		settings, err := server.LoadSettings(ctx, store, mode())
		if err != nil {
			return err
		}
		return printKey(out, settings.Key.Public())
	})
}

// join ties the client of this home to the relay at address, without an invitation, and prints its key.
func join(address, key string, out io.Writer) error {
	return with(state.RoleClient, func(ctx context.Context, store *state.Store) error {
		k, err := parseKey(key)
		if err != nil {
			return err
		}
		if err := client.SaveRelay(ctx, store, client.Relay{Address: address, ServerKey: k}); err != nil {
			return err
		}
		own, err := client.MachineKey(ctx, store)
		if err != nil {
			return err
		}
		return printKey(out, own.Public())
	})
}

// admit lets the machine with key into the relay of this home.
func admit(key, name string) error {
	return with(state.RoleServer, func(ctx context.Context, store *state.Store) error {
		k, err := parseKey(key)
		if err != nil {
			return err
		}
		return server.Admit(ctx, store, k, name, name)
	})
}

// services prints the machine and the name of every service that the server of this home knows of.
func services(out io.Writer) error {
	return with(state.RoleServer, func(ctx context.Context, store *state.Store) error {
		rows, err := store.SQL().QueryContext(ctx, `SELECT machines.name, services.name FROM services
			JOIN machines ON machines.id = services.machine ORDER BY 1, 2`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var machine, service string
			if err := rows.Scan(&machine, &service); err != nil {
				return err
			}
			if _, err := fmt.Fprintln(out, machine, service); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}

func with(role state.Role, do func(context.Context, *state.Store) error) error {
	store, err := state.Open(role, mode())
	if err != nil {
		return err
	}
	return errors.Join(do(context.Background(), store), store.Close())
}

func printKey(out io.Writer, key protocol.PublicKey) error {
	_, err := fmt.Fprintln(out, hex.EncodeToString(key.Encode()))
	return err
}

func parseKey(s string) (protocol.PublicKey, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return protocol.PublicKey{}, err
	}
	return protocol.ParsePublicKey(b)
}
