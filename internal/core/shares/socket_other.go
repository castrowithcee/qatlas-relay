//go:build !linux && !darwin

package shares

import (
	"errors"
	"io/fs"
	"net"
)

const socketsSupported = false

func fileOwner(fs.FileInfo) (uint32, bool) { return 0, false }

func peerUID(*net.UnixConn) (uint32, error) { return 0, errors.ErrUnsupported }
