# leave: the operator removes a member and another one leaves. Both keys stay outside, the rights are gone, and a client
# that left keeps neither its relay nor its key.
section_leave() {
	relay_start
	node_run client-b "$qrelay" share add ssh 22 || fail "ssh was not shared"
	out=$(node_run client-a "$qrelay" --output json contact) || fail "client-a has no contact text"
	node_run client-b "$qrelay" right give ssh "$(printf '%s' "$out" | json_field contact | tr -d '\r')" >/dev/null || fail "client-b gave no right"

	expect_fail node_run server "$qrelay" member remove client-a
	node_run server "$qrelay" member remove client-a --yes || fail "client-a was not removed"
	wait_for 30 "client-a to learn of it" client_is client-a removed
	wait_for 30 "client-b to lose the right" leave_no_rights client-b
	node_stop client-a
	relay_client client-a
	wait_for 30 "client-a to be refused" client_is client-a waiting '"problem":"not-admitted"'

	key=$(relay_join client-b)
	out=$(node_run client-b "$qrelay" leave --mode user --yes) || fail "client-b did not leave"
	case $out in *"left the relay"*) ;; *) fail "leaving said: $out" ;; esac
	client_is client-b "not set up" || fail "client-b still has a relay: $client_status"
	case $(node_run client-b "$qrelay" share list) in *"shares nothing"*) ;; *) fail "client-b still shares something" ;; esac
	case $(node_run server "$qrelay" member list) in *"no members yet"*) ;; *) fail "the relay still has members" ;; esac
	node_stop client-b
	[ "$(relay_join client-b)" != "$key" ] || fail "client-b kept its key"
	relay_stop
}

leave_no_rights() {
	case $(node_run "$1" "$qrelay" right list) in *"gave no right and has none"*) ;; *) return 1 ;; esac
}
