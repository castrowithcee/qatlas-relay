#!/bin/sh
# Scenario: runs the built qrelay in sections.
# Usage: e2e/run.sh [section...]   named sections plus the ones they need; none named runs every section.
# Runs with an isolated home and on loopback only. Intended to run in CI via `just test-e2e`.
set -eu
# No program waits for input that never ends.
exec </dev/null

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)

# shellcheck source=lib.sh
. "$here/lib.sh"
# shellcheck source=sections.sh
. "$here/sections.sh"

# Resolve the selection before building, so a wrong name stops early.
selected=$(sections_select "$@") || exit 1

work=$(mktemp -d "${TMPDIR:-/tmp}/qrelay-e2e.XXXXXX")
trap 'nodes_stop; rm -rf "$work"' EXIT
trap 'exit 130' INT TERM
# Windows programs need a path they understand.
case $(uname -s) in MINGW* | MSYS* | CYGWIN*) work=$(cygpath -m "$work") ;; esac

mkdir -p "$work/bin"
exe=$(go env GOEXE)
qrelay=$work/bin/qrelay$exe
standin=$work/bin/standin$exe
(cd "$root" && go build -o "$qrelay" . && go build -o "$standin" ./e2e/standin)

# Isolated home: nothing of the real one is read or written. Set after the build, which needs the real Go caches;
# sections that build again keep using them.
export GOMODCACHE=$(go env GOMODCACHE) GOCACHE=$(go env GOCACHE)
home=$work/home
account_save
home_use "$home"

for name in $selected; do
	printf 'e2e: section %s\n' "$name"
	"section_$(printf '%s' "$name" | tr - _)"
	nodes_stop
done
printf 'e2e: ok (%s)\n' "$selected"
