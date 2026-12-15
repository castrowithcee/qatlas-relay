# harness: the helpers start a server and two clients with separate state on loopback and end them again.
section_harness() {
	relay_start
	for node in client-a client-b; do
		wait_for 30 "$node to connect" node_run "$node" "$standin" state
	done
	for node in server client-a client-b; do
		node_alive "$node" || fail "$node does not run"
	done
	a=$(node_run client-a "$standin" state)
	b=$(node_run client-b "$standin" state)
	[ "$a" != "$b" ] || fail "both clients share the state $a"

	relay_stop
	for node in server client-a client-b; do
		if node_alive "$node"; then fail "$node still runs"; fi
	done
	if port_open "$relay_addr"; then fail "the server still listens on $relay_addr"; fi
	[ "$(node_run client-a "$standin" state)" = "$a" ] || fail "client-a lost its state"
	[ -z "$(ls -A "$home")" ] || fail "the nodes wrote into the shared home: $(ls -A "$home")"
}
