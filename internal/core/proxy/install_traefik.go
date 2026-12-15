package proxy

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
)

// Where an installed Traefik lives. Its vendor offers no packages, only a program.
const (
	traefikReleases = "https://github.com/traefik/traefik/releases"
	traefikProgram  = "/usr/local/bin/traefik"
	traefikState    = "/var/lib/traefik"
	traefikUnit     = "/etc/systemd/system/traefik.service"
	traefikRoutes   = "/etc/traefik/conf.d"
	traefikResolver = "letsencrypt"
)

var (
	//go:embed traefik.yml
	traefikConfig []byte
	//go:embed traefik.service
	traefikService []byte
	// traefikVersion accepts the versions that understand the configuration of qrelay.
	traefikVersion = regexp.MustCompile(`^v3\.[0-9]+\.[0-9]+$`)
)

// The program of Traefik has some 200 MiB; more than these limits is something else.
const (
	maxArchive = 300 << 20
	maxProgram = 1 << 30
	maxSums    = 64 << 10
)

// findTraefik completes the installation with the newest release of the vendor.
func (h Host) findTraefik(ctx context.Context, i *Installation) error {
	if _, err := traefikArchive(""); err != nil {
		return err
	}
	fail := func(err error) error {
		return &core.Error{Code: output.CodeRuntime, Message: fmt.Sprintf("the newest release of Traefik was not found: %v", err),
			NextStep: "Check the connection to " + h.Releases + ", or install caddy instead."}
	}
	// The page of the newest release redirects to the one with its version.
	client := *h.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, h.Releases+"/latest", nil)
	if err != nil {
		return fail(err)
	}
	res, err := client.Do(req)
	if err != nil {
		return fail(err)
	}
	_ = res.Body.Close()
	version := path.Base(res.Header.Get("Location"))
	if !traefikVersion.MatchString(version) {
		return fail(fmt.Errorf("%s answers %s with the version %q, qrelay knows only Traefik 3", h.Releases, res.Status, version))
	}
	i.Source, i.Version = h.Releases+"/tag/"+version, version
	i.Files = []Change{{Path: h.path("/etc/traefik/traefik.yml"), After: traefikConfig}, {Path: h.path(traefikUnit), After: traefikService}}
	return nil
}

// traefikArchive is the name of the file with the program for this machine.
func traefikArchive(version string) (string, error) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return "", &core.Error{Code: output.CodeInvalidRequest, Message: "qrelay installs Traefik only on amd64 and arm64", NextStep: "Install caddy instead."}
	}
	return fmt.Sprintf("traefik_%s_linux_%s.tar.gz", version, runtime.GOARCH), nil
}

func (h Host) installTraefik(ctx context.Context, i Installation, done *Steps) error {
	if err := os.MkdirAll(h.path(traefikRoutes), 0o755); err != nil {
		return err
	}
	done.Add(func(context.Context) error { return removed(h.path(traefikProgram)) })
	if err := h.fetchTraefik(ctx, i.Version); err != nil {
		return err
	}
	if err := h.systemUser(ctx, "traefik", traefikState, done); err != nil {
		return err
	}
	if err := h.do(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	done.Add(func(ctx context.Context) error {
		return h.do(ctx, "systemctl", "disable", "--quiet", "--now", "traefik")
	})
	return h.do(ctx, "systemctl", "enable", "--quiet", "--now", "traefik")
}

// cleanTraefik is the last step back: it removes the state, certificates included, and the folders, which are empty.
func (h Host) cleanTraefik(ctx context.Context) error {
	return errors.Join(os.RemoveAll(h.path(traefikState)), removed(h.path(traefikRoutes)), removed(h.path("/etc/traefik")),
		h.do(ctx, "systemctl", "daemon-reload"))
}

// fetchTraefik downloads the program and puts it in place once the archive has the checksum that the vendor published.
func (h Host) fetchTraefik(ctx context.Context, version string) error {
	name, err := traefikArchive(version)
	if err != nil {
		return err
	}
	from := h.Releases + "/download/" + version + "/"
	var sums strings.Builder
	if err := h.download(ctx, from+"traefik_"+version+"_checksums.txt", &sums, maxSums); err != nil {
		return err
	}
	want := checksumOf(sums.String(), name)
	if want == "" {
		return fmt.Errorf("the release %s has no checksum for %s", version, name)
	}
	dir := filepath.Dir(h.path(traefikProgram))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	archive, err := os.CreateTemp(dir, ".traefik-archive-*")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	hash := sha256.New()
	if err := h.download(ctx, from+name, io.MultiWriter(archive, hash), maxArchive); err != nil {
		return err
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return fmt.Errorf("%s has the checksum %s instead of %s", name, got, want)
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return unpackProgram(archive, h.path(traefikProgram))
}

func checksumOf(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == name && len(f[0]) == hex.EncodedLen(sha256.Size) {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

func (h Host) download(ctx context.Context, url string, to io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := h.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answers %s", url, res.Status)
	}
	n, err := io.Copy(to, io.LimitReader(res.Body, limit+1))
	if err == nil && n > limit {
		err = fmt.Errorf("%s is larger than expected", url)
	}
	return err
}

// unpackProgram puts the file "traefik" of the archive at path, in one step.
func unpackProgram(archive io.Reader, to string) error {
	packed, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	files := tar.NewReader(packed)
	for {
		head, err := files.Next()
		if err != nil {
			return fmt.Errorf("the archive has no program: %w", err)
		}
		if head.Name != "traefik" || head.Typeflag != tar.TypeReg {
			continue
		}
		if head.Size > maxProgram {
			return errors.New("the program in the archive is larger than expected")
		}
		f, err := os.CreateTemp(filepath.Dir(to), ".traefik-*")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = io.Copy(f, files)
		if err := errors.Join(err, f.Chmod(0o755), f.Close()); err != nil {
			return err
		}
		return os.Rename(f.Name(), to)
	}
}
