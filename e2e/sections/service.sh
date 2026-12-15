# service: the roles run as services of the system under their own accounts, survive a crash and a restart, keep
# their state to themselves, and go away again. Only administrators and the group of the client manage it. Under Linux
# also: they cannot leave their state folder. Changes the system itself, so it runs only on a CI machine.
section_service() {
	system_only_ci service
	if [ "$system" = linux ]; then service_linux; else service_client; fi
	system_remove
}

service_linux() {
	sudo install -m 0755 "$qrelay" "$system_qrelay"
	expect_fail "$system_qrelay" service install client --mode system
	sudo "$system_qrelay" service install client --mode system || fail "the client service was not set up"
	service_check qrelay client
	service_keeps_client
	service_check_channel
	service_check_updater

	expect_fail sudo "$system_qrelay" service install server
	sudo "$system_qrelay" service install server --yes || fail "the server service was not set up"
	service_check qrelay-server server
	sudo "$system_qrelay" member list || fail "root may not manage the server"
	out=$(sudo -u nobody "$system_qrelay" member list 2>&1) && fail "nobody manages the server"
	case $out in *"members of the group qrelay-server"*) ;; *) fail "the refusal of nobody said: $out" ;; esac
	out=$(sudo "$system_qrelay" invite add Ada 2>&1) && fail "a server without a domain invites"
	case $out in *"server setup"*) ;; *) fail "the refused invitation said: $out" ;; esac

	for role in client server; do
		sudo "$system_qrelay" service remove "$role" --mode system || fail "the $role service was not removed"
		expect_fail sudo "$system_qrelay" service remove "$role" --mode system
		if [ "$role" = client ]; then updater_exists || fail "the job for updates went before the last service"; fi
	done
	if updater_exists; then fail "the job for updates is left"; fi
	for name in qrelay qrelay-server; do
		if systemctl is-active --quiet "$name"; then fail "$name still runs"; fi
		[ ! -e "/usr/local/lib/systemd/system/$name.service" ] || fail "the unit of $name is left"
		sudo test -f "/var/lib/$name/state.db" || fail "the state of $name is gone"
	done
	out=$(sudo "$system_qrelay" --output json status)
	case $out in *'"service":"not installed"'*) ;; *) fail "the removed services are missing in the status: $out" ;; esac
}

# service_client checks the client under macOS and Windows, where no server runs.
service_client() {
	if [ "$system" = macos ]; then expect_fail "$qrelay" service install client --mode system; fi
	out=$(admin "$qrelay" service install server --yes 2>&1) && fail "a server was set up"
	case $out in *"only under Linux"*) ;; *) fail "the refused server said: $out" ;; esac
	[ ! -e "$system_qrelay" ] || fail "a refused setup installed the program"

	system_client_install "$qrelay"
	service_status running
	service_keeps_client
	pid=$(service_pid qrelay)
	state=$(system_state qrelay)
	if [ "$system" = macos ]; then
		[ "$(ps -o user= -p "$pid" | tr -d ' ')" = _qrelay ] || fail "the client runs as another user"
		[ "$(stat -f '%Su %Lp' "$state")" = "_qrelay 750" ] || fail "others can read the state"
		expect_fail ls "$state"
	else
		out=$(sc.exe qc qrelay) || fail "the service has no definition"
		case $out in *'NT SERVICE\qrelay'*) ;; *) fail "the client runs as another user: $out" ;; esac
		out=$(icacls.exe "$state") || fail "the state has no access list"
		case $out in *Users:* | *Everyone:*) fail "others can read the state: $out" ;; esac
	fi

	service_check_managers

	service_crash "$pid" || fail "the process $pid of the client did not end"
	wait_for 60 "the client to come back after a crash" service_renewed qrelay "$pid"
	pid=$(service_pid qrelay)
	service_restart qrelay || fail "the client did not restart"
	wait_for 30 "the client to restart" service_renewed qrelay "$pid"
	service_status running

	service_check_updater

	# The installed program renews its own service, whether it runs or not.
	pid=$(service_pid qrelay)
	admin "$system_qrelay" service install client --mode system || fail "the running service was not renewed"
	service_renewed qrelay "$pid" || fail "the client kept its process over a renewal"
	service_stop qrelay || fail "the client did not stop"
	wait_for 30 "the client to stop" service_status stopped
	admin "$system_qrelay" service install client --mode system || fail "the stopped service was not renewed"
	service_status running

	# The state outlives the service, and the next one can use it.
	admin "$system_qrelay" service remove client --mode system || fail "the client service was not removed"
	expect_fail admin "$system_qrelay" service remove client --mode system
	admin test -f "$state/state.db" || fail "the state is gone"
	service_status "not installed"
	if [ "$system" = macos ]; then
		[ "$(sudo stat -f %Su "$state/state.db")" = root ] || fail "the state belongs to a removed user"
	fi
	system_client_install "$system_qrelay"
	service_status running
	admin "$system_qrelay" service remove client --mode system || fail "the client service was not removed again"
}

# service_check_managers checks under macOS and Windows who manages the running client: administrators and the members of
# the group, nobody else.
service_check_managers() {
	out=$(admin "$system_qrelay" --output json status) || fail "qrelay status exited non-zero"
	case $out in *'"manage":true,"format":'*'"error":null'*) ;; *) fail "an administrator may not manage: $out" ;; esac
	user_add relay-one relay-two
	for as in relay-one relay-two; do
		out=$(user_run "$as" "$system_qrelay" --output json status) || fail "qrelay status exited non-zero for $as"
		case $out in *'"manage":false'*'the members of the group qrelay-admins'*) ;; *) fail "$as is not refused: $out" ;; esac
		expect_fail user_run "$as" "$system_qrelay" share add ssh 22
	done
	out=$(user_run relay-one "$system_qrelay" status) || fail "qrelay status exited non-zero"
	case $out in *"You may not manage the client service."*qrelay-admins*) ;; *) fail "the refusal names no way out: $out" ;; esac

	if [ "$system" = macos ]; then
		user_join "sudo dseditgroup -o edit -a relay-one -t user qrelay-admins" || fail "relay-one did not join the group"
	else
		user_join 'net localgroup qrelay-admins "relay-one" /add' || fail "relay-one did not join the group"
	fi
	wait_for 30 "relay-one to manage the client" user_run relay-one "$system_qrelay" share add ssh 22
	out=$(user_run relay-one "$system_qrelay" --output json status) || fail "qrelay status exited non-zero for relay-one"
	case $out in *'"manage":true'*) ;; *) fail "relay-one may not manage: $out" ;; esac
	expect_fail user_run relay-two "$system_qrelay" share add web 8080
	user_remove relay-one relay-two
}

# service_keeps_client checks that the command for the client of a user leaves the service of the system alone.
service_keeps_client() {
	out=$("$system_qrelay" service install client) || fail "the command for the client failed beside the service"
	case $out in *"nothing was set up"*) ;; *) fail "the command for the client said: $out" ;; esac
}

# service_check_updater lets the system start the job for updates, which leaves this development build alone.
service_check_updater() {
	updater_exists || fail "the job for updates is not set up"
	updater_run || fail "the job for updates does not start"
	wait_for 30 "the job for updates" updater_ran
}

# service_status <condition> checks what qrelay says about the client service.
service_status() (
	out=$(admin "$system_qrelay" --output json status) || fail "qrelay status exited non-zero"
	case $out in *"\"role\":\"client\",\"mode\":\"system\",\"service\":\"$1\""*) ;; *) fail "the client is not $1: $out" ;; esac
)

# service_check <service> <role> checks a running service.
service_check() {
	out=$("$system_qrelay" --output json status) || fail "qrelay status exited non-zero"
	case $out in *"\"role\":\"$2\",\"mode\":\"system\",\"service\":\"running\""*) ;; *) fail "the $2 does not run: $out" ;; esac
	systemctl is-enabled --quiet "$1" || fail "$1 does not start with the machine"
	pid=$(service_pid "$1")
	[ "$(ps -o user:32= -p "$pid" | tr -d ' ')" = "$1" ] || fail "$1 runs as another user"
	[ "$(sudo stat -c '%U %a' "/var/lib/$1")" = "$1 700" ] || fail "others can read the state of $1"

	# The service sees the file system read-only except for its state, and no home.
	for dir in /etc /usr/local/bin /var/lib; do
		expect_fail sudo nsenter -t "$pid" -m touch "$dir/qrelay-probe"
	done
	sudo nsenter -t "$pid" -m touch "/var/lib/$1/probe" || fail "$1 cannot write to its state"
	sudo rm "/var/lib/$1/probe"
	[ -z "$(sudo nsenter -t "$pid" -m ls -A /home)" ] || fail "$1 sees the homes"
	grep -q '^CapBnd:[[:space:]]*0*$' "/proc/$pid/status" || fail "$1 can gain capabilities"

	sudo kill -9 "$pid"
	wait_for 30 "$1 to come back after a crash" service_renewed "$1" "$pid"
	pid=$(service_pid "$1")
	sudo systemctl restart "$1" || fail "$1 did not restart"
	service_renewed "$1" "$pid" || fail "$1 kept its process over a restart"
}

# service_check_channel checks who manages the running client: root and the members of the group, nobody else.
service_check_channel() {
	me=$(id -un)
	for as in "$me" nobody; do
		out=$(sudo -u "$as" "$system_qrelay" --output json status) || fail "qrelay status exited non-zero for $as"
		case $out in *'"manage":false'*'only root and the members of the group'*) ;; *) fail "$as is not refused: $out" ;; esac
	done
	out=$(sudo -u "$me" "$system_qrelay" status) || fail "qrelay status exited non-zero"
	case $out in *"You may not manage the client service."*usermod*) ;; *) fail "the refusal names no way out: $out" ;; esac

	sudo usermod -aG qrelay "$me"
	# sudo reads the groups again, like a new sign-in.
	for as in "$me" root; do
		out=$(sudo -u "$as" "$system_qrelay" --output json status) || fail "qrelay status exited non-zero for $as"
		case $out in *'"manage":true,"format":'*'"error":null'*) ;; *) fail "$as may not manage: $out" ;; esac
	done

	# An address besides the loopback: the confined service has to recognize it as one of this machine.
	own=$(hostname -I | cut -d ' ' -f 1)
	sudo -u "$me" "$system_qrelay" share add ssh 22 || fail "a member of the group may not share a service"
	sudo -u "$me" "$system_qrelay" share add web "$own:8080" || fail "the service does not recognize $own"
	expect_fail sudo -u "$me" "$system_qrelay" share add other 192.0.2.1:22
	expect_fail sudo -u nobody "$system_qrelay" share add other 22

	out=$(sudo -u nobody "$system_qrelay" --output json status) || fail "qrelay status exited non-zero for nobody"
	case $out in *'"manage":false'*) ;; *) fail "nobody is not refused any more: $out" ;; esac
}
