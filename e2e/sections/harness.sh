# harness: the helpers start a server and two clients with separate state on loopback and end them again.
section_harness() {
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
