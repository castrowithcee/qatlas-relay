# history-release: a server of the last published release starts without a history after its update, and a client of that
# release goes on unchanged, also once the history is on.
section_history_release() {
	release_find
	built=$qrelay built_standin=$standin
	# The server and client-a start with the release, client-b with this build.
	history_as "$released" "$released_standin"
	relay_setup
	a=$(relay_join client-a)
	history_as "$built" "$built_standin"
	b=$(relay_join client-b)
	history_as "$released" "$released_standin"
	relay_admit client-a "$a"
	relay_admit client-b "$b"
	relay_server
	relay_client client-a
	wait_for 30 "the released client to connect" client_is client-a connected

	history_as "$built" "$built_standin"
	node_stop server
	relay_server
	status=$(node_run server "$qrelay" --output json status) || fail "the updated server has no status"
	case $status in *'"history":false'*) ;; *) fail "the update switched the history on: $status" ;; esac
	relay_client client-b
	wait_for 30 "client-b to connect" client_is client-b connected
	wait_for 120 "the released client to come back" history_released_up

	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run client-b "$qrelay" share add echo "$service_addr" || fail "echo was not shared"
	contact=$(node_run client-a "$released" --output json contact | json_field contact | tr -d '\r')
	node_run client-b "$qrelay" right give echo "$contact" >/dev/null || fail "client-b gave no right"
	wait_for 30 "the released client to reach echo" history_connects client-a "$released" client-b client-b
	history_empty || fail "a history that is off stored something: $history_rows"

	node_run server "$qrelay" server history on --yes >/dev/null || fail "the history was not switched on"
	wait_for 30 "client-b to learn of the history" history_client_says client-b true "$qrelay"
	history_released_up || fail "the released client lost its connection: $history_status"
	history_connects client-a "$released" client-b client-b || fail "the released client reaches echo no more"
	wait_for 30 "the connection of the released client in the history" history_holds client-a client-b
	node_stop echo
	relay_stop
}

# history_as makes the helpers use a program and its stand-in. A state is only prepared by the release that runs on it.
history_as() { qrelay=$1 standin=$2; }

history_released_up() {
	history_status=$(node_run client-a "$released" --output json status) || return 1
	case $history_status in *'"connection":"connected"'*) ;; *) return 1 ;; esac
}
