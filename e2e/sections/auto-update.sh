# auto-update: qrelay updates itself, but waits while a stream runs through the machine, and installs nothing while
# that is switched off. The client of the signed-in user does it itself, for the system services a job of the system
# does. Uses the releases of the section update. Changes the system itself, so it runs only on a CI machine.
section_auto_update() {
	system_only_ci auto-update
	# Under Windows the client of the signed-in user only tells about a release.
	if [ "$system" != windows ]; then auto_update_user; fi
	auto_update_system
	system_remove
}

auto_update_user() {
	cp "$d/v0.1.0$exe" "$old"
	auto_hold env "HOME=$(node_home updater)"
	node_start updater "$fakerelease" serve "$d/keys" "v0.1.1=$d/v0.1.1$exe" "v0.1.0=$d/v0.1.0$exe" -- \
		"$old" service run client --mode user
	wait_for 60 "the update to wait for the stream" auto_status '"update":"v0.1.1","auto_update":true,"update_waiting_since":"2' node_run updater "$old"
	[ "$("$old" version)" = "qrelay v0.1.0" ] || fail "the update did not wait for the stream"
	touch "$work/stream-ends"
	wait_for 60 "the update after the stream" program_is "$old" v0.1.1
	# The client answers only the program it runs itself.
	wait_for 60 "the client to go on as the new release" auto_status '"manage":true' node_run updater "$old"
	node_stop updater
	node_stop stream
}

auto_update_system() {
	system_client_install "$d/v0.1.0$exe"
	updater_exists || fail "the job for updates is not set up"
	pid=$(service_pid qrelay)

	if [ "$system" != windows ]; then expect_fail "$system_qrelay" update auto off; fi
	admin "$system_qrelay" update auto off || fail "the updates were not switched off"
	auto_job_start
	auto_job_end || fail "the job failed: $(cat "$work/nodes/job/log")"
	auto_status '"update":"v0.1.1","auto_update":false' "$system_qrelay" || fail "the status does not tell the release: $auto_out"
	program_is "$system_qrelay" v0.1.0 || fail "an update was installed although that is switched off"
	admin "$system_qrelay" update auto on || fail "the updates were not switched on"

	if [ "$system" = windows ]; then auto_hold env STANDIN_MODE=system; else auto_hold sudo env STANDIN_MODE=system; fi
	auto_job_start
	wait_for 60 "the update to wait for the stream" auto_status '"update":"v0.1.1","auto_update":true,"update_waiting_since":"2' "$system_qrelay"
	program_is "$system_qrelay" v0.1.0 || fail "the update did not wait for the stream"
	[ "$(service_pid qrelay)" = "$pid" ] || fail "the client restarted during the stream"
	touch "$work/stream-ends"
	wait_for 60 "the update after the stream" program_is "$system_qrelay" v0.1.1
	wait_for 60 "the service to restart after the update" service_renewed qrelay "$pid"
	if [ "$system" = linux ]; then
		[ "$(sudo "/proc/$(service_pid qrelay)/exe" version)" = "qrelay v0.1.1" ] || fail "the service does not run the new release"
	fi
	auto_job_end || fail "the job failed: $(cat "$work/nodes/job/log")"
	node_stop stream

	admin "$system_qrelay" service remove client --mode system || fail "the client service was not removed"
	if updater_exists; then fail "the job for updates is left"; fi
	if [ "$system" != windows ]; then sudo rm -f /usr/local/share/man/man1/qrelay.1; fi
}

# auto_hold <command...> starts the stand-in for a stream with the command in front of it, until $work/stream-ends
# exists.
auto_hold() {
	rm -f "$work/stream-ends" "$work/nodes/stream/log"
	node_start stream "$@" "$standin" stream "$work/stream-ends"
	wait_for 30 "the stream" grep -q running "$work/nodes/stream/log"
}

# auto_status <text> <program...> reports whether the status that the program prints names the text, in auto_out.
auto_status() {
	auto_text=$1
	shift
	auto_out=$("$@" --output json status) || return 1
	case $auto_out in *"$auto_text"*) ;; *) return 1 ;; esac
}

program_is() { [ "$("$1" version)" = "qrelay $2" ]; }

# auto_job_start runs the job in the background with the test releases, and auto_job_end waits for its end. Under Linux
# systemd starts it as ever, so its confinement is tested as well.
auto_job_start() {
	case $system in
	linux)
		set -- sh -c 'printf "[Service]\nEnvironment=QRELAY_RELEASE_API=%s\n" "$QRELAY_RELEASE_API" |
			sudo install -D -m 0644 /dev/stdin /run/systemd/system/qrelay-update.service.d/test.conf &&
			sudo systemctl daemon-reload && sudo systemctl start qrelay-update.service'
		;;
	macos) set -- sh -c 'sudo env QRELAY_RELEASE_API="$QRELAY_RELEASE_API" "$0" update auto run' "$system_qrelay" ;;
	windows) set -- "$system_qrelay" update auto run ;;
	esac
	node_start job "$fakerelease" serve "$d/keys" "v0.1.1=$d/v0.1.1$exe" "v0.1.0=$d/v0.1.0$exe" -- "$@"
}
auto_job_end() {
	wait "$(cat "$work/nodes/job/pid")" || return 1
	rm "$work/nodes/job/pid"
}
