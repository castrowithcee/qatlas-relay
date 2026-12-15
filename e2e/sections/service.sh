# service: both roles run as systemd services under their own users, survive a crash and a restart, cannot leave
# their state folder, and go away again. Only root and the group of the client manage it. Changes the system itself, so it runs only on a CI machine under Linux.
section_service() {
	if [ "$(uname -s)" != Linux ]; then
		echo "e2e: skipped, system services are supported only under Linux"
		return 0
	fi
	[ "${CI:-}" = true ] || fail "the section service changes the system and runs only in CI"
	system_install

	expect_fail "$system_qrelay" service install client
	sudo "$system_qrelay" service install client || fail "the client service was not set up"
	service_check qrelay client
	service_check_channel

	expect_fail sudo "$system_qrelay" service install server
	sudo "$system_qrelay" service install server --yes || fail "the server service was not set up"
	service_check qrelay-server server

	for role in client server; do
		sudo "$system_qrelay" service remove "$role" || fail "the $role service was not removed"
		expect_fail sudo "$system_qrelay" service remove "$role"
	done
	for name in qrelay qrelay-server; do
		if systemctl is-active --quiet "$name"; then fail "$name still runs"; fi
		[ ! -e "/usr/local/lib/systemd/system/$name.service" ] || fail "the unit of $name is left"
		sudo test -f "/var/lib/$name/state.db" || fail "the state of $name is gone"
	done
	out=$(sudo "$system_qrelay" --output json status)
	case $out in *'"service":"not installed"'*) ;; *) fail "the removed services are missing in the status: $out" ;; esac
	system_remove
}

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

service_pid() { systemctl show --property=MainPID --value "$1"; }

# service_renewed <service> <pid> reports whether the service runs with another process.
service_renewed() {
	systemctl is-active --quiet "$1" && [ "$(service_pid "$1")" != "$2" ]
}
