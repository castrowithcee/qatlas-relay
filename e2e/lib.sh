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

# The two commands behind relay_start. They run the stand-in as long as qrelay has no role to start; the change
# that adds a role replaces its line here.
relay_server() { node_start server "$standin" server "$relay_addr"; }
relay_client() { node_start "$1" "$standin" client "$relay_addr"; }

# relay_start starts a server on a free loopback port, in relay_addr, and the clients client-a and client-b, each
# with its own home. relay_stop ends all three.
relay_start() {
	relay_addr=127.0.0.1:$(free_ports 1)
	relay_server
	wait_for 30 "the server on $relay_addr" port_open "$relay_addr"
	relay_client client-a
	relay_client client-b
}

relay_stop() {
	node_stop client-a
	node_stop client-b
	node_stop server
}

# system_install puts the built qrelay where the system services start it, in system_qrelay. It changes the machine
# itself, so only a section that runs solely in CI calls it, and calls system_remove at its end.
system_qrelay=/usr/local/bin/qrelay
system_install() {
	[ ! -e "$system_qrelay" ] || fail "$system_qrelay exists already"
	sudo install -m 0755 "$qrelay" "$system_qrelay"
}

system_remove() {
	sudo rm -rf "$system_qrelay" /var/lib/qrelay /var/lib/qrelay-server /etc/qrelay /etc/qrelay-server
	for system_user in qrelay qrelay-server; do
		if id "$system_user" >/dev/null 2>&1; then sudo userdel "$system_user"; fi
		# userdel keeps a group that has members.
		if getent group "$system_user" >/dev/null; then sudo groupdel "$system_user"; fi
	done
}
