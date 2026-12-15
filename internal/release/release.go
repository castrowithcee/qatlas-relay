// Package release holds the identity qrelay trusts for its releases: the signature namespace, the public keys that
// may sign a release and the names of the release files. Verification itself lives in qatlas-kit.
package release

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	"golang.org/x/crypto/ssh"
)

const (
	// Namespace is the SSHSIG namespace every release signature is made for.
	Namespace = "qrelay-release"
	// SignatureAsset is the name of the release file that holds the signature over checksums.txt.
	SignatureAsset = "checksums.txt.sig"
	// Program is the executable and the archive prefix.
	Program = "qrelay"
	// ManEntry is the main manpage inside the release archive.
	ManEntry = "share/man/man1/qrelay.1"
	// APIEnv replaces the release API in a test build only.
	APIEnv = "QRELAY_RELEASE_API"
	// DefaultAPI is the GitHub API base of the public repository the releases come from.
	DefaultAPI = "https://api.github.com/repos/castrowithcee/qatlas-relay"
	// PageURL is the release page the installers download from.
	PageURL = "https://github.com/castrowithcee/qatlas-relay/releases"
)

// trustedKeyLines lists the public keys that may sign a release, in authorized_keys format. A successor key is
// added one release before a rotation so that installed programs already trust it. The list is fixed at build
// time and must match .github/release-allowed-signers. While it is empty, the release workflow refuses to release.
var trustedKeyLines = []string{
	"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIK0PoytJcVxLSVC63oGaNh7xuoXlQcgXlpz+VFhosPZu",
}

// testKeyLines is set only with -ldflags -X, to build a program for the scenario that trusts a test key and may
// take its release API from the environment. A release build leaves it empty.
var testKeyLines string

// TrustedKeys returns the compiled-in public keys that may sign a release.
func TrustedKeys() []ssh.PublicKey {
	lines := append([]string(nil), trustedKeyLines...)
	for _, line := range strings.Split(testKeyLines, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	keys := make([]ssh.PublicKey, 0, len(lines))
	for _, line := range lines {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil {
			panic("release: invalid compiled-in public key: " + err.Error())
		}
		keys = append(keys, key)
	}
	return keys
}

// API returns the release API base. Only a test build takes it from the environment, so that no production
// program can be pointed at another server.
func API() string {
	if v := os.Getenv(APIEnv); v != "" && testKeyLines != "" {
		return v
	}
	return DefaultAPI
}

// ArchiveName names the archive of a version for this platform, or "" where no release is built.
func ArchiveName(version string) string {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return ""
	}
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("%s_%s_%s_%s%s", Program, version, runtime.GOOS, runtime.GOARCH, ext)
}
