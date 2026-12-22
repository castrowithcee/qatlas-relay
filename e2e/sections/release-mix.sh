# release-mix: a client of this build and one of the last published release reach a service of each other, whichever of
# the two releases runs the server.
section_release_mix() {
	release_find
	built=$qrelay built_standin=$standin
	mix_run "$built" "$built_standin"
	mix_run "$released" "$released_standin"
	mix_as "$built" "$built_standin"
}

# mix_as makes the helpers use a program and its stand-in. A state is only prepared by the release that runs on it.
mix_as() { qrelay=$1 standin=$2; }

# mix_run <program> <stand-in> runs the server with them, client-a with this build and client-b with the release.
mix_run() {
	mix_as "$1" "$2"
	relay_setup
	mix_as "$built" "$built_standin"
	a=$(relay_join client-a)
	mix_as "$released" "$released_standin"
	b=$(relay_join client-b)
	mix_as "$1" "$2"
	relay_admit client-a "$a"
	relay_admit client-b "$b"
	relay_server

	mix_as "$built" "$built_standin"
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	mix_client client-a
	contact_a=$contact
	mix_as "$released" "$released_standin"
	mix_client client-b
	node_run client-b "$released" right give echo "$contact_a" || fail "the released client gave no right"
	node_run client-a "$built" right give echo "$contact" || fail "client-a gave no right"
	wait_for 30 "client-a to reach the released client" mix_reaches client-a "$built" client-b
	wait_for 30 "the released client to reach client-a" mix_reaches client-b "$released" client-a
	mix_check "$1"
	node_stop echo
	relay_stop
}

# mix_check <server program> checks echo of the released client. A release that knows no checks leaves them to an update,
# of the server if it runs that one, else of the client of the service.
mix_check() {
	if "$released" port --help | grep -q '^  check '; then
		check_says reachable client-a "$built" right check echo client-b client-b
		return
	fi
	mix_update=peer
	if [ "$1" != "$built" ]; then mix_update=server; fi
	check_says not-checkable client-a "$built" right check echo client-b client-b
	case $out in *"\"update\":\"$mix_update\""*) ;; *) fail "the check does not name the $mix_update: $out" ;; esac
}

# mix_client starts a client that shares echo and leaves its contact text in contact.
mix_client() {
	relay_client "$1"
	wait_for 30 "$1 to connect" client_is "$1" connected
	node_run "$1" "$qrelay" share add echo "$service_addr" || fail "$1 did not share echo"
	contact=$(node_run "$1" "$qrelay" --output json contact | json_field contact | tr -d '\r')
}

# mix_reaches <client> <its program> <other> talks to echo on the other client.
mix_reaches() { [ "$(printf hello | node_run "$1" "$2" connect echo "$3" "$3" | tr -d '\r')" = hello ]; }
