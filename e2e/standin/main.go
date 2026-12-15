// Command standin supports the scenario: it finds free ports, probes addresses and plays a server and clients
// that keep one connection open and remember who they are.
package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "standin:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	switch {
	case len(args) == 2 && args[0] == "ports":
		return ports(args[1], out)
	case len(args) == 2 && args[0] == "probe":
		c, err := net.Dial("tcp", args[1])
		if err != nil {
			return err
		}
		return c.Close()
	case len(args) == 2 && args[0] == "server":
		return server(args[1])
	case len(args) == 2 && args[0] == "client":
		return client(args[1])
	case len(args) == 1 && args[0] == "state":
		return printState(out)
	}
	return fmt.Errorf("usage: standin ports <count> | probe <addr> | server <addr> | client <addr> | state")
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

// server gives every connection its own number and holds it open until the client leaves.
func server(addr string) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	for n := 1; ; n++ {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go func() {
			defer c.Close()
			if _, err := fmt.Fprintf(c, "peer-%d\n", n); err == nil {
				_, _ = io.Copy(io.Discard, c)
			}
		}()
	}
}

// client stores the name the server gives it in its own configuration folder and stays connected.
func client(addr string) error {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer c.Close()
	name, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err
	}
	path, err := statePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Rename, so a reader never sees a partly written file.
	if err := os.WriteFile(path+".new", []byte(name), 0o600); err != nil {
		return err
	}
	if err := os.Rename(path+".new", path); err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, c)
	return err
}

func statePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "standin", "name"), nil
}

func printState(out io.Writer) error {
	path, err := statePath()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, err = out.Write(b)
	return err
}
