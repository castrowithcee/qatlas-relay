package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/castrowithcee/qatlas-relay/internal/release"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		// Newlines would end the annotation early.
		fmt.Printf("::error::%s\n", strings.NewReplacer("\r", " ", "\n", " ").Replace(err.Error()))
		reason := reasonUnreadable
		if r, ok := errors.AsType[*refusal](err); ok {
			reason = r.reason
		}
		if werr := writeOutput("reason", reason); werr != nil {
			fmt.Printf("::error::%s\n", werr)
		}
		os.Exit(1)
	}
}

// writeOutput appends key=value to the file named by GITHUB_OUTPUT, if there is one.
func writeOutput(key, value string) error {
	out := os.Getenv("GITHUB_OUTPUT")
	if out == "" {
		return nil
	}
	f, err := os.OpenFile(out, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "%s=%s\n", key, value); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run(args []string) error {
	if len(args) != 1 || args[0] != "verify" {
		return errors.New("usage: releasegate verify")
	}
	return runVerify(strings.TrimRight(envOr("GITHUB_API_URL", "https://api.github.com"), "/"))
}

func runVerify(base string) error {
	version, ref, commit := os.Getenv("VERSION"), os.Getenv("GITHUB_REF"), strings.TrimSpace(os.Getenv("COMMIT"))
	repo, token := os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_TOKEN")
	if repo == "" || token == "" {
		return errors.New("GITHUB_REPOSITORY and GITHUB_TOKEN must be set")
	}
	// A dry run signs with a throwaway key of its own.
	if os.Getenv("DRY_RUN") != "true" {
		if err := signable(len(release.TrustedKeys()), os.Getenv("HAS_SIGNING_KEY") == "true"); err != nil {
			return err
		}
	}
	api := newClient(base, repo, token)
	sha, err := verify(version, ref, commit, lookups{
		tagExists: func() (bool, error) { return api.tagExists(version) },
		onMain:    api.onMain,
		mainTip:   api.mainTip,
		checks:    api.checkRuns,
		statuses:  api.statuses,
	})
	if err != nil {
		return err
	}
	fmt.Printf("%s may be tagged on %s: the final check succeeded\n", version, sha)
	if err := writeOutput("commit", sha); err != nil {
		return err
	}
	return writeOutput("version", version)
}
