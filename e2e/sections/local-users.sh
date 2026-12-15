# local-users: the client of the system lets a user of the machine connect with a right that a manager assigned to them,
# and nobody else. Changes the system itself, so it runs only on a CI machine. Only Linux has the channel so far.
section_local_users() {
	if [ "$system" != linux ]; then return 0; fi
	system_only_ci local-users
	for user in relay-one relay-two; do sudo useradd --no-create-home "$user" || fail "no user $user"; done
	relay_start
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run client-b "$qrelay" share add echo "$service_addr" || fail "echo was not shared"
	wait_for 30 "the server to learn the name" server_services_are 'client-b echo'

	system_client_install "$qrelay"
	out=$(node_run server "$qrelay" --output json invite add Office) || fail "Office was not invited"
	token=$(printf '%s' "$out" | json_field shell | grep -o 'qrelay1\.[A-Za-z0-9_-]*')
	sudo "$system_qrelay" join "$token" --name office --mode system || fail "the client of the system did not join"
	wait_for 30 "the client of the system to connect" sudo "$system_qrelay" contact
	contact=$(sudo "$system_qrelay" --output json contact | json_field contact)
	out=$(node_run client-b "$qrelay" --output json right give echo "$contact") || fail "client-b gave no right"
	right=$(printf '%s' "$out" | json_field id)
	wait_for 30 "the right to arrive" local_user_reaches root

	local_user_refused relay-one 'needs the group qrelay-users and an assigned right'
	out=$(sudo "$system_qrelay" --output json right assign "$right" relay-one) || fail "the right was not assigned"
	[ "$(printf '%s' "$out" | json_field join_command)" = "sudo usermod -aG qrelay-users relay-one" ] || fail "the assignment said: $out"
	local_user_refused relay-one 'needs the group qrelay-users and an assigned right'
	# sudo reads the groups again, like a new sign-in.
	for user in relay-one relay-two; do sudo usermod -aG qrelay-users "$user"; done
	local_user_reaches relay-one || fail "relay-one does not reach the service"
	local_user_refused relay-two 'your user may not use'
	expect_fail sudo -u relay-one "$system_qrelay" right list
	expect_fail sudo -u relay-one "$system_qrelay" right assign "$right" relay-two
	out=$(sudo "$system_qrelay" --output json right assign "$right" relay-one) || fail "the right was not assigned again"
	[ -z "$(printf '%s' "$out" | json_field join_command)" ] || fail "a member of the group shall join it: $out"

	pid=$(service_pid qrelay)
	service_restart qrelay || fail "the client did not restart"
	wait_for 30 "the client to restart" service_renewed qrelay "$pid"
	wait_for 30 "relay-one to reach the service again" local_user_reaches relay-one

	sudo "$system_qrelay" right unassign "$right" relay-one || fail "the assignment was not taken back"
	local_user_refused relay-one 'your user may not use'
	local_user_reaches root || fail "root does not reach the service any more"

	sudo "$system_qrelay" service remove client --mode system || fail "the client service was not removed"
	for user in relay-one relay-two; do sudo userdel "$user"; done
	node_stop echo
	relay_stop
	system_remove
}

# local_user_reaches <user> reports whether the user gets an answer of the service, and leaves what was said in said.
local_user_reaches() {
	said=$(printf hello | sudo -u "$1" "$system_qrelay" connect echo client-b client-b 2>&1) || return 1
	[ "$said" = hello ]
}

local_user_refused() {
	if local_user_reaches "$1"; then fail "$1 reaches the service"; fi
	case $said in *"$2"*) ;; *) fail "the refusal of $1 said: $said" ;; esac
}
