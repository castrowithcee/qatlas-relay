# switch: the client of the signed-in user becomes a service of the system and comes back, and stays the same machine in
# the relay without a new invitation. Without administrator rights it goes on as before. It uses the real home of the
# account and changes the system, so it runs only on a CI machine.
section_switch() {
	system_only_ci switch
	user_client_prepare switch
	relay_setup
	relay_server
	mkdir -p "${own%/*}"
	cp "$d/v0.1.0$exe" "$own"
	join_invite Ada
	account_run "$own" join "$(grep -o 'qrelay1\.[A-Za-z0-9_-]*' "$d/command")" || fail "the client did not join"
	wait_for 30 "the client to connect" user_client_is '"connection":"connected"' '"person":"Ada"'
	account_run "$own" share add web 8080 || fail "web was not shared"
	wait_for 30 "the server to learn the share" user_client_shares web

	expect_fail account_run "$own" service switch system
	if [ "$system" != windows ]; then
		mkdir -p "$d/no-rights"
		printf '#!/bin/sh\nexit 1\n' >"$d/no-rights/sudo"
		chmod +x "$d/no-rights/sudo"
		out=$(account_run env "PATH=$d/no-rights:$PATH" "$own" service switch system --yes 2>&1) && fail "a switch without administrator rights succeeded"
		case $out in *"administrator rights"*) ;; *) fail "the refused switch said: $out" ;; esac
		wait_for 30 "the client to go on after the refused switch" user_client_is '"service":"running","start":"'"$user_start"'"' '"connection":"connected"'
		[ ! -e "$system_qrelay" ] || fail "the refused switch changed the system"
	fi

	account_run "$own" service switch system --yes || {
		service_show qrelay || :
		fail "the client did not become a service of the system"
	}
	service_status running
	if user_client_entry; then fail "the client of the user still starts at sign-in"; fi
	[ ! -e "$account_HOME/.qatlas/relay/client/state.db" ] || fail "the key stayed in the home"
	admin test -f "$(system_state qrelay)/state.db" || fail "the service has no state"
	wait_for 30 "the service to connect" switch_online
	user_client_shares web || fail "the share did not move along"
	if [ "$system" = linux ]; then
		[ "$(sudo stat -c %U /var/lib/qrelay/state.db)" = qrelay ] || fail "the state does not belong to the service"
	fi

	account_run "$own" service switch user --yes || fail "the service did not become the client of the user"
	wait_for 30 "the client of the user to connect" user_client_is '"service":"running","start":"'"$user_start"'"' '"connection":"connected"' '"person":"Ada"'
	if admin test -e "$(system_state qrelay)/state.db"; then fail "the key stayed with the removed service"; fi
	case $user_client in *'"mode":"system"'*) fail "the service is still there: $user_client" ;; esac
	if updater_exists; then fail "the job for updates is left"; fi
	out=$(account_run "$own" share list) || fail "the shares cannot be read"
	case $out in *web*) ;; *) fail "the share did not come back: $out" ;; esac
	switch_online || fail "the relay knows another machine: $out"

	account_run "$own" service remove client || fail "the client was not removed"
	touch "$d/shop.end"
	rm -rf "${own:?}" "${account_HOME:?}/.qatlas/relay"
	system_remove
}

# switch_online reports whether Ada has exactly one machine and it is connected, in out.
switch_online() {
	out=$(node_run server "$qrelay" --output json member list) || return 1
	[ "$(printf '%s' "$out" | grep -o '"person":' | grep -c .)" = 1 ] || return 1
	case $out in *'"online":true'*) ;; *) return 1 ;; esac
}
