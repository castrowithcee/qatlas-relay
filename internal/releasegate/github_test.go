package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeGitHub serves the reads of verify for repository o/r: the commit sha1 is main's ancestor with a green
// final-check status, every other commit is unknown.
func fakeGitHub(t *testing.T) *client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fake-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/repos/o/r/compare/" + sha1 + "...main":
			_, _ = w.Write([]byte(`{"status":"ahead"}`))
		case "/repos/o/r/compare/" + sha2 + "...main":
			_, _ = w.Write([]byte(`{"status":"diverged"}`))
		case "/repos/o/r/commits":
			if r.URL.Query().Get("sha") != "main" || r.URL.Query().Get("per_page") != "50" {
				http.Error(w, "bad query", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`[{"sha":"` + sha1 + `"},{"sha":"` + sha3 + `"}]`))
		case "/repos/o/r/commits/" + sha1 + "/check-runs":
			_, _ = w.Write([]byte(`{"total_count":1,"check_runs":[{"id":4,"name":"final-check","status":"completed","conclusion":"success"}]}`))
		case "/repos/o/r/commits/" + sha1 + "/statuses":
			_, _ = w.Write([]byte(`[]`))
		case "/repos/o/r/git/matching-refs/tags/v1.0.0":
			_, _ = w.Write([]byte(`[{"ref":"refs/tags/v1.0.0-rc.1"},{"ref":"refs/tags/v1.0.00"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return newClient(srv.URL, "o/r", "fake-token")
}

func TestClientReads(t *testing.T) {
	c := fakeGitHub(t)
	for commit, want := range map[string]bool{sha1: true, sha2: false, sha3: false} {
		if on, err := c.onMain(commit); err != nil || on != want {
			t.Errorf("onMain(%s) = %v, %v; want %v", commit, on, err, want)
		}
	}
	if tip, err := c.mainTip(maxCandidates); err != nil || strings.Join(tip, " ") != sha1+" "+sha3 {
		t.Errorf("mainTip = %v, %v", tip, err)
	}
	if exists, err := c.tagExists("v1.0.0"); err != nil || exists {
		t.Errorf("tagExists = %v, %v; a longer tag or a candidate must not count", exists, err)
	}
}

func TestVerifyThroughClient(t *testing.T) {
	c := fakeGitHub(t)
	l := lookups{tagExists: func() (bool, error) { return c.tagExists("v1.0.0") }, onMain: c.onMain, mainTip: c.mainTip, checks: c.checkRuns, statuses: c.statuses}
	for _, commit := range []string{"", sha1} {
		if got, err := verify("v1.0.0", mainRef, commit, l); err != nil || got != sha1 {
			t.Errorf("verify(%q) = %q, %v; want %s", commit, got, err, sha1)
		}
	}
	_, err := verify("v1.0.0", mainRef, sha2, l)
	wantRefusal(t, err, reasonNotOnMain, "not on main")
}

func TestClientErrorsHideToken(t *testing.T) {
	c := fakeGitHub(t)
	c.token = "wrong"
	_, err := c.mainTip(1)
	if err == nil || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("error = %v", err)
	}
}
