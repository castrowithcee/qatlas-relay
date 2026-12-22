#!/bin/sh
# Downloads the program of the last published release into a folder, for the sections that need it: scenarios run
# offline. Usage: e2e/release-fetch.sh <folder>, then RELEASED=<folder> just test-e2e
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
	unzip -q -o "$dir/archive.$kind" bin/qrelay.exe -d "$dir"
else
	tar -xzf "$dir/archive.$kind" -C "$dir" bin/qrelay
fi
rm "$dir/archive.$kind"
printf '%s\n' "$tag" >"$dir/tag"
echo "release-fetch: $tag"
