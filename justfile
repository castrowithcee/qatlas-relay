# Test entry points; every recipe runs through scripts/test-run, which applies the host test budget.
set positional-arguments

run := "scripts/test-run"

# Formatting, vet and the Go tests; stops at the first failure. Optional package filter.
test-fast *args:
    @if [ $# -eq 0 ]; then set -- ./...; fi; {{run}} sh -ec 'f=$(gofmt -l .); [ -z "$f" ] || { echo "gofmt: $f" >&2; exit 1; }; go vet "$@"; go test -count=1 -failfast "$@"' sh "$@"

# Go tests of the given packages with the race detector.
test-race *args:
    @{{run}} go test -count=1 -race "$@"

# Formatting, vet, build and all Go tests. Optional test name filter.
test filter="":
    @{{run}} sh -ec 'f=$(gofmt -l .); [ -z "$f" ] || { echo "gofmt: $f" >&2; exit 1; }; go build ./...; go vet ./...; if [ -n "$1" ]; then go test -count=1 -run "$1" ./...; else go test -count=1 ./...; fi' sh "$1"

# The Go test functions that differ from a base commit, several times each; CI only. Optional number of runs.
test-repeat base count="5":
    @{{run}} scripts/test-repeat "$@"

# Lowers the frozen size list to the current values and drops resolved entries.
size-update:
    @{{run}} go test -count=1 -run '^TestSizeLimits$' . -update

# Rewrites the golden files of the terminal interface; review the diff like code.
snap-update:
    @{{run}} go test -count=1 -run '^TestGolden' ./internal/tui/ -update

# Scenario: the built qrelay with a server and clients on this machine, CI only. Optional section names.
test-e2e *sections:
    @env TEST_KIND=e2e {{run}} e2e/run.sh "$@"
