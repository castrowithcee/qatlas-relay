# ports: any program reaches a service of another machine over a local port of the client for the signed-in user, also
# after a restart of the client. Under Linux and macOS another user of the machine is turned away, and the service can
# be a Unix socket. Under Windows sharing a socket is refused.
section_ports() {
	relay_start
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run client-b "$qrelay" share add echo "$service_addr" || fail "echo was not shared"
	wait_for 30 "the server to learn the name" server_services_are 'client-b echo'
	expect_fail node_run client-a "$qrelay" port open echo client-b client-b
	# Without a right a check has no result.
	out=$(node_run client-a "$qrelay" --output json right check echo client-b client-b 2>/dev/null) && fail "a check without a right: $out"
	case $out in *'"state"'*) fail "a check without a right tells: $out" ;; esac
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
	ports_check

	node_run client-b "$qrelay" right revoke "$right" || fail "the right was not taken back"
	wait_for 30 "the port to lead nowhere" ports_silent
	node_run client-a "$qrelay" port close "${address##*:}" || fail "the port was not closed"
	if port_open "$address"; then fail "a closed port is open"; fi
	if [ "$system" = windows ]; then ports_refuses_socket; else ports_socket; fi
	node_stop echo
	relay_stop
}

# ports_check asks about echo over the share, the right and the port: while it runs, after it ended and while its machine
# is away.
ports_check() {
	number=${address##*:}
	check_says reachable client-b "$qrelay" share check echo
	check_says reachable client-b "$qrelay" share check
	check_says reachable client-a "$qrelay" right check echo client-b client-b
	check_says reachable client-a "$qrelay" port check "$number"

	node_stop echo
	check_says no-answer client-b "$qrelay" share check echo
	check_says no-answer client-a "$qrelay" right check echo client-b client-b
	check_says no-answer client-a "$qrelay" port check "$number"
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"

	node_stop client-b
	wait_for 30 "the server to miss client-b" check_is machine-offline client-a "$qrelay" port check "$number"
	check_says machine-offline client-a "$qrelay" right check echo client-b client-b
	relay_client client-b
	wait_for 30 "client-b to be reached again" check_is reachable client-a "$qrelay" port check "$number"
}

# check_is <state> <node> <program> <command...> runs a check, which must end in state and exit with 0 only if that is
# reachable. The result stays in out.
check_is() {
	check_want=$1 check_node=$2 check_program=$3
	shift 3
	if out=$(node_run "$check_node" "$check_program" --output json "$@" 2>/dev/null); then check_code=0; else check_code=$?; fi
	check_exit=1
	if [ "$check_want" = reachable ]; then check_exit=0; fi
	case $out in *"\"state\":\"$check_want\""*) ;; *) return 1 ;; esac
	[ "$check_code" = "$check_exit" ]
}

# check_says is check_is for a result that has to hold at once.
check_says() { check_is "$@" || fail "$* ended with $check_code: $out"; }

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

# ports_socket: client-b shares a Unix socket, client-a reaches it over a local port and with qrelay connect.
ports_socket() {
	# Short, because macOS takes about 104 characters for the path of a socket.
	sock_dir=$(mktemp -d /tmp/qrelay-sock.XXXXXX)
	node_start sock "$standin" echo "$sock_dir/s"
	node_start powerful "$standin" echo "$sock_dir/docker.sock"
	wait_for 30 "the socket" test -S "$sock_dir/s"
	wait_for 30 "the powerful socket" test -S "$sock_dir/docker.sock"
	expect_fail node_run client-b "$qrelay" share add sock "$sock_dir/none"
	expect_fail node_run client-b "$qrelay" share add sock "$sock_dir"
	expect_fail node_run client-b "$qrelay" share add powerful "$sock_dir/docker.sock"
	node_run client-b "$qrelay" share add powerful "$sock_dir/docker.sock" --yes || fail "the confirmed socket was not shared"
	node_run client-b "$qrelay" share add sock "$sock_dir/s" || fail "the socket was not shared"
	out=$(node_run client-b "$qrelay" --output json share list) || fail "qrelay share list exited non-zero"
	case $out in *"\"name\":\"sock\",\"target\":\"$sock_dir/s\""*) ;; *) fail "the list does not name the socket: $out" ;; esac

	node_run client-b "$qrelay" right give sock "$contact" || fail "client-b gave no right to the socket"
	wait_for 30 "the right to the socket to arrive" ports_open_sock
	address=$(printf '%s' "$out" | json_field address)
	ports_answers || fail "the socket does not answer over $address: $(ports_listed)"
	out=$(printf hello | node_run client-a "$qrelay" connect sock client-b client-b) || fail "qrelay connect did not reach the socket"
	[ "$out" = hello ] || fail "the socket answered: $out"
	node_run client-a "$qrelay" port close "${address##*:}" || fail "the port to the socket was not closed"
	node_stop sock
	node_stop powerful
	rm -rf "${sock_dir:?}"
}

# ports_open_sock opens a port to the shared socket and leaves the answer in out.
ports_open_sock() { out=$(node_run client-a "$qrelay" --output json port open sock client-b client-b); }

ports_refuses_socket() {
	out=$(node_run client-b "$qrelay" share add sock /run/echo.sock 2>&1) && fail "a socket was shared"
	case $out in *"cannot be shared under Windows"*) ;; *) fail "the refused socket said: $out" ;; esac
}

# talker_prepare puts the stand-in where every user of the machine can run it, in talker; talker_remove takes it away.
talker_prepare() {
	talker_dir=$(mktemp -d /tmp/qrelay-talker.XXXXXX)
	chmod 755 "$talker_dir"
	talker=$talker_dir/talker
	cp "$standin" "$talker"
	chmod 755 "$talker"
}
talker_remove() { rm -rf "${talker_dir:?}"; }
