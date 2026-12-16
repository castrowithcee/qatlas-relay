#!/bin/sh
# Reads changed paths on stdin and prints the sections of every rule in e2e/paths.txt that matches one of them.
# With --changed it prints the sections whose own file is among the paths instead.
set -eu
here=$(dirname "$0")
files=$(cat)
if [ "${1:-}" = --changed ]; then
	printf '%s\n' "$files" | sed -n 's|^e2e/sections/\([a-z0-9-]*\)\.sh$|\1|p' | while read -r s; do
		# A removed section has nothing left to run.
		if [ -f "$here/sections/$s.sh" ]; then echo "$s"; fi
	done | xargs
	exit
fi
out=
while read -r re sections; do
	case $re in '' | '#'*) continue ;; esac
	if printf '%s\n' "$files" | grep -qE "$re"; then out="$out $sections"; fi
done <"$here/paths.txt"
printf '%s\n' "$out" | xargs
