# access: a client asks another one for a right to a service; the owner shares the service in the step that confirms
# the request, and declines a second one.
section_access() {
	relay_start
	owner_key=$(relay_join client-b)
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run server "$qrelay" group add team client-a >/dev/null || fail "no group"
	node_run server "$qrelay" group put team client-b >/dev/null || fail "client-b is not in the group"
	node_run server "$qrelay" group visible team on >/dev/null || fail "the group stays hidden"
	wait_for 30 "client-a to see client-b" access_sees client-a client-b

	out=$(node_run client-a "$qrelay" --output json request ask client-b echo --reason "to try it") || fail "client-a could not ask"
	id=$(printf '%s' "$out" | json_field id | tr -d '\r')
	code=$(printf '%s' "$out" | json_field for_code | tr -d '\r')
	wait_for 30 "the request to reach client-b" access_is client-b "$id" received open
	out=$(node_run client-b "$qrelay" --output json status) || fail "qrelay status exited non-zero"
	case $out in *'"waiting_requests":1'*) ;; *) fail "the status does not count the request: $out" ;; esac

	# Without the explicit answer nothing is shared or given.
	expect_fail node_run client-b "$qrelay" request confirm "$id" --service echo --target "$service_addr"
	case $(node_run client-b "$qrelay" share list) in *"shares nothing"*) ;; *) fail "an unconfirmed request shared a service" ;; esac
	node_run client-b "$qrelay" request confirm "$id" --service echo --target "$service_addr" --for-code "$code" --yes ||
		fail "client-b could not confirm"
	wait_for 30 "client-a to learn the answer" access_is client-a "$id" made fulfilled

	out=$(node_run client-a "$qrelay" --output json request ask client-b other) || fail "client-a could not ask again"
	declined=$(printf '%s' "$out" | json_field id | tr -d '\r')
	wait_for 30 "the second request to reach client-b" access_is client-b "$declined" received open
	node_run client-b "$qrelay" request decline "$declined" || fail "client-b could not decline"
	wait_for 30 "client-a to learn the refusal" access_is client-a "$declined" made declined

	# The stand-in takes the place of client-a, because one machine has one connection.
	node_stop client-a
	out=$(node_run client-a "$standin" reach "$owner_key" echo "through the request") || fail "client-a does not reach the service"
	[ "$(printf '%s' "$out" | tr -d '\r')" = "through the request" ] || fail "the service answered: $out"
	relay_refuses "$owner_key" other
	node_stop echo
	relay_stop
}

# access_sees <client> <person> reports whether the client can choose the person.
access_sees() {
	case $(node_run "$1" "$qrelay" --output json right people) in *"\"person\":\"$2\""*) ;; *) return 1 ;; esac
}

# access_is <client> <id> <direction> <state> reports whether the client lists the request like this.
access_is() {
	case $(node_run "$1" "$qrelay" --output json request list) in
	*"\"id\":\"$2\",\"direction\":\"$3\",\"state\":\"$4\""*) ;;
	*) return 1 ;;
	esac
}
