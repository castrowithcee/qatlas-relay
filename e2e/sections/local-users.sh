# local-users: the client of the system lets a user of the machine connect with a right that a manager assigned to them,
# and nobody else. Changes the system itself, so it runs only on a CI machine.
section_local_users() {
	system_only_ci local-users
	user_add relay-one relay-two
	relay_start
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run client-b "$qrelay" share add echo "$service_addr" || fail "echo was not shared"
	wait_for 30 "the server to learn the name" server_services_are 'client-b echo'

	system_client_install "$qrelay"
	out=$(node_run server "$qrelay" --output json invite add Office) || fail "Office was not invited"
	token=$(printf '%s' "$out" | json_field shell | grep -o 'qrelay1\.[A-Za-z0-9_-]*')
	admin "$system_qrelay" join "$token" --name office --mode system || fail "the client of the system did not join"
	wait_for 30 "the client of the system to connect" admin "$system_qrelay" contact
	contact=$(admin "$system_qrelay" --output json contact | json_field contact)
	# Under Windows client-b manages the client of the system as well.
	out=$(node_run client-b "$qrelay" --output json right give echo "$contact" --mode user) || fail "client-b gave no right"
	right=$(printf '%s' "$out" | json_field id)
	wait_for 30 "the right to arrive" local_user_reaches admin

	local_user_refused relay-one 'needs the group qrelay-users and an assigned right'
	out=$(admin "$system_qrelay" --output json right assign "$right" relay-one) || fail "the right was not assigned"
	join=$(printf '%s' "$out" | json_field join_command)
	case $join in *qrelay-users*relay-one* | *relay-one*qrelay-users*) ;; *) fail "the assignment said: $out" ;; esac
	local_user_refused relay-one 'needs the group qrelay-users and an assigned right'
	user_join "$join" || fail "relay-one did not join the group"
	user_join "$(printf '%s' "$join" | sed 's/relay-one/relay-two/')" || fail "relay-two did not join the group"
	wait_for 30 "relay-one to reach the service" local_user_reaches relay-one
	local_user_refused relay-two 'your user may not use'
	expect_fail user_run relay-one "$system_qrelay" right list
	expect_fail user_run relay-one "$system_qrelay" right assign "$right" relay-two
	out=$(admin "$system_qrelay" --output json right assign "$right" relay-one) || fail "the right was not assigned again"
	[ -z "$(printf '%s' "$out" | json_field join_command)" ] || fail "a member of the group shall join it: $out"

	pid=$(service_pid qrelay)
	service_restart qrelay || fail "the client did not restart"
	wait_for 30 "the client to restart" service_renewed qrelay "$pid"
	wait_for 30 "relay-one to reach the service again" local_user_reaches relay-one

	local_ports_open
	admin "$system_qrelay" right unassign "$right" relay-one || fail "the assignment was not taken back"
	local_user_refused relay-one 'your user may not use'
	local_ports_end
	local_user_reaches admin || fail "an administrator does not reach the service any more"

	admin "$system_qrelay" service remove client --mode system || fail "the client service was not removed"
	user_remove relay-one relay-two
	node_stop echo
	relay_stop
	system_remove
}

# local_user_reaches <user> reports whether the user, or admin for an administrator, gets an answer of the service, and
# leaves what was said in said.
local_user_reaches() {
	set -- "$1" "$system_qrelay" connect echo client-b client-b
	case $1 in admin) ;; *) set -- user_run "$@" ;; esac
	said=$(printf hello | "$@" 2>&1) || return 1
	[ "$said" = hello ]
}

local_user_refused() {
	if local_user_reaches "$1"; then fail "$1 reaches the service"; fi
	case $said in *"$2"*) ;; *) fail "the refusal of $1 said: $said" ;; esac
}

# local_ports_open checks who gets in over the ports of the service: who opened one, and who has the right. Under Windows
# the service opens none.
local_ports_open() {
	if [ "$system" = windows ]; then
		out=$(admin "$system_qrelay" port open echo client-b client-b 2>&1) && fail "the service opened a port"
		case $out in *"signed-in user"*) ;; *) fail "the refused port said: $out" ;; esac
		return
	fi
	talker_prepare
	address=$(user_run relay-one "$system_qrelay" --output json port open echo client-b client-b | json_field address)
	local_port_answers relay-one || fail "relay-one does not get in over their own port: $out"
	local_port_refuses relay-two
	local_port_refuses root
	expect_fail user_run relay-two "$system_qrelay" port close "${address##*:}"
	out=$(user_run relay-one "$system_qrelay" --output json port list) || fail "relay-one does not see the port"
	case $out in *'"refused":2'*'"other-user"'*) ;; *) fail "the refusals do not show: $out" ;; esac

	pid=$(service_pid qrelay)
	service_restart qrelay || fail "the client did not restart"
	wait_for 30 "the client to restart" service_renewed qrelay "$pid"
	wait_for 30 "relay-one to get in again" local_port_answers relay-one
	user_port=$address

	address=$(admin "$system_qrelay" --output json port open echo client-b client-b | json_field address)
	local_port_answers root || fail "a manager does not get in over their own port: $out"
	local_port_refuses relay-two
	admin "$system_qrelay" port close "${address##*:}" || fail "the port was not closed"
}

# local_ports_end checks that a port ends with the right of its user.
local_ports_end() {
	if [ "$system" = windows ]; then return 0; fi
	address=$user_port
	local_port_refuses relay-one
	user_run relay-one "$system_qrelay" port close "${address##*:}" || fail "relay-one may not close their own port"
	talker_remove
}

local_port_answers() {
	out=$(user_run "$1" "$talker" talk "$address" hello 2>&1) || return 1
	[ "$out" = hello ]
}
local_port_refuses() {
	if local_port_answers "$1"; then fail "$1 gets in over $address"; fi
}
