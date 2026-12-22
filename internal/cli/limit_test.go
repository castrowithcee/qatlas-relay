package cli

import (
	"strings"
	"testing"
)

// testLimits sets the limits of the relay that testGroups left, with Ada and Bob in it.
func testLimits(t *testing.T, says func(string, ...string)) {
	says("(default)", "member", "limit")
	says("speed 2.0 MiB/s, connections 3", "member", "limit", "--speed", "2MiB", "--connections", "3")
	says("For Bob now: speed none, connections 3", "member", "limit", "Bob", "--speed", "none")
	says("no member has the name", "member", "limit", "Eve")
	says("is not a limit", "member", "limit", "--speed", "fast")

	got := object(t, "member", "limit", "Bob", "--connections", "1")
	if got["person"] != "Bob" || got["speed"] != 0.0 || got["connections"] != 1.0 || got["own_speed"] != 0.0 || got["own_connections"] != 1.0 {
		t.Fatalf("got %v", got)
	}
	_, out, _ := run(t, "--output", "json", "member", "limit")
	if !strings.Contains(out, `"speed":2097152`) || !strings.Contains(out, `"own_speed":null`) {
		t.Fatalf("got %s", out)
	}
	_, out, _ = run(t, "member", "list")
	if !strings.Contains(out, "2.0 MiB/s") {
		t.Fatalf("got %s", out)
	}
	says("For Bob now: speed 2.0 MiB/s, connections 3", "member", "limit", "Bob", "--speed", "default", "--connections", "default")
	says("speed none, connections none", "member", "limit", "--speed", "none", "--connections", "none")
}
