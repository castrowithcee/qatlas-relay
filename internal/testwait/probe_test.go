package testwait

import "testing"

var probeRuns int

func TestProbeFailsEverySecondRun(t *testing.T) {
	if probeRuns++; probeRuns%2 == 0 {
		t.Fatal("probe: every second run fails")
	}
}
