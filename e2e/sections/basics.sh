# basics: the program starts, prints its version and help, and leaves the isolated home untouched.
section_basics() {
	out=$("$qrelay" version) || fail "qrelay version exited non-zero"
	case $out in "qrelay "?*) ;; *) fail "unexpected version output: $out" ;; esac
	out=$("$qrelay" --output json version) || fail "qrelay --output json version exited non-zero"
	case $out in *'"version":'*) ;; *) fail "unexpected version JSON: $out" ;; esac
	out=$("$qrelay" help) || fail "qrelay help exited non-zero"
	case $out in *Usage:*) ;; *) fail "help has no usage text" ;; esac
	expect_fail "$qrelay" no-such-command
	[ -z "$(ls -A "$home")" ] || fail "version and help wrote into the home: $(ls -A "$home")"
}
