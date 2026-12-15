# relay: a service on one client can be reached from another one through the server, but only with a right.
section_relay() {
	relay_start
	owner_key=$(relay_join client-b)
	other_key=$(relay_join client-a)
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run client-b "$qrelay" share add echo "$service_addr" || fail "echo was not shared"
	wait_for 30 "the server to learn the name" server_services_are 'client-b echo'

	out=$(node_run client-a "$qrelay" --output json contact) || fail "client-a has no contact text"
	contact=$(printf '%s' "$out" | json_field contact | tr -d '\r')
	# The stand-in takes the place of client-a, because one machine has one connection.
	node_stop client-a
	relay_refuses "$owner_key" echo

	out=$(node_run client-b "$qrelay" --output json right give echo "$contact") || fail "client-b gave no right"
	right=$(printf '%s' "$out" | json_field id | tr -d '\r')
	out=$(node_run client-a "$standin" reach "$owner_key" echo "through the relay") || fail "client-a does not reach the service"
	[ "$(printf '%s' "$out" | tr -d '\r')" = "through the relay" ] || fail "the service answered: $out"
	relay_refuses "$owner_key" other
	relay_refuses "$other_key" echo

	node_run client-b "$qrelay" right revoke "$right" || fail "the right was not taken back"
	wait_for 30 "the server to learn that the right ended" relay_has_no_rights
	relay_refuses "$owner_key" echo
	node_stop echo
	relay_stop
}

# relay_refuses <key> <service> checks that client-a gets no way to the service of the machine with the key.
relay_refuses() {
	out=$(node_run client-a "$standin" reach "$1" "$2" x 2>&1) && fail "client-a reaches $2 without a right"
	case $out in *"no right to such a service"*) ;; *) fail "the refusal said: $out" ;; esac
}

relay_has_no_rights() {
	case $(node_run server "$qrelay" member rights) in *"No member has a right"*) ;; *) return 1 ;; esac
}
