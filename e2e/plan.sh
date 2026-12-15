#!/bin/sh
# Reads changed paths on stdin and prints the sections of every rule in e2e/paths.txt that matches one of them.
set -eu
files=$(cat)
out=
while read -r re sections; do
	case $re in '' | '#'*) continue ;; esac
	if printf '%s\n' "$files" | grep -qE "$re"; then out="$out $sections"; fi
done <"$(dirname "$0")/paths.txt"
printf '%s\n' "$out" | xargs
