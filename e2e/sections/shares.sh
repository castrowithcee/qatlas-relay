# shares: a client shares services of its machine, the server learns their names and nothing else, and both keep them
# over a restart.
section_shares() {
	relay_start
	out=$(node_run client-a "$qrelay" share list) || fail "qrelay share list exited non-zero"
	case $out in *"shares nothing"*) ;; *) fail "a new client shares something: $out" ;; esac

	node_run client-a "$qrelay" share add ssh 22 || fail "ssh was not shared"
	node_run client-a "$qrelay" share add web 127.0.0.1:8080 || fail "web was not shared"
	expect_fail node_run client-a "$qrelay" share add ssh 23
	expect_fail node_run client-a "$qrelay" share add other 192.0.2.1:22
	wait_for 30 "the server to learn the names" server_services_are 'client-a ssh client-a web'

	node_run client-a "$qrelay" share change ssh 2222 || fail "ssh was not changed"
	node_run client-a "$qrelay" share remove web || fail "web was not removed"
	wait_for 30 "the server to forget web" server_services_are 'client-a ssh'

	node_stop client-a
	relay_client client-a
	wait_for 30 "client-a to come back" client_is client-a connected
	out=$(node_run client-a "$qrelay" --output json share list) || fail "qrelay share list exited non-zero"
	case $out in *'"name":"ssh","target":"localhost:2222"'*) ;; *) fail "the shared service is lost: $out" ;; esac
	server_services_are 'client-a ssh' || fail "the server knows other services: $server_services"
	relay_stop
}

# server_services_are <text> reports whether the server knows exactly these machines and names, in server_services.
server_services_are() {
	server_services=$(node_run server "$standin" services | tr -d '\r' | tr '\n' ' ') || return 1
	[ "${server_services% }" = "$1" ]
}
