package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	sha1    = "1111111111111111111111111111111111111111"
	sha2    = "2222222222222222222222222222222222222222"
	sha3    = "3333333333333333333333333333333333333333"
	mainRef = "refs/heads/main"
)

func runOf(id int64, status, conclusion string) checkRun {
	return checkRun{ID: id, Name: finalCheck, Status: status, Conclusion: conclusion}
}

func statusOf(id int64, state string) commitStatus {
	return commitStatus{ID: id, Context: finalCheck, State: state}
}

// world is a canned repository: commits of main newest first, and the checks and statuses of each commit.
type world struct {
	exists   bool
	onMain   map[string]bool
	tip      []string
	runs     map[string][]checkRun
	statuses map[string][]commitStatus
}

func (w world) lookups() lookups {
	return lookups{
		tagExists: func() (bool, error) { return w.exists, nil },
		onMain:    func(c string) (bool, error) { return w.onMain[c], nil },
		mainTip:   func(int) ([]string, error) { return w.tip, nil },
		checks:    func(c string) ([]checkRun, error) { return w.runs[c], nil },
		statuses:  func(c string) ([]commitStatus, error) { return w.statuses[c], nil },
	}
}

func one(runs []checkRun, statuses []commitStatus) world {
	return world{
		onMain: map[string]bool{sha1: true}, tip: []string{sha1},
		runs: map[string][]checkRun{sha1: runs}, statuses: map[string][]commitStatus{sha1: statuses},
	}
}

func TestVerifyGivenCommit(t *testing.T) {
	green, red := []checkRun{runOf(1, "completed", "success")}, []checkRun{runOf(1, "completed", "failure")}
	other := []checkRun{{ID: 9, Name: "checks", Status: "completed", Conclusion: "success"}}
	notMain := one(green, nil)
	notMain.onMain = nil
	tagged := one(green, nil)
	tagged.exists = true
	tests := []struct {
		name, version, ref, commit string
		w                          world
		reason, want               string // empty reason means success
	}{
		{"green check", "v1.2.3", mainRef, sha1, one(green, nil), "", ""},
		{"green status", "v1.2.3", mainRef, sha1, one(nil, []commitStatus{statusOf(1, "success")}), "", ""},
		{"both green", "v1.2.3", mainRef, sha1, one(green, []commitStatus{statusOf(1, "success")}), "", ""},
		{"uppercase SHA", "v1.2.3", mainRef, strings.ToUpper(sha1), one(green, nil), "", ""},
		{"newest rerun green", "v1.2.3", mainRef, sha1, one([]checkRun{runOf(1, "completed", "failure"), runOf(7, "completed", "success")}, nil), "", ""},
		{"newest status green after red", "v1.2.3", mainRef, sha1, one(nil, []commitStatus{statusOf(9, "success"), statusOf(3, "failure")}), "", ""},
		{"check green, status red", "v1.2.3", mainRef, sha1, one(green, []commitStatus{statusOf(1, "failure")}), reasonCheckFailed, "status of"},
		{"check red, status green", "v1.2.3", mainRef, sha1, one(red, []commitStatus{statusOf(1, "success")}), reasonCheckFailed, "check run of"},
		{"check green, status pending", "v1.2.3", mainRef, sha1, one(green, []commitStatus{statusOf(1, "pending")}), reasonCheckRunning, "still pending"},
		{"missing", "v1.2.3", mainRef, sha1, one(other, []commitStatus{{ID: 1, Context: "other", State: "success"}}), reasonNoCheck, "no final-check"},
		{"check running", "v1.2.3", mainRef, sha1, one([]checkRun{runOf(1, "in_progress", "")}, nil), reasonCheckRunning, "still in_progress"},
		{"status pending", "v1.2.3", mainRef, sha1, one(nil, []commitStatus{statusOf(1, "pending")}), reasonCheckRunning, "still pending"},
		{"check red", "v1.2.3", mainRef, sha1, one(red, nil), reasonCheckFailed, "ended with failure"},
		{"status red", "v1.2.3", mainRef, sha1, one(nil, []commitStatus{statusOf(1, "error")}), reasonCheckFailed, "is error"},
		{"newest rerun red", "v1.2.3", mainRef, sha1, one([]checkRun{runOf(1, "completed", "success"), runOf(2, "completed", "failure")}, nil), reasonCheckFailed, "ended with failure"},
		{"not on main", "v1.2.3", mainRef, sha1, notMain, reasonNotOnMain, "not on main"},
		{"tag exists", "v1.2.3", mainRef, sha1, tagged, reasonTagExists, "already exists"},
		{"bad version", "v1.2", mainRef, sha1, one(green, nil), reasonVersion, "not a valid"},
		{"candidate", "v1.2.3-rc.1", mainRef, sha1, one(green, nil), "", ""},
		{"candidate two digits", "v1.2.3-rc.12", mainRef, sha1, one(green, nil), "", ""},
		{"prerelease", "v1.2.3-rc1", mainRef, sha1, one(green, nil), reasonVersion, "not a valid"},
		{"candidate zero", "v1.2.3-rc.0", mainRef, sha1, one(green, nil), reasonVersion, "not a valid"},
		{"candidate leading zero", "v1.2.3-rc.01", mainRef, sha1, one(green, nil), reasonVersion, "not a valid"},
		{"beta", "v1.2.3-beta.1", mainRef, sha1, one(green, nil), reasonVersion, "not a valid"},
		{"build metadata", "v1.2.3+x", mainRef, sha1, one(green, nil), reasonVersion, "not a valid"},
		{"candidate without number", "v1.2.3-rc.", mainRef, sha1, one(green, nil), reasonVersion, "not a valid"},
		{"other ref", "v1.2.3", "refs/heads/x", sha1, one(green, nil), reasonRef, "refs/heads/main"},
		{"short commit", "v1.2.3", mainRef, sha1[:7], one(green, nil), reasonBadCommit, "40-digit"},
		{"non-hex commit", "v1.2.3", mainRef, strings.Repeat("g", 40), one(green, nil), reasonBadCommit, "40-digit"},
		{"branch name as commit", "v1.2.3", mainRef, "main", one(green, nil), reasonBadCommit, "40-digit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := verify(tt.version, tt.ref, tt.commit, tt.w.lookups())
			if tt.reason == "" {
				if err != nil || got != strings.ToLower(tt.commit) {
					t.Fatalf("verify = %q, %v; want %s", got, err, strings.ToLower(tt.commit))
				}
				return
			}
			wantRefusal(t, err, tt.reason, tt.want)
			if got != "" {
				t.Fatalf("commit %q returned with a refusal", got)
			}
		})
	}
}

func wantRefusal(t *testing.T, err error, reason, text string) {
	t.Helper()
	r, ok := errors.AsType[*refusal](err)
	if !ok || r.reason != reason || !strings.Contains(err.Error(), text) {
		t.Fatalf("error = %v, want reason %q containing %q", err, reason, text)
	}
}

func TestVerifyDefaultsToNewestGreenCommit(t *testing.T) {
	green := []checkRun{runOf(1, "completed", "success")}
	red := []checkRun{runOf(1, "completed", "failure")}
	w := world{
		tip:  []string{sha1, sha2, sha3},
		runs: map[string][]checkRun{sha1: red, sha3: green, sha2: green},
	}
	if got, err := verify("v1.0.0", mainRef, "", w.lookups()); err != nil || got != sha2 {
		t.Fatalf("red tip: got %q, %v; want %s", got, err, sha2)
	}
	w.runs = map[string][]checkRun{sha3: green}
	if got, err := verify("v1.0.0", mainRef, "", w.lookups()); err != nil || got != sha3 {
		t.Fatalf("tip without final-check: got %q, %v; want %s", got, err, sha3)
	}
	w.runs = map[string][]checkRun{sha1: green, sha2: green}
	w.statuses = map[string][]commitStatus{sha1: {statusOf(1, "pending")}}
	if got, err := verify("v1.0.0", mainRef, "", w.lookups()); err != nil || got != sha2 {
		t.Fatalf("running tip: got %q, %v; want %s", got, err, sha2)
	}
	w.runs, w.statuses = map[string][]checkRun{sha1: red, sha2: {runOf(1, "queued", "")}}, nil
	_, err := verify("v1.0.0", mainRef, "", w.lookups())
	wantRefusal(t, err, reasonNoGreen, "none of the newest")
	w.tip = nil
	_, err = verify("v1.0.0", mainRef, "", w.lookups())
	wantRefusal(t, err, reasonNoGreen, "none of the newest")
}

func TestVerifySkipsLookupsForInvalidRequests(t *testing.T) {
	l := lookups{tagExists: func() (bool, error) { t.Fatal("lookup must not run"); return false, nil }}
	for _, c := range [][3]string{{"bad", mainRef, ""}, {"v1.0.0", "refs/heads/x", ""}, {"v1.0.0", mainRef, "abc"}} {
		if _, err := verify(c[0], c[1], c[2], l); err == nil {
			t.Fatalf("invalid request %v accepted", c)
		}
	}
}

func TestVerifyRefusesWhenStateCannotBeRead(t *testing.T) {
	boom := errors.New("network down")
	for name, mutate := range map[string]func(*lookups){
		"tag":      func(l *lookups) { l.tagExists = func() (bool, error) { return false, boom } },
		"main":     func(l *lookups) { l.onMain = func(string) (bool, error) { return false, boom } },
		"tip":      func(l *lookups) { l.mainTip = func(int) ([]string, error) { return nil, boom } },
		"checks":   func(l *lookups) { l.checks = func(string) ([]checkRun, error) { return nil, boom } },
		"statuses": func(l *lookups) { l.statuses = func(string) ([]commitStatus, error) { return nil, boom } },
	} {
		for _, commit := range []string{"", sha1} {
			l := one([]checkRun{runOf(1, "completed", "success")}, nil).lookups()
			mutate(&l)
			_, err := verify("v1.0.0", mainRef, commit, l)
			if (commit == "") == (name == "main") && name != "tip" || commit != "" && name == "tip" { // a path never asks the other path's lookup
				continue
			}
			if r, ok := errors.AsType[*refusal](err); !errors.Is(err, boom) || !ok || r.reason != reasonUnreadable {
				t.Fatalf("%s lookup error with commit %q = %v", name, commit, err)
			}
		}
	}
}

func TestSignableNeedsKey(t *testing.T) {
	wantRefusal(t, signable(0), reasonNoKey, "no public key")
	if err := signable(1); err != nil {
		t.Fatal(err)
	}
}

// The signing key is an environment secret: only a job in the environment sees it, and it must be checked before the
// tag is created.
func TestTagJobChecksSigningKeyInEnvironment(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	_, job, ok := strings.Cut(string(data), "\n  tag:\n")
	if !ok {
		t.Fatal("release.yml has no job tag")
	}
	job, _, _ = strings.Cut(job, "\n\n  ")
	check := strings.Index(job, "HAS_SIGNING_KEY: ${{ secrets.RELEASE_SIGNING_KEY != '' }}")
	create := strings.Index(job, "git/refs")
	if !strings.Contains(job, "\n    environment: release\n") || check < 0 || create < 0 || check > create {
		t.Errorf("job tag must run in the environment release and check RELEASE_SIGNING_KEY before creating the tag:\n%s", job)
	}
}

// Every verify reason needs a step of the workflow named after it, or a refusal would not say why.
func TestWorkflowNamesEveryReason(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{reasonVersion, reasonRef, reasonTagExists, reasonUnreadable, reasonBadCommit, reasonNotOnMain,
		reasonNoCheck, reasonCheckRunning, reasonCheckFailed, reasonNoGreen, reasonNoKey} {
		if !strings.Contains(string(data), "steps.verify.outputs.reason == '"+reason+"'") {
			t.Errorf("release.yml has no step for reason %q", reason)
		}
	}
}
