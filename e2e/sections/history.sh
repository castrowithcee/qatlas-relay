# history: the server keeps a history of connections only once it is switched on, tells the clients so, and deletes it
# on demand.
section_history() {
	relay_start
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run client-b "$qrelay" share add echo "$service_addr" || fail "echo was not shared"
	wait_for 30 "the server to learn the name" server_services_are 'client-b echo'
	contact=$(node_run client-a "$qrelay" --output json contact | json_field contact | tr -d '\r')
	node_run client-b "$qrelay" right give echo "$contact" >/dev/null || fail "client-b gave no right"

	history_client_says client-a false "$qrelay" || fail "a new server keeps a history: $history_status"
	node_run server "$qrelay" server history on --yes >/dev/null || fail "the history was not switched on"
	wait_for 30 "client-a to learn of the history" history_client_says client-a true "$qrelay"
	wait_for 30 "the connection to echo" history_connects client-a "$qrelay" client-b client-b
	wait_for 30 "the ended connection in the history" history_holds client-a client-b
	node_run server "$qrelay" server history delete --yes >/dev/null || fail "the history was not deleted"
	history_empty || fail "entries stay after the deletion: $history_rows"
	node_run server "$qrelay" server history off >/dev/null || fail "the history was not switched off"
	wait_for 30 "the note to leave client-a" history_client_says client-a false "$qrelay"
	node_stop echo
	relay_stop
}

# history_client_says <node> <true|false> <program> reports whether the status of a client tells of a history.
history_client_says() {
	history_status=$(node_run "$1" "$3" --output json status) || return 1
	case $history_status in *'"history":'"$2"*) ;; *) return 1 ;; esac
}

# history_connects <node> <program> <person> <machine> sends a line to echo and expects it back.
history_connects() {
	history_answer=$(printf 'hello\n' | node_run "$1" "$2" connect echo "$3" "$4") || return 1
	[ "$history_answer" = hello ]
}

history_read() { history_rows=$(node_run "${1:-server}" "$qrelay" --output json server history | tr -d '\r'); }

history_empty() {
	history_read "${1:-server}" || return 1
	case $history_rows in *'"service"'*) return 1 ;; esac
}

# history_holds <person> <to person> [server node] looks for the ended connection to echo.
history_holds() {
	history_read "${3:-server}" || return 1
	case $history_rows in *'"person":"'"$1"'",'*'"to_person":"'"$2"'",'*'"service":"echo",'*) ;; *) return 1 ;; esac
}
