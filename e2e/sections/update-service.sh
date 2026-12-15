# update-service: an update of the program that the system services start restarts the running service. Under Linux
# the installer puts that program in place when told so. Uses the releases of the section update. Changes the system
# itself, so it runs only on a CI machine.
section_update_service() {
	system_only_ci update-service
	if [ "$system" = linux ]; then
		out=$(update_serve keys sh -c 'curl -fsSL "$QRELAY_INSTALL_BASE_URL/latest/download/install.sh" |
			sudo env QRELAY_INSTALL_PREFIX=/usr/local QRELAY_VERSION=v0.1.0 QRELAY_INSTALL_BASE_URL="$QRELAY_INSTALL_BASE_URL" sh' 2>&1) ||
			fail "the installer failed: $out"
		[ "$("$system_qrelay" version)" = "qrelay v0.1.0" ] || fail "the installer did not install v0.1.0: $out"
		sudo "$system_qrelay" service install client --mode system || fail "the client service was not set up"
	else
		system_client_install "$d/v0.1.0$exe"
		[ "$("$system_qrelay" version)" = "qrelay v0.1.0" ] || fail "the setup did not install v0.1.0"
	fi
	pid=$(service_pid qrelay)

	if [ "$system" = windows ]; then
		out=$(update_serve keys "$system_qrelay" update --yes 2>&1) || fail "the update failed: $out"
	else
		out=$(update_serve keys "$system_qrelay" update --yes 2>&1) && fail "an update without administrator rights succeeded"
		case $out in *"administrator rights"*) ;; *) fail "the update without administrator rights said: $out" ;; esac
		[ "$("$system_qrelay" version)" = "qrelay v0.1.0" ] || fail "a refused update changed the installed program"

		out=$(update_serve keys sh -c 'sudo env QRELAY_RELEASE_API="$QRELAY_RELEASE_API" "$0" update --yes' "$system_qrelay" 2>&1) ||
			fail "the update failed: $out"
	fi
	[ "$("$system_qrelay" version)" = "qrelay v0.1.1" ] || fail "the update did not install v0.1.1: $out"
	wait_for 30 "the service to restart after the update" service_renewed qrelay "$pid"
	if [ "$system" = linux ]; then
		pid=$(service_pid qrelay)
		[ "$(sudo "/proc/$pid/exe" version)" = "qrelay v0.1.1" ] || fail "the service does not run the new release"
	fi

	admin "$system_qrelay" service remove client --mode system || fail "the client service was not removed"
	if [ "$system" != windows ]; then sudo rm -rf /usr/local/share/man/man1/qrelay.1 /usr/local/share/doc/qrelay; fi
	system_remove
}
