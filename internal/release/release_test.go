package release

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestTrustedKeysMatchAllowedSigners keeps the keys in the program and the keys the release workflow signs against
// the same.
func TestTrustedKeysMatchAllowedSigners(t *testing.T) {
	raw, err := os.ReadFile("../../.github/release-allowed-signers")
	if err != nil {
		t.Fatal(err)
	}
	var signers, want []string
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			signers = append(signers, line)
		}
	}
	for _, key := range trustedKeyLines {
		want = append(want, Namespace+" "+key)
	}
	if !slices.Equal(signers, want) {
		t.Fatalf("allowed signers %q, want %q", signers, want)
	}
	if n := len(TrustedKeys()); n != len(want) {
		t.Fatalf("got %d keys, want %d", n, len(want))
	}
}

func TestAPIIgnoresEnvironmentInReleaseBuild(t *testing.T) {
	t.Setenv(APIEnv, "http://127.0.0.1:1/repos/a/b")
	if got := API(); got != DefaultAPI {
		t.Fatalf("release build took %q from the environment", got)
	}
	testKeyLines = "x"
	t.Cleanup(func() { testKeyLines = "" })
	if got := API(); !strings.HasPrefix(got, "http://127.0.0.1:1") {
		t.Fatalf("test build ignored the environment: %q", got)
	}
}
