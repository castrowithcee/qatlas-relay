# Helpers for the scenario sections, sourced by run.sh. A node is one process with its own home, so a server and
# several clients run side by side on one machine without sharing state.

fail() {
	printf 'e2e: FAIL: %s\n' "$*" >&2
	exit 1
}

# expect_fail runs a command that must exit non-zero.
expect_fail() {
	if "$@" >/dev/null 2>&1; then fail "expected failure: $*"; fi
}

# wait_for <seconds> <what> <command...> repeats the command until it succeeds and fails after the deadline, which
# $TEST_TIME_SCALE scales like the deadlines of the Go tests.
wait_for() {
	wait_end=$(($(date +%s) + $1 * ${TEST_TIME_SCALE:-1}))
	wait_what=$2
	shift 2
	until "$@" >/dev/null 2>&1; do
		[ "$(date +%s)" -lt "$wait_end" ] || {
			nodes_log
			fail "timed out waiting for $wait_what"
		}
		sleep 0.1
	done
}

# home_use points every per-user folder of the current shell at the given folder.
home_use() {
	mkdir -p "$1"
	export HOME="$1" USERPROFILE="$1" APPDATA="$1/appdata" LOCALAPPDATA="$1/localappdata" \
		XDG_CONFIG_HOME="$1/config" XDG_DATA_HOME="$1/data" XDG_STATE_HOME="$1/state" XDG_CACHE_HOME="$1/cache"
}

# account_save remembers the per-user folders of the account, and account_run runs a command with them. The system starts
# the client of the signed-in user with the home of the account, so only there the client can be set up.
account_vars='HOME USERPROFILE APPDATA LOCALAPPDATA XDG_CONFIG_HOME XDG_DATA_HOME XDG_STATE_HOME XDG_CACHE_HOME'
account_save() {
	for account_var in $account_vars; do
		eval "account_$account_var=\${$account_var-}"
	done
}
account_run() (
	for account_var in $account_vars; do
		eval "account_value=\$account_$account_var"
		if [ -n "$account_value" ]; then export "$account_var=$account_value"; else unset "$account_var"; fi
	done
	"$@"
)

# node_home prints the home of a node.
node_home() { printf '%s/nodes/%s/home' "$work" "$1"; }

# node_run <node> <command...> runs a command to its end with the home of the node.
node_run() (
	home_use "$(node_home "$1")"
	shift
	"$@"
)

# node_start <node> <command...> starts a program in the background with the home of the node. Its output goes to
# nodes/<node>/log.
node_start() {
	[ ! -f "$work/nodes/$1/pid" ] || fail "node $1 already runs"
	mkdir -p "$work/nodes/$1"
	(
		home_use "$(node_home "$1")"
		log=$work/nodes/$1/log
		shift
		exec "$@" >>"$log" 2>&1
	) &
	printf '%s\n' "$!" >"$work/nodes/$1/pid"
}

# node_alive reports whether the process of a node still runs.
node_alive() { [ -f "$work/nodes/$1/pid" ] && kill -0 "$(cat "$work/nodes/$1/pid")" 2>/dev/null; }

# node_stop ends the process of a node and keeps its home, so the node can start again with its state.
node_stop() {
	[ -f "$work/nodes/$1/pid" ] || return 0
	node_pid=$(cat "$work/nodes/$1/pid")
	kill "$node_pid" 2>/dev/null || :
	wait "$node_pid" 2>/dev/null || :
	rm -f "$work/nodes/$1/pid"
}

# nodes_stop ends every running node; run.sh calls it after each section and on exit.
nodes_stop() {
	for node_file in "$work"/nodes/*/pid; do
		[ -f "$node_file" ] || continue
		node_file=${node_file%/pid}
		node_stop "${node_file##*/}"
	done
}

# nodes_log prints the output of every node for the log of a failed run.
nodes_log() {
	for node_file in "$work"/nodes/*/log; do
		[ -f "$node_file" ] || continue
		printf 'e2e: %s\n' "$node_file" >&2
		tail -n 50 "$node_file" >&2
	done
}

# free_ports <count> prints that many different free loopback ports.
free_ports() { "$standin" ports "$1"; }

# port_open reports whether something listens on a loopback address.
port_open() { "$standin" probe "$1"; }

# relay_server and relay_client start the roles of a node with the state that relay_setup and relay_join made.
relay_server() {
	node_start server "$qrelay" service run server --mode user
	wait_for 30 "the server on $relay_addr" port_open "$relay_addr"
}
relay_client() { node_start "$1" "$qrelay" service run client --mode user; }

# relay_setup prepares a server on a free loopback port, in relay_addr, with its key in relay_key. It starts without the
# state that an earlier section left.
relay_setup() {
	for node in server client-a client-b client-c; do
		if node_alive "$node"; then fail "$node still runs"; fi
		rm -rf "${work:?}/nodes/$node"
	done
	relay_addr=127.0.0.1:$(free_ports 1)
	node_run server "$standin" listen "$relay_addr" || fail "the server got no address"
	relay_key=$(node_run server "$standin" server-key) || fail "the server was not prepared"
}

# relay_join <client> ties a client to the server and prints its key; relay_admit <client> <key> lets it in.
relay_join() { node_run "$1" "$standin" join "http://$relay_addr" "$relay_key" || fail "$1 was not prepared"; }
relay_admit() { node_run server "$standin" admit "$2" "$1" || fail "$1 was not admitted"; }

# client_is <client> <phase> [text] reports whether the status of a client names the phase of its connection, and the
# text as well.
client_is() {
	client_status=$(node_run "$1" "$qrelay" --output json status) || return 1
	case $client_status in *"\"connection\":\"$2\""*"${3:-}"*) ;; *) return 1 ;; esac
}

# relay_start starts a server and the clients client-a and client-b, each with its own home, and waits until both are
# connected. relay_stop ends all three.
relay_start() {
	relay_setup
	for client in client-a client-b; do
		client_key=$(relay_join "$client")
		relay_admit "$client" "$client_key"
	done
	relay_server
	for client in client-a client-b; do relay_client "$client"; done
	for client in client-a client-b; do wait_for 30 "$client to connect" client_is "$client" connected; done
}

relay_stop() {
	node_stop client-a
	node_stop client-b
	node_stop client-c
	node_stop server
}

# json_field <name> prints a field of the JSON object on stdin.
json_field() { "$standin" field "$1"; }

# releases_prepare <folder> builds the fake release server there, in d, with a test key in pub.
releases_prepare() {
	d=$1
	fakerelease=$d/fakerelease$exe
	mkdir -p "$d"
	# The go command keeps files in the home, so it gets one of its own.
	(cd "$root" && node_run builder go build -o "$fakerelease" ./e2e/fakerelease)
	pub=$("$fakerelease" key "$d/keys") || fail "no test key"
}

# release_build <tag> builds the program of a release. The test key and the API from the environment exist only in a
# build made with these flags.
release_build() {
	pkg=github.com/castrowithcee/qatlas-relay/internal
	(cd "$root" && node_run builder go build -ldflags "-X $pkg/version.Version=$1 -X '$pkg/release.testKeyLines=$pub'" -o "$d/$1$exe" .)
}

# The helpers below change the machine itself, so only a section that runs solely in CI calls them, after
# system_only_ci, and calls system_remove at its end.

# system names the operating system; system_qrelay is the program that the system services start.
case $(uname -s) in
Linux) system=linux ;;
Darwin) system=macos ;;
*) system=windows ;;
esac
system_qrelay=/usr/local/bin/qrelay
if [ "$system" = windows ]; then
	system_qrelay=$(cygpath -m "$PROGRAMFILES")/qrelay/qrelay.exe
	# 35 is the folder for program data.
	system_data=$(cygpath -m -F 35)/qrelay
fi

system_only_ci() {
	[ "${CI:-}" = true ] || fail "the section $1 changes the system and runs only in CI"
	[ ! -e "$system_qrelay" ] || fail "$system_qrelay exists already"
	# The job for updates is set up only where root alone can replace the program, which a CI machine does not ensure.
	if [ "$system" != windows ]; then
		for system_dir in "" /bin /share /share/man /share/man/man1 /lib /lib/systemd /lib/systemd/system; do
			sudo mkdir -p "/usr/local$system_dir"
			sudo chown root "/usr/local$system_dir"
			sudo chmod go-w "/usr/local$system_dir"
		done
	fi
}

# admin runs a command with administrator rights, which the CI machine under Windows always has.
admin() { if [ "$system" = windows ]; then "$@"; else sudo "$@"; fi; }

# user_add <user...> adds users to the machine who manage nothing, and user_remove takes them away again.
user_password="Re1ay-$$"
user_add() {
	user_id=600
	for user_name in "$@"; do
		user_id=$((user_id + 1))
		case $system in
		linux) sudo useradd --no-create-home "$user_name" ;;
		macos)
			sudo dscl . -create "/Users/$user_name" &&
				sudo dscl . -create "/Users/$user_name" UniqueID "$user_id" &&
				sudo dscl . -create "/Users/$user_name" PrimaryGroupID 20 &&
				sudo dscl . -create "/Users/$user_name" UserShell /usr/bin/false &&
				sudo dscl . -create "/Users/$user_name" NFSHomeDirectory /var/empty
			;;
		windows) net.exe user "$user_name" "$user_password" //add ;;
		esac || fail "no user $user_name"
	done
}
user_remove() {
	for user_name in "$@"; do
		case $system in
		linux)
			# Where sudo opens a session, as on RHEL, the manager of the user outlives it for a while.
			sudo systemctl stop "user@$(id -u "$user_name").service"
			sudo userdel "$user_name"
			;;
		macos) sudo dscl . -delete "/Users/$user_name" ;;
		windows) net.exe user "$user_name" //delete ;;
		esac
	done
}

# user_run <user> <command...> runs a command as a user of user_add with standard input. The groups of the user are read
# again, like at a new sign-in. An argument has no spaces.
user_run() {
	if [ "$system" != windows ]; then
		sudo -H -u "$@"
		return
	fi
	user_name=$1
	user_program=$(cygpath -w "$2")
	shift 2
	# PowerShell writes into the home it runs with.
	node_run as-user env AS_USER_ARGUMENTS="$*" powershell -NoProfile -ExecutionPolicy Bypass \
		-File "$(cygpath -w "$root/e2e/as-user.ps1")" "$user_name" "$user_password" "$user_program"
}

# user_join <command> runs the command that qrelay names for joining a group.
user_join() {
	if [ "$system" = windows ]; then
		printf '%s\r\n' "$1" >"$work/join-group.cmd"
		cmd.exe //c "$(cygpath -w "$work/join-group.cmd")"
	else
		sh -c "$1"
	fi
}

# system_client_install <program> sets up the client as a system service. Only Linux needs the program in its place
# before; elsewhere the program copies itself there.
system_client_install() {
	if [ "$system" = linux ]; then
		sudo install -m 0755 "$1" "$system_qrelay"
		set -- "$system_qrelay"
	fi
	admin "$1" service install client --mode system || {
		service_show qrelay || :
		fail "the client service was not set up"
	}
}

# system_state <service> prints the folder that holds the state of a service; under Windows only the client has one.
system_state() {
	case $system in
	linux) printf '/var/lib/%s' "$1" ;;
	macos) printf '/var/db/%s' "$1" ;;
	windows) printf '%s/state' "$system_data" ;;
	esac
}

# system_remove deletes the program and what the removed services left behind.
system_remove() {
	case $system in
	macos)
		sudo rm -rf "$system_qrelay" /var/db/qrelay /var/db/qrelay-update /etc/qrelay
		for system_group in qrelay-admins qrelay-users; do
			sudo dseditgroup -o delete "$system_group" || fail "the group $system_group was not there"
		done
		;;
	windows)
		rm -rf "${system_qrelay%/*}" "$system_data"
		for system_group in qrelay-admins qrelay-users; do
			net.exe localgroup "$system_group" //delete || fail "the group $system_group was not there"
		done
		;;
	linux)
		sudo rm -rf "$system_qrelay" /run/systemd/system/qrelay-update.service.d /var/lib/qrelay-update /var/lib/qrelay /var/lib/qrelay-server /etc/qrelay /etc/qrelay-server
		for system_user in qrelay qrelay-server qrelay-users; do
			if id "$system_user" >/dev/null 2>&1; then sudo userdel "$system_user"; fi
			# userdel keeps a group that has members.
			if getent group "$system_user" >/dev/null; then sudo groupdel "$system_user"; fi
		done
		;;
	esac
}

# updater_exists reports whether the job that updates the program of the services is set up.
updater_exists() {
	case $system in
	linux) systemctl is-enabled --quiet qrelay-update.timer && systemctl is-active --quiet qrelay-update.timer ;;
	macos) sudo launchctl print system/qrelay-update >/dev/null 2>&1 ;;
	windows) schtasks.exe //query //tn qrelay-update >/dev/null 2>&1 ;;
	esac
}

# updater_run makes the system start the job, and updater_ran reports whether it ended well.
updater_run() {
	case $system in
	linux) sudo systemctl start qrelay-update.service ;;
	macos) sudo launchctl kickstart system/qrelay-update ;;
	windows) schtasks.exe //run //tn qrelay-update ;;
	esac
}
updater_ran() {
	case $system in
	linux) [ "$(systemctl show --property=ExecMainStatus --value qrelay-update.service)" = 0 ] ;;
	macos) sudo launchctl print system/qrelay-update | grep -q 'last exit code = 0' ;;
	windows) schtasks.exe //query //tn qrelay-update //v //fo list | tr -d '\r' | grep -Eq '^Last Result: +0$' ;;
	esac
}

# service_show <service> prints what the system knows about a service.
service_show() {
	case $system in
	linux) sudo systemctl status --no-pager "$1" ;;
	macos) sudo launchctl print "system/$1" ;;
	windows) sc.exe queryex "$1" ;;
	esac
}

# service_pid <service> prints the process of a running service, and nothing or 0 for another one.
service_pid() {
	case $system in
	linux) systemctl show --property=MainPID --value "$1" ;;
	macos) service_show "$1" 2>/dev/null | awk '$1 == "pid" && $2 == "=" { print $3; exit }' ;;
	windows) service_show "$1" | tr -d '\r' | awk '$1 == "PID" { print $3; exit }' ;;
	esac
}

# service_renewed <service> <pid> reports whether the service runs with another process.
service_renewed() {
	if [ "$system" = linux ]; then systemctl is-active --quiet "$1" || return 1; fi
	case $(service_pid "$1") in '' | 0 | "$2") return 1 ;; esac
}

service_restart() {
	case $system in
	linux) sudo systemctl restart "$1" ;;
	macos) sudo launchctl kickstart -k "system/$1" ;;
	windows) net.exe stop "$1" && net.exe start "$1" ;;
	esac
}

service_stop() {
	case $system in
	linux) sudo systemctl stop "$1" ;;
	macos) sudo launchctl bootout "system/$1" ;;
	windows) net.exe stop "$1" ;;
	esac
}

# service_crash <pid> ends the process of a service without a chance to clean up.
service_crash() {
	if [ "$system" = windows ]; then taskkill.exe //F //PID "$1"; else sudo kill -9 "$1"; fi
}
