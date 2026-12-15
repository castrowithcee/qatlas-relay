# update-service: the installer puts qrelay in place for the whole system when told so, and an update of it restarts
# the service that runs it. Uses the releases of the section update. Changes the system itself, so it runs only on a
# CI machine under Linux.
section_update_service() {
	if [ "$(uname -s)" != Linux ]; then
		echo "e2e: skipped, system services are supported only under Linux"
		return 0
	fi
	[ "${CI:-}" = true ] || fail "the section update-service changes the system and runs only in CI"
	[ ! -e "$system_qrelay" ] || fail "$system_qrelay exists already"

	out=$(update_serve keys sh -c 'curl -fsSL "$QRELAY_INSTALL_BASE_URL/latest/download/install.sh" |
		sudo env QRELAY_INSTALL_PREFIX=/usr/local QRELAY_VERSION=v0.1.0 QRELAY_INSTALL_BASE_URL="$QRELAY_INSTALL_BASE_URL" sh' 2>&1) ||
		fail "the installer failed: $out"
	[ "$("$system_qrelay" version)" = "qrelay v0.1.0" ] || fail "the installer did not install v0.1.0: $out"
	sudo "$system_qrelay" service install client || fail "the client service was not set up"
	pid=$(service_pid qrelay)

	out=$(update_serve keys "$system_qrelay" update --yes 2>&1) && fail "an update without administrator rights succeeded"
	case $out in *"administrator rights"*) ;; *) fail "the update without administrator rights said: $out" ;; esac
	[ "$("$system_qrelay" version)" = "qrelay v0.1.0" ] || fail "a refused update changed the installed program"

	out=$(update_serve keys sh -c 'sudo env QRELAY_RELEASE_API="$QRELAY_RELEASE_API" "$0" update --yes' "$system_qrelay" 2>&1) ||
		fail "the update failed: $out"
	service_renewed qrelay "$pid" || fail "the service kept its process over the update: $out"
	pid=$(service_pid qrelay)
	[ "$(sudo "/proc/$pid/exe" version)" = "qrelay v0.1.1" ] || fail "the service does not run the new release"

	sudo "$system_qrelay" service remove client || fail "the client service was not removed"
	sudo rm -rf /usr/local/share/man/man1/qrelay.1 /usr/local/share/doc/qrelay
	system_remove
}
