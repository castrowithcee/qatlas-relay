# harness: the helpers start a server and two clients with separate state on loopback and end them again, and the plan
# of a pull request names the sections whose own file changed.
section_harness() {
	[ "$system" != windows ] || fail "probe: red on Windows only"
	planned=$(printf '%s\n' main.go e2e/lib.sh e2e/sections/harness.sh e2e/sections/removed.sh e2e/sections/ssh.sh |
		"$root/e2e/plan.sh" --changed)
	[ "$planned" = "harness ssh" ] || fail "the plan of the changed sections is \"$planned\""
	planned=$(echo main.go | "$root/e2e/plan.sh" --changed)
	[ -z "$planned" ] || fail "without a changed section the plan is \"$planned\""

	relay_start
	for node in server client-a client-b; do
		node_alive "$node" || fail "$node does not run"
	done
	a=$(relay_join client-a)
	b=$(relay_join client-b)
	[ "$a" != "$b" ] || fail "both clients share the key $a"

	relay_stop
	for node in server client-a client-b; do
		if node_alive "$node"; then fail "$node still runs"; fi
	done
	if port_open "$relay_addr"; then fail "the server still listens on $relay_addr"; fi
	[ "$(relay_join client-a)" = "$a" ] || fail "client-a lost its key"
	[ -z "$(ls -A "$home")" ] || fail "the nodes wrote into the shared home: $(ls -A "$home")"
}
