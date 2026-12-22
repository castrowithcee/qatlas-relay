# ports: any program reaches a service of another machine over a local port of the client for the signed-in user, also
# after a restart of the client. Under Linux and macOS another user of the machine is turned away.
section_ports() {
	relay_start
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run client-b "$qrelay" share add echo "$service_addr" || fail "echo was not shared"
	wait_for 30 "the server to learn the name" server_services_are 'client-b echo'
	expect_fail node_run client-a "$qrelay" port open echo client-b client-b
	contact=$(node_run client-a "$qrelay" --output json contact | json_field contact)
	out=$(node_run client-b "$qrelay" --output json right give echo "$contact") || fail "client-b gave no right"
	right=$(printf '%s' "$out" | json_field id)

	wait_for 30 "the right to arrive" ports_open_echo
	address=$(printf '%s' "$out" | json_field address)
	case $address in 127.0.0.1:*) ;; *) fail "the port is not on the loopback: $out" ;; esac
	ports_answers || fail "the service does not answer over $address: $(ports_listed)"
	ports_live
	if [ "$system" != windows ]; then
		talker_prepare
		out=$(sudo -H -u nobody "$talker" talk "$address" hello 2>&1) && fail "another user gets through: $out"
		talker_remove
		out=$(node_run client-a "$qrelay" --output json port list) || fail "the ports are not listed"
		case $out in *'"refused":1'*'"other-user"'*nobody*) ;; *) fail "the refusal does not show: $out" ;; esac
	fi

	node_stop client-a
	if port_open "$address"; then fail "the port is open without the client"; fi
	relay_client client-a
	(wait_for 30 "the port to lead to the service again" ports_answers) || fail "the ports: $(ports_listed)"

	node_run client-b "$qrelay" right revoke "$right" || fail "the right was not taken back"
	wait_for 30 "the port to lead nowhere" ports_silent
	node_run client-a "$qrelay" port close "${address##*:}" || fail "the port was not closed"
	if port_open "$address"; then fail "a closed port is open"; fi
	node_stop echo
	relay_stop
}

# ports_live holds a connection to echo open: the server tells who takes part and how much passed, and nothing of it
# afterwards. A limit of one connection turns a second one away in the meantime. The writer gives up on its own, so a
# failed run leaves nothing behind.
ports_live() {
	live=$work/live
	mkdir -p "$live"
	{
		printf 'first\n'
		ports_live_await "$live/more"
		head -c 65536 /dev/zero
		ports_live_await "$live/end"
	} | node_run client-a "$qrelay" connect echo client-b client-b >"$live/out" &
	live_pid=$!
	wait_for 30 "the server to show the connection" ports_live_shown
	ports_live_limited
	before=$(ports_live_sent)
	: >"$live/more"
	wait_for 30 "the amount of the connection to grow" ports_live_grew "$before"
	: >"$live/end"
	wait "$live_pid" || fail "the held connection failed"
	wait_for 30 "the ended connection to leave" ports_live_gone
}

ports_live_limited() {
	node_run server "$qrelay" member limit client-a --connections 1 || fail "the limit was not set"
	out=$(node_run client-a "$qrelay" connect echo client-b client-b </dev/null 2>&1) && fail "a second connection gets past the limit: $out"
	case $out in *'limit of connections'*) ;; *) fail "the refusal does not name the limit: $out" ;; esac
	node_run server "$qrelay" member limit client-a --connections default || fail "the limit was not lifted"
}

ports_live_await() {
	live_left=600
	until [ -f "$1" ] || [ "$live_left" = 0 ]; do
		sleep 0.1
		live_left=$((live_left - 1))
	done
}

ports_live_rows() { node_run server "$qrelay" --output json server connections; }
ports_live_shown() {
	case $(ports_live_rows) in
	*'"type":"connection","person":"client-a",'*'"service":"echo","to_person":"client-b",'*'"sent_bytes":'*) ;;
	*) return 1 ;;
	esac
}
ports_live_sent() { ports_live_rows | sed -n 's/.*"sent_bytes":\([0-9]*\).*/\1/p'; }
ports_live_grew() { [ "$(ports_live_sent)" -ge $(($1 + 65536)) ]; }
ports_live_gone() {
	live_rows=$(ports_live_rows) || return 1
	case $live_rows in *'"type":"connection"'*) return 1 ;; esac
}

# ports_open_echo opens a port to echo and leaves the answer in out.
ports_open_echo() { out=$(node_run client-a "$qrelay" --output json port open echo client-b client-b); }

ports_answers() { [ "$("$standin" talk "$address" hello)" = hello ]; }
ports_silent() { ! ports_answers; }

# ports_listed prints the ports of client-a with the last refusal of each.
ports_listed() { node_run client-a "$qrelay" --output json port list 2>&1 || true; }

# talker_prepare puts the stand-in where every user of the machine can run it, in talker; talker_remove takes it away.
talker_prepare() {
	talker_dir=$(mktemp -d /tmp/qrelay-talker.XXXXXX)
	chmod 755 "$talker_dir"
	talker=$talker_dir/talker
	cp "$standin" "$talker"
	chmod 755 "$talker"
}
talker_remove() { rm -rf "${talker_dir:?}"; }
