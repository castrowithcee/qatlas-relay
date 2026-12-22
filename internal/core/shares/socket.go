package shares

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// isPath reports whether target means a Unix socket. A URL is no path.
func isPath(target string) bool {
	return strings.ContainsAny(target, `/\`) && !strings.Contains(target, "://")
}

// checkPath checks what a path says by itself. What lies there only the running client can tell, with its own rights.
func checkPath(target string) error {
	switch {
	case !socketsSupported:
		return invalid(NoSockets, "Share a TCP port instead.", "Unix sockets cannot be shared under Windows")
	case !filepath.IsAbs(target):
		return invalid(NotAbsolute, "Use the full path, which starts with a slash.", "%q is no absolute path", target)
	}
	return nil
}

// socket is an open connection to a socket with what was found on the way.
type socket struct {
	conn     *net.UnixConn
	owner    uint32
	powerful bool
}

// openSocket connects to the socket at target, if it belongs to owner and that user or root answers there. Without
// owner the one it has now is taken.
func openSocket(ctx context.Context, target string, owner *int64) (socket, error) {
	// The checks and the connection use the path without links, so a link cannot lead one of them somewhere else.
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return socket{}, unreachable(target, err)
	}
	info, err := os.Lstat(resolved)
	if err != nil {
		return socket{}, unreachable(target, err)
	}
	if info.Mode()&fs.ModeSocket == 0 {
		return socket{}, invalid(NotSocket, "Name the socket on which the service listens.", "%s is no Unix socket", target)
	}
	uid, ok := fileOwner(info)
	if !ok || owner != nil && int64(uid) != *owner {
		return socket{}, otherOwner(target)
	}
	d := net.Dialer{Timeout: dialTimeout}
	conn, err := d.DialContext(ctx, "unix", resolved)
	if err != nil {
		return socket{}, unreachable(target, err)
	}
	unix := conn.(*net.UnixConn)
	// The path may lead elsewhere by now, so the other end of this very connection has to prove itself.
	if peer, err := peerUID(unix); err != nil || !trusted(peer, uid) {
		_ = unix.Close()
		return socket{}, otherOwner(target)
	}
	return socket{unix, uid, powerful(info, target, resolved)}, nil
}

// trusted reports whether the user peer may answer on a socket of owner.
func trusted(peer, owner uint32) bool { return peer == owner || peer == 0 }

// dialSocket connects to a shared socket, as long as it is what was shared.
func dialSocket(ctx context.Context, s stored) (Local, error) {
	if err := checkPath(s.target); err != nil {
		return nil, err
	}
	if !s.owner.Valid {
		return nil, otherOwner(s.target)
	}
	found, err := openSocket(ctx, s.target, &s.owner.Int64)
	if err != nil {
		return nil, err
	}
	if found.powerful && !s.confirmed {
		_ = found.conn.Close()
		return nil, powerfulRefusal(s.target)
	}
	return found.conn, nil
}

func unreachable(target string, err error) error {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return invalid(Denied, "The client has to run under the user of the service.", "the client may not open %s", target)
	case errors.Is(err, fs.ErrNotExist):
		return invalid(Missing, "Start the service, or check the path. The system service under Linux sees no homes, /tmp or /run/user.",
			"there is nothing at %s", target)
	}
	return invalid(Unanswered, "Start the service, or check the path.", "%s cannot be opened: %v", target, err)
}

func otherOwner(target string) error {
	return invalid(OtherOwner, "If that is meant, share it again with: qrelay share change",
		"%s does not belong to the user who is remembered, or another one answers there", target)
}

func powerfulRefusal(target string) error {
	return invalid(Powerful, "Confirm it if you want that, in the command line with --yes.",
		"whoever reaches %s has practically root on this machine", target)
}

// The sockets of services that do as root whatever their caller asks: by file name, by the end of the path, and at
// their usual places, to find them under another name.
var (
	powerfulNames = []string{"docker.sock", "docker.raw.sock", "podman.sock", "containerd.sock", "crio.sock",
		"buildkitd.sock", "libvirt-sock", "snapd.socket", "system_bus_socket"}
	powerfulEnds   = []string{"/systemd/private", "/lxd/unix.socket", "/incus/unix.socket"}
	powerfulPlaces = []string{"/var/run/docker.sock", "/run/podman/podman.sock", "/run/containerd/containerd.sock",
		"/var/lib/lxd/unix.socket", "/var/snap/lxd/common/lxd/unix.socket", "/var/lib/incus/unix.socket",
		"/run/systemd/private", "/var/run/libvirt/libvirt-sock", "/var/run/dbus/system_bus_socket"}
)

// powerful reports whether the socket info, reached as target and lying at resolved, gives practically root.
func powerful(info fs.FileInfo, target, resolved string) bool {
	for _, p := range []string{filepath.ToSlash(target), filepath.ToSlash(resolved)} {
		p = strings.ToLower(path.Clean(p))
		if slices.Contains(powerfulNames, path.Base(p)) ||
			slices.ContainsFunc(powerfulEnds, func(end string) bool { return strings.HasSuffix(p, end) }) {
			return true
		}
	}
	return slices.ContainsFunc(powerfulPlaces, func(place string) bool {
		known, err := os.Stat(place)
		return err == nil && os.SameFile(known, info)
	})
}
