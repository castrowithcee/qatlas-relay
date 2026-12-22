# user-client: the documented command installs qrelay and starts the client for the signed-in user, without
# administrator rights. The client joins by an invitation, is managed over its channel, starts again after an update by
# hand and after one of its own, and goes away again. Under Linux it also starts at boot. It uses the real home of the account, because the system starts the
# client there, so it runs only on a CI machine.
section_user_client() {
	user_client_prepare user-client
	relay_setup
	relay_server

	# The sentence of the help that a person copies.
	line='curl '
	if [ "$system" = windows ]; then line='& { '; fi
	sed -n "s/^  \\($line.*service install client.*\\)\$/\\1/p" "$root/internal/helptopics/helptopics.go" >"$d/command"
	[ "$(grep -c . "$d/command")" = 1 ] || fail "the help does not name one command: $(cat "$d/command")"
	join_paste account || fail "the documented command failed: $(cat "$d/join.log")"
	user_client_is '"service":"running","start":"'"$user_start"'","manage":true' '"connection":"not set up"' || fail "the client does not run: $user_client"
	user_client_entry || fail "the client does not start at sign-in"
	join_paste account || fail "the documented command cannot be repeated: $(cat "$d/join.log")"
	if [ "$system" = linux ]; then user_client_boot; fi

	join_invite Ada
	join_paste account || fail "the command of the invitation failed: $(cat "$d/join.log")"
	wait_for 30 "the client to connect" user_client_is '"connection":"connected"' '"person":"Ada"'
	account_run "$own" share add web 8080 || fail "the running client took no share"
	wait_for 30 "the server to learn the share" user_client_shares web

	account_run "$own" update --yes || fail "the update failed"
	program_is "$own" v0.1.1 || fail "the update did not install v0.1.1"
	# The client answers only the program it runs itself.
	wait_for 60 "the client to restart after the update" user_client_is '"manage":true' '"connection":"connected"'

	account_run "$own" update --version v0.1.0 --yes || fail "the older release was not installed"
	program_is "$own" v0.1.0 || fail "the older release is not in place"
	account_run "$own" update auto on || fail "the updates were not switched on"
	account_run "$own" service install client || fail "the running client was not renewed"
	wait_for 60 "the client to update itself" program_is "$own" v0.1.1
	wait_for 60 "the client to go on as the new release" user_client_is '"manage":true' '"connection":"connected"'

	removed=$(account_run "$own" service remove client) || fail "the client was not removed"
	lingering_stays "$removed"
	user_client_is '"service":"stopped","start":"manual"' || fail "the removed client is still there: $user_client"
	if user_client_entry; then fail "the client still starts at sign-in"; fi
	expect_fail account_run "$own" service remove client

	# The machine is still the same one in the relay.
	account_run "$own" service install client || fail "the client was not set up again"
	wait_for 30 "the client to come back" user_client_is '"connection":"connected"' '"person":"Ada"'
	# Leaving takes the client away with its state.
	removed=$(account_run "$own" leave --yes) || fail "the machine did not leave the relay"
	lingering_stays "$removed"
	if user_client_entry; then fail "the client starts at sign-in after it left"; fi
	[ ! -e "$account_HOME/.qatlas/relay/client" ] || fail "the state stays after the machine left"
	case $(node_run server "$qrelay" member list) in *"no members yet"*) ;; *) fail "the relay still has the member" ;; esac

	touch "$d/shop.end"
	rm -rf "${own:?}" "${account_HOME:?}/.qatlas/relay"
}

# user_client_boot turns lingering off, then on again with the option of the installation. A login session holds the
# systemd of the user meanwhile, which would end without both.
user_client_boot() {
	sudo systemd-run --quiet --unit=qrelay-e2e-session --property=PAMName=login --uid="$(id -un)" sleep 600 ||
		fail "no login session could be held"
	wait_for 30 "the login session" user_has_session
	sudo loginctl disable-linger "$(id -un)"
	user_lingers no || fail "lingering is still on"
	systemctl --user show-environment >/dev/null || fail "the systemd of the user ended with lingering"
	wait_for 30 "the start at sign-in" user_client_is '"service":"running","start":"sign-in"'

	expect_fail account_run "$own" service install client --at-boot </dev/null
	user_lingers no || fail "lingering was enabled without a confirmation"
	# A system that refuses answers with success and the command for an administrator, which must not pass here.
	booted=$(account_run "$own" --output json service install client --at-boot --yes </dev/null) ||
		fail "the client was not set up to start at boot"
	case $booted in *'"start":"boot"'*) ;; *) fail "the client does not start at boot: $booted" ;; esac
	user_lingers yes || fail "lingering is not enabled"
	wait_for 30 "the start at boot" user_client_is '"service":"running","start":"boot"'
	sudo systemctl stop qrelay-e2e-session.service
}

user_has_session() { [ -n "$(loginctl show-user "$(id -u)" --property=Sessions --value)" ]; }

# user_lingers <yes|no> reports whether lingering is in that state.
user_lingers() { [ "$(loginctl show-user "$(id -u)" --property=Linger --value)" = "$1" ]; }

# lingering_stays <output> checks that taking the client away left lingering on and said how to end it.
lingering_stays() {
	[ "$system" = linux ] || return 0
	user_lingers yes || fail "lingering was switched off"
	case $1 in *"loginctl disable-linger $(id -u)"*) ;; *) fail "the command to end lingering is missing: $1" ;; esac
}

# user_client_prepare <section> makes the releases, whose addresses the client gets as well, and names the program in own.
user_client_prepare() {
	[ "${CI:-}" = true ] || fail "the section $1 changes the account and runs only in CI"
	own=$account_HOME/.local/bin/qrelay
	if [ "$system" = windows ]; then own=$(cygpath -m "$account_LOCALAPPDATA")/Programs/qrelay/bin/qrelay.exe; fi
	for path in "$own" "$account_HOME/.qatlas/relay"; do
		[ ! -e "$path" ] || fail "$path exists already"
	done
	releases_prepare "$work/$1"
	release_build v0.1.0
	release_build v0.1.1
	node_start shop "$fakerelease" serve "$d/keys" "v0.1.1=$d/v0.1.1$exe" "v0.1.0=$d/v0.1.0$exe" -- \
		sh -c 'printf "%s" "$QRELAY_RELEASE_API" >"$0.new"; mv "$0.new" "$0"; until [ -e "$0.end" ]; do sleep 1; done' "$d/shop"
	wait_for 30 "the releases" test -f "$d/shop"
	export QRELAY_RELEASE_API="$(cat "$d/shop")"
	# Where the user lingers, the status says that the client starts at boot.
	user_start=sign-in
	case $system in
	linux)
		user_start=boot
		# Nobody is signed in on a CI machine.
		sudo loginctl enable-linger "$(id -un)"
		export XDG_RUNTIME_DIR="/run/user/$(id -u)"
		wait_for 30 "the systemd of the user" systemctl --user show-environment
		systemctl --user set-environment "QRELAY_RELEASE_API=$QRELAY_RELEASE_API"
		;;
	macos) launchctl setenv QRELAY_RELEASE_API "$QRELAY_RELEASE_API" ;;
	esac
	# The client updates itself only where the section wants it.
	mkdir -p "$account_HOME/.qatlas/relay/update"
	touch "$account_HOME/.qatlas/relay/update/off"
}

# user_client_is <text...> reports whether the status names all texts, in user_client.
user_client_is() {
	user_client=$(account_run "$own" --output json status) || return 1
	for user_client_text in "$@"; do
		case $user_client in *"$user_client_text"*) ;; *) return 1 ;; esac
	done
}

# user_client_entry reports whether the system starts the client at sign-in.
user_client_entry() {
	case $system in
	linux) systemctl --user is-enabled --quiet qrelay.service ;;
	macos) [ -f "$account_HOME/Library/LaunchAgents/qrelay.plist" ] ;;
	windows) reg.exe query 'HKCU\Software\Microsoft\Windows\CurrentVersion\Run' //v qrelay >/dev/null 2>&1 ;;
	esac
}

# user_client_shares <name> reports whether the server knows a share of the client.
user_client_shares() {
	case $(node_run server "$standin" services) in *" $1"*) ;; *) return 1 ;; esac
}
