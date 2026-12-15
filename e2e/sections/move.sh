# move: a server is exported while it runs, another server process goes on with it, and the clients come back on their
# own. Another home stands in for the new machine, and the same address for the change of the domain.
section_move() {
	relay_start
	export_file=$work/relay.export
	rm -rf "${work:?}/nodes/moved" "$export_file"
	password='a long password for the move'
	node_run server "$qrelay" group add Family client-a client-b --visible >/dev/null || fail "no group was made"
	members=$(node_run server "$qrelay" --output json member list | move_names) || fail "the members cannot be read"
	printf '%s\n' "$password" | node_run server "$qrelay" server export "$export_file" --password-stdin || fail "the server was not exported"
	if grep -q client-a "$export_file"; then fail "the export can be read"; fi
	client_is client-a connected || fail "the export cut client-a off: $client_status"
	node_stop server
	for client in client-a client-b; do wait_for 30 "$client to notice" client_is "$client" waiting; done

	node_run moved "$standin" listen "$relay_addr" || fail "the new server got no address"
	if printf 'another long password\n' | node_run moved "$qrelay" server import "$export_file" --mode user --password-stdin; then
		fail "a wrong password opened the export"
	fi
	[ -z "$(find "$work/nodes/moved" -name state.db)" ] || fail "a wrong password left a server"
	printf '%s\n' "$password" | node_run moved "$qrelay" server import "$export_file" --mode user --password-stdin || fail "the server was not imported"
	[ "$(node_run moved "$standin" server-key)" = "$relay_key" ] || fail "the new server has another key"

	node_start moved "$qrelay" service run server --mode user
	wait_for 30 "the new server on $relay_addr" port_open "$relay_addr"
	for client in client-a client-b; do wait_for 120 "$client to come to the new server" client_is "$client" connected; done
	[ "$(node_run moved "$qrelay" --output json member list | move_names)" = "$members" ] || fail "the new server has other members"
	out=$(node_run moved "$qrelay" --output json group list) || fail "the groups cannot be read"
	case $out in *'"people":["client-a","client-b"]'*) ;; *) fail "the new server has other groups: $out" ;; esac
	node_stop moved
	relay_stop
}

# move_names prints the codes of the members and machines from a list of members.
move_names() { grep -oE '"(person|person_code|machine_code)":"[^"]*"' | tr -d '\r'; }
