# connect: clients log in with their key, an unknown key stays outside until it is admitted, and clients come back
# after the server was away.
section_connect() {
	relay_setup
	a=$(relay_join client-a)
	b=$(relay_join client-b)
	relay_admit client-a "$a"

	# The client starts before its server.
	relay_client client-a
	wait_for 30 "client-a to miss its server" client_is client-a waiting '"problem":"unreachable"'
	relay_server
	wait_for 30 "client-a to connect" client_is client-a connected
	out=$(node_run client-a "$qrelay" status) || fail "qrelay status exited non-zero"
	case $out in *"The client is connected to "*"http://$relay_addr."*) ;; *) fail "the status does not tell the connection: $out" ;; esac

	relay_client client-b
	wait_for 30 "client-b to be refused" client_is client-b waiting '"problem":"not-admitted"'
	client_is client-a connected || fail "client-a lost its connection: $client_status"
	node_stop client-b
	relay_admit client-b "$b"
	relay_client client-b
	wait_for 30 "client-b to connect" client_is client-b connected

	node_stop server
	for client in client-a client-b; do wait_for 30 "$client to notice" client_is "$client" waiting; done
	relay_server
	for client in client-a client-b; do wait_for 120 "$client to come back" client_is "$client" connected; done
	relay_stop
}
