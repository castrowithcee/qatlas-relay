#!/bin/sh
# Gets the last published release into a folder, for the sections that need it, because scenarios run offline: its
# program, and the stand-in built from its source. Usage: e2e/release-fetch.sh <folder>, then RELEASED=<folder> just test-e2e
set -eu
dir=$1
repository=https://github.com/castrowithcee/qatlas-relay
# The newest version tag is the last release.
tag=$(git -c versionsort.suffix=-rc ls-remote --tags --refs --sort=-v:refname "$repository.git" 'v*' |
	sed -n '1s|.*refs/tags/||p')
[ -n "$tag" ] || { echo "release-fetch: no release tag" >&2; exit 1; }
kind=tar.gz
if [ "$(go env GOOS)" = windows ]; then kind=zip; fi
mkdir -p "$dir"
curl -fsSL --retry 3 -o "$dir/archive.$kind" \
	"$repository/releases/download/$tag/qrelay_${tag}_$(go env GOOS)_$(go env GOARCH).$kind"
if [ "$kind" = zip ]; then
	# Git Bash has no unzip, and only the tar of Windows itself reads archives of this kind.
	"$(cygpath -S)/tar.exe" -xf "$(cygpath -m "$dir")/archive.$kind" -C "$(cygpath -m "$dir")" bin/qrelay.exe
else
	tar -xzf "$dir/archive.$kind" -C "$dir" bin/qrelay
fi
rm "$dir/archive.$kind"
git -c advice.detachedHead=false clone -q --depth 1 --branch "$tag" "$repository.git" "$dir/source"
(cd "$dir/source" && go build -o "../bin/standin$(go env GOEXE)" ./e2e/standin)
printf '%s\n' "$tag" >"$dir/tag"
echo "release-fetch: $tag"
