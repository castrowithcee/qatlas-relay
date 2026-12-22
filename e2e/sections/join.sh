# join: the command of an invitation installs qrelay and joins, works once, and needs no download where qrelay is
# there. Another machine of a person waits until the person confirms it.
section_join() {
	releases_prepare "$work/join"
	release_build v0.1.0
	relay_setup
	relay_server

	join_invite Ada
	join_paste client-a || fail "the command of the invitation failed: $(cat "$d/join.log")"
	installed=$(node_home client-a)/.local/bin/qrelay
	if [ -n "$exe" ]; then installed=$(node_home client-a)/localappdata/Programs/qrelay/bin/qrelay.exe; fi
	[ "$("$installed" version)" = "qrelay v0.1.0" ] || fail "the command did not install qrelay at $installed"
	relay_client client-a
	wait_for 30 "client-a to connect" client_is client-a connected '"person":"Ada"'

	# The same invitation again lets nobody in, but leaves qrelay installed.
	join_paste client-b && fail "an invitation worked twice"
	case $(cat "$d/join.log") in *"does not accept this invitation"*) ;; *) fail "the used invitation said: $(cat "$d/join.log")" ;; esac
	join_members_are 'Ada false'
	join_invite Bob
	join_paste client-b http://127.0.0.1:1 || fail "the command failed where qrelay is there: $(cat "$d/join.log")"
	relay_client client-b
	wait_for 30 "client-b to connect" client_is client-b connected '"person":"Bob"'

	out=$(node_run server "$qrelay" --output json invite add Eve) || fail "Eve was not invited"
	token=$(printf '%s' "$out" | json_field shell | grep -o 'qrelay1\.[A-Za-z0-9_-]*')
	id=$(printf '%s' "$out" | json_field id | tr -d '\r')
	node_run server "$qrelay" invite remove "$id" || fail "the invitation was not withdrawn"
	expect_fail node_run client-c "$qrelay" join "$token"

	join_invite Ada --another-machine
	token=$(grep -o 'qrelay1\.[A-Za-z0-9_-]*' "$d/command")
	out=$(node_run client-c "$qrelay" --output json join "$token" --name phone) || fail "client-c did not join"
	code=$(printf '%s' "$out" | json_field code | tr -d '\r')
	relay_client client-c
	wait_for 30 "client-c to wait" client_is client-c connected '"unconfirmed":true'
	wait_for 30 "client-a to learn of client-c" client_is client-a connected '"waiting_machines":1'
	expect_fail node_run client-c "$qrelay" machine confirm "$code"
	expect_fail node_run client-b "$qrelay" machine confirm "$code"
	join_members_are 'Ada false Ada true Bob false'
	node_run client-a "$qrelay" machine confirm "$code" || fail "client-a did not confirm client-c"
	wait_for 30 "client-c to be confirmed" client_is client-c connected '"unconfirmed":false'
	join_members_are 'Ada false Ada false Bob false'
	join_requests
	relay_stop
}

# join_requests: an invitation carries a request for the operator, Ada. It is there after the join, opens nothing until
# the new person confirms it and then leads to the service. A withdrawn invitation leaves no request.
join_requests() {
	node_run server "$qrelay" member operator Ada || fail "Ada is not the operator"
	out=$(node_run server "$qrelay" --output json invite add Gus --ask withdrawn) || fail "Gus was not invited"
	id=$(printf '%s' "$out" | json_field id | tr -d '\r')
	node_run server "$qrelay" invite remove "$id" || fail "the invitation was not withdrawn"

	out=$(node_run server "$qrelay" --output json invite add Finn --ask echo --reason 'to "try" it; now') || fail "Finn was not invited"
	token=$(printf '%s' "$out" | json_field shell | grep -o 'qrelay1\.[A-Za-z0-9_-]*')
	relay_client client-d
	wait_for 30 "client-d to run" client_is client-d 'not set up'
	out=$(node_run client-d "$qrelay" --output json join "$token" --name desk) || fail "client-d did not join"
	case $out in *'"service":"echo"'*) ;; *) fail "the join does not name the request: $out" ;; esac
	out=$(node_run client-d "$qrelay" --output json request list) || fail "the requests are not listed"
	first=${out#\[} # json_field reads one object
	id=$(printf '%s' "$first" | json_field id | tr -d '\r')
	code=$(printf '%s' "$first" | json_field for_code | tr -d '\r')
	access_is client-d "$id" received open || fail "the request does not wait: $out"
	case $(node_run client-d "$qrelay" share list) in *"shares nothing"*) ;; *) fail "the join shared a service" ;; esac
	out=$(node_run client-a "$qrelay" --output json request list) || fail "client-a cannot list the requests"
	case $out in *withdrawn\"*) fail "a withdrawn invitation left a request: $out" ;; esac

	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"
	node_run client-d "$qrelay" request confirm "$id" --service echo --target "$service_addr" --for-code "$code" --yes ||
		fail "client-d could not confirm"
	wait_for 30 "client-a to reach the service" join_reaches
	node_stop client-d
	node_stop echo
}

# join_reaches sends a line to the service of Finn over the right that the confirmed request gave.
join_reaches() {
	[ "$(printf 'through' | node_run client-a "$qrelay" connect echo Finn desk | tr -d '\r')" = through ]
}

# join_invite <person> [option] writes the command for this system, as the server shows it, to the file command.
join_invite() {
	join_shell=shell
	if [ -n "$exe" ]; then join_shell=powershell; fi
	out=$(node_run server "$qrelay" --output json invite add "$@") || fail "$1 was not invited"
	printf '%s' "$out" | json_field "$join_shell" >"$d/command"
}

# join_paste <node> [address] runs the command as the person on the node does, or as the real user for the node account. Only the address of the releases is
# another one: that of the fake release server, or the given one.
join_paste() {
	(
		# The file userpath stands in for the PATH of the user in the registry.
		export JOIN_FILE="$d/command" JOIN_SHOP="${2:-}" QRELAY_INSTALL_USER_PATH_FILE="$d/userpath"
		if [ -n "$exe" ]; then
			cat >"$d/paste.ps1" <<'EOF'
$ErrorActionPreference = 'Stop'
$shop = $env:QRELAY_INSTALL_BASE_URL
if ($env:JOIN_SHOP) { $shop = $env:JOIN_SHOP }
Invoke-Expression (Get-Content -Raw $env:JOIN_FILE).Replace('https://github.com/castrowithcee/qatlas-relay/releases', $shop)
exit $LASTEXITCODE
EOF
			set -- "$1" powershell -NoProfile -ExecutionPolicy Bypass -File "$d/paste.ps1"
		else
			cat >"$d/paste.sh" <<'EOF'
eval "$(sed "s|https://github.com/castrowithcee/qatlas-relay/releases|${JOIN_SHOP:-$QRELAY_INSTALL_BASE_URL}|" "$JOIN_FILE")"
EOF
			set -- "$1" sh "$d/paste.sh"
		fi
		node=$1
		shift
		run_as="node_run $node"
		if [ "$node" = account ]; then run_as=account_run; fi
		$run_as "$fakerelease" serve "$d/keys" "v0.1.0=$d/v0.1.0$exe" -- "$@"
	) >"$d/join.log" 2>&1
}

# join_members_are <text> checks the persons of the server and whether each of their machines waits.
join_members_are() {
	out=$(node_run server "$qrelay" --output json member list) || fail "the members cannot be read"
	out=$(printf '%s' "$out" | grep -oE '"(person|waiting)":("[^"]*"|true|false)' | sed 's/.*://; s/"//g' | tr -d '\r' | tr '\n' ' ')
	[ "${out% }" = "$1" ] || fail "the members are: $out"
}
