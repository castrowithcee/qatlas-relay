// Package releasefake serves the subset of the GitHub releases that the self-update and the installers read, signed
// by a test key. It is for tests and the scenario only and needs no network.
package releasefake

import (
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/release/installer"
	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/release"
)

const (
	apiPath  = "/repos/castrowithcee/qatlas-relay"
	pagePath = "/castrowithcee/qatlas-relay/releases"
)

// Release is one release to serve: its tag and the program of this platform.
type Release struct {
	Tag     string
	Program []byte
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type rel struct {
	TagName    string  `json:"tag_name"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

// Server is a running fake release server.
type Server struct {
	srv      *httptest.Server
	releases []rel
	blobs    map[string][]byte // by asset number
	files    map[string][]byte // by "<tag>/<name>"
	latest   string            // newest stable tag
}

// fatal adapts the log to the testing.TB that the kit's test helpers take, for use outside a test.
type fatal struct{ testing.TB }

func (fatal) Cleanup(func())            {}
func (fatal) Helper()                   {}
func (fatal) Fatal(a ...any)            { log.Fatal(a...) }
func (fatal) Fatalf(f string, a ...any) { log.Fatalf(f, a...) }

// Outside returns a testing.TB that ends the process on a failure, for the scenario helper.
func Outside() testing.TB { return fatal{} }

// New starts a server with releases, the newest first as GitHub lists them. Each holds the archive of this platform
// with the program, a manpage and the units of the services, and its installer.
func New(t testing.TB, signer ssh.Signer, releases ...Release) *Server {
	t.Helper()
	s := &Server{blobs: map[string][]byte{}, files: map[string][]byte{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	for _, r := range releases {
		s.publish(t, signer, r)
	}
	return s
}

func (s *Server) publish(t testing.TB, signer ssh.Signer, r Release) {
	t.Helper()
	archive := release.ArchiveName(r.Tag)
	entry, zipped := "bin/"+release.Program, strings.HasSuffix(archive, ".zip")
	if zipped {
		entry += ".exe"
	}
	content := []releasetest.File{{Name: entry, Body: r.Program}}
	if !zipped {
		content = append(content, releasetest.File{Name: release.ManEntry, Body: []byte(".TH QRELAY 1 " + r.Tag + "\n")})
	}
	units, err := service.Units()
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range units {
		content = append(content, releasetest.File{Name: name, Body: body})
	}
	assets := releasetest.Release(t, signer, release.Namespace, release.SignatureAsset,
		map[string][]byte{archive: releasetest.Archive(t, archive, content...)})
	entryOf := rel{TagName: r.Tag, Prerelease: strings.Contains(r.Tag, "-")}
	for name, body := range assets {
		id := strconv.Itoa(len(s.blobs) + 1)
		s.blobs[id] = body
		s.files[r.Tag+"/"+name] = body
		entryOf.Assets = append(entryOf.Assets, asset{Name: name, URL: s.API() + "/releases/assets/" + id})
	}
	name, body := installScript(t, signer)
	s.files[r.Tag+"/"+name] = body
	s.releases = append(s.releases, entryOf)
	if s.latest == "" && !entryOf.Prerelease {
		s.latest = r.Tag
	}
}

// installScript renders the installer of this platform with the test key as the trusted one.
func installScript(t testing.TB, signer ssh.Signer) (string, []byte) {
	t.Helper()
	name, render := "install.sh", installer.Shell
	if runtime.GOOS == "windows" {
		name, render = "install.ps1", installer.PowerShell
	}
	script, err := render(installer.Params{
		Program: release.Program, ReleasesURL: release.PageURL, Namespace: release.Namespace,
		SignatureAsset: release.SignatureAsset, TrustedKeys: []ssh.PublicKey{signer.PublicKey()},
		Targets: []string{runtime.GOOS + "/" + runtime.GOARCH},
	})
	if err != nil {
		t.Fatal(err)
	}
	return name, script
}

// API is the repository API base to give the self-update.
func (s *Server) API() string { return s.srv.URL + apiPath }

// Page is the release page to give the installers.
func (s *Server) Page() string { return s.srv.URL + pagePath }

// Close stops the server.
func (s *Server) Close() { s.srv.Close() }

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if path, ok := strings.CutPrefix(r.URL.Path, apiPath+"/releases"); ok {
		s.serveAPI(w, r, path)
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, pagePath)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.servePage(w, r, path)
}

func (s *Server) serveAPI(w http.ResponseWriter, r *http.Request, path string) {
	if path == "" {
		page := s.releases
		if r.URL.Query().Get("page") != "1" {
			page = []rel{}
		}
		_ = json.NewEncoder(w).Encode(page)
		return
	}
	if blob, ok := s.blobs[strings.TrimPrefix(path, "/assets/")]; ok {
		_, _ = w.Write(blob)
		return
	}
	for _, x := range s.releases {
		if "/tags/"+x.TagName == path {
			_ = json.NewEncoder(w).Encode(x)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) servePage(w http.ResponseWriter, r *http.Request, path string) {
	if name, ok := strings.CutPrefix(path, "/latest/download/"); ok {
		path = "/download/" + s.latest + "/" + name
	}
	switch {
	case path == "/latest" && s.latest != "":
		http.Redirect(w, r, s.Page()+"/tag/"+s.latest, http.StatusFound)
	case path == "/tag/"+s.latest:
		w.WriteHeader(http.StatusOK)
	default:
		body, ok := s.files[strings.TrimPrefix(path, "/download/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write(body)
	}
}
