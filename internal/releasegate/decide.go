// Command releasegate gates release tags. "verify" runs in the release workflow and refuses unless the commit is on
// main, carries a green final-check, and the version is valid and untagged. Without a given commit it picks the newest
// commit of main with a green final-check.
package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	releaseRef = "refs/heads/main"
	// finalCheck names the check run or commit status that reports the final check of a commit.
	finalCheck = "final-check"
	// maxCandidates bounds how far back from the tip of main the default looks for a green commit.
	maxCandidates = 50
)

var (
	// A release is vX.Y.Z, a release candidate vX.Y.Z-rc.N; the release workflow publishes a candidate as a prerelease.
	versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$`)
	commitPattern  = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

type checkRun struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

type commitStatus struct {
	ID          int64  `json:"id"`
	Context     string `json:"context"`
	State       string `json:"state"`
	Description string `json:"description"`
}

// Reasons of a refusal. The workflow names a failing step after each, because step names can be read where the
// text of an annotation cannot.
const (
	reasonVersion      = "version"
	reasonRef          = "ref"
	reasonTagExists    = "tag-exists"
	reasonUnreadable   = "unreadable"
	reasonBadCommit    = "bad-commit"
	reasonNotOnMain    = "not-on-main"
	reasonNoCheck      = "no-final-check"
	reasonCheckRunning = "final-check-running"
	reasonCheckFailed  = "final-check-failed"
	reasonNoGreen      = "no-green-commit"
	reasonNoKey        = "no-release-key"
	reasonNoSecret     = "no-signing-secret"
)

// refusal says why a tag must not be set: reason is one of the constants above.
type refusal struct {
	reason, msg string
	err         error
}

func (r *refusal) Error() string { return r.msg }
func (r *refusal) Unwrap() error { return r.err }

func refuse(reason, format string, args ...any) *refusal {
	err := fmt.Errorf(format, args...)
	return &refusal{reason: reason, msg: err.Error(), err: errors.Unwrap(err)}
}

// lookups are the reads of verify; a test replaces them with canned answers.
type lookups struct {
	tagExists func() (bool, error)
	onMain    func(commit string) (bool, error)
	mainTip   func(limit int) ([]string, error) // newest first
	checks    func(commit string) ([]checkRun, error)
	statuses  func(commit string) ([]commitStatus, error)
}

// signable refuses a release that could not be signed. It runs before the tag is set, because a tag cannot be taken
// back when the signing job fails afterwards.
func signable(trustedKeys int, hasSecret bool) error {
	if trustedKeys == 0 {
		return refuse(reasonNoKey, "no public key is trusted yet: add it to internal/release and .github/release-allowed-signers")
	}
	if !hasSecret {
		return refuse(reasonNoSecret, "the repository secret RELEASE_SIGNING_KEY is not set")
	}
	return nil
}

// verify returns the commit that may be tagged with version, else a *refusal. An empty commit means the newest commit
// of main with a green final-check. The lookups run only after the cheap checks pass.
func verify(version, ref, commit string, l lookups) (string, error) {
	if !versionPattern.MatchString(version) {
		return "", refuse(reasonVersion, "version %q is not a valid vX.Y.Z or vX.Y.Z-rc.N number", version)
	}
	if ref != releaseRef {
		return "", refuse(reasonRef, "the workflow started on %q, tags are set only on %s", ref, releaseRef)
	}
	commit = strings.ToLower(commit)
	if commit != "" && !commitPattern.MatchString(commit) {
		return "", refuse(reasonBadCommit, "commit %q is not a full 40-digit SHA", commit)
	}
	exists, err := l.tagExists()
	if err != nil {
		return "", refuse(reasonUnreadable, "cannot determine whether tag %s exists: %w", version, err)
	}
	if exists {
		return "", refuse(reasonTagExists, "tag %s already exists", version)
	}
	if commit != "" {
		return verifyGiven(commit, l)
	}
	return newestGreen(l)
}

func verifyGiven(commit string, l lookups) (string, error) {
	on, err := l.onMain(commit)
	if err != nil {
		return "", refuse(reasonUnreadable, "cannot determine whether %s is on main: %w", commit, err)
	}
	if !on {
		return "", refuse(reasonNotOnMain, "commit %s is not on main", commit)
	}
	if err := judge(commit, l); err != nil {
		return "", err
	}
	return commit, nil
}

func newestGreen(l lookups) (string, error) {
	tip, err := l.mainTip(maxCandidates)
	if err != nil {
		return "", refuse(reasonUnreadable, "cannot read the commits of main: %w", err)
	}
	for _, c := range tip {
		err := judge(c, l)
		if err == nil {
			return c, nil
		}
		if r, ok := errors.AsType[*refusal](err); ok && r.reason == reasonUnreadable {
			return "", err
		}
	}
	return "", refuse(reasonNoGreen, "none of the newest %d commits of main has a green %s", maxCandidates, finalCheck)
}

// judge accepts a commit whose newest final-check run and newest final-check status, as far as present, are green,
// and at least one is present. Only the newest per kind counts, so a rerun can replace a red result.
func judge(commit string, l lookups) error {
	runs, err := l.checks(commit)
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the checks of %s: %w", commit, err)
	}
	statuses, err := l.statuses(commit)
	if err != nil {
		return refuse(reasonUnreadable, "cannot read the statuses of %s: %w", commit, err)
	}
	run, status := newestRun(runs), newestStatus(statuses)
	if run == nil && status == nil {
		return refuse(reasonNoCheck, "commit %s has no %s check run or status", commit, finalCheck)
	}
	if run != nil {
		if err := judgeRun(commit, run); err != nil {
			return err
		}
	}
	if status != nil {
		return judgeStatus(commit, status)
	}
	return nil
}

func judgeRun(commit string, run *checkRun) error {
	switch {
	case run.Status != "completed":
		return refuse(reasonCheckRunning, "the %s check run of %s is still %s", finalCheck, commit, run.Status)
	case run.Conclusion != "success":
		return refuse(reasonCheckFailed, "the %s check run of %s ended with %s", finalCheck, commit, run.Conclusion)
	}
	return nil
}

func judgeStatus(commit string, status *commitStatus) error {
	switch {
	case status.State == "pending":
		return refuse(reasonCheckRunning, "the %s status of %s is still pending", finalCheck, commit)
	case status.State != "success":
		return refuse(reasonCheckFailed, "the %s status of %s is %s", finalCheck, commit, status.State)
	}
	return nil
}

func newestRun(runs []checkRun) *checkRun {
	var newest *checkRun
	for i, r := range runs {
		if r.Name == finalCheck && (newest == nil || r.ID > newest.ID) {
			newest = &runs[i]
		}
	}
	return newest
}

func newestStatus(statuses []commitStatus) *commitStatus {
	var newest *commitStatus
	for i, s := range statuses {
		if s.Context == finalCheck && (newest == nil || s.ID > newest.ID) {
			newest = &statuses[i]
		}
	}
	return newest
}
