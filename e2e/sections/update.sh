# update: the one-line installers install a release for the user from a local fake release server, and that
# installation updates itself to a newer signed release, but never to one signed by another key.
section_update() {
	out=$("$qrelay" update --yes 2>&1) && fail "update succeeded in a development build"
	case $out in *"development build"*) ;; *) fail "update in a development build said: $out" ;; esac

	d=$work/update
	fakerelease=$d/fakerelease$exe
	mkdir -p "$d"
	# The go command keeps files in the home, so it gets one of its own.
	(cd "$root" && node_run builder go build -o "$fakerelease" ./e2e/fakerelease)
	pub=$("$fakerelease" key "$d/keys") || fail "no test key"
	update_build v0.1.0
	update_build v0.1.1

	update_install ""
	[ "$("$old" version)" = "qrelay v0.1.0" ] || fail "the installer did not install v0.1.0"
	# The installer takes another folder only when told so.
	update_install "$d/elsewhere"
	[ "$("$old" version)" = "qrelay v0.1.0" ] || fail "the installer ignored the folder it was given"
	[ -z "$(ls -A "$home")" ] || fail "the installation wrote into the shared home: $(ls -A "$home")"

	out=$(update_serve keys "$old" --output json update --check) || fail "update --check failed"
	case $out in *'"version":'*'"v0.1.1"'*) ;; *) fail "update --check said: $out" ;; esac
	out=$(update_serve keys "$old" --output json update --list) || fail "update --list failed"
	case $out in *'"v0.1.1"'*'"v0.1.0"'*) ;; *) fail "update --list said: $out" ;; esac
	[ "$("$old" version)" = "qrelay v0.1.0" ] || fail "update --check or --list changed the installed program"

	out=$(update_serve otherkeys "$old" update --yes 2>&1) && fail "a release signed by another key was installed"
	case $out in *"is not trusted"*) ;; *) fail "the refused signature said: $out" ;; esac
	[ "$("$old" version)" = "qrelay v0.1.0" ] || fail "a refused release changed the installed program"

	update_serve keys "$old" update --yes >/dev/null || fail "update failed"
	[ "$("$old" version)" = "qrelay v0.1.1" ] || fail "the installed program is not the new release"
	out=$(update_serve keys "$old" update --yes) || fail "second update failed"
	case $out in *"up to date"*) ;; *) fail "second update said: $out" ;; esac
}

# update_build builds the program of a release. The test key and the API from the environment exist only in a build
# made with these flags.
update_build() {
	pkg=github.com/castrowithcee/qatlas-relay/internal
	(cd "$root" && node_run builder go build -ldflags "-X $pkg/version.Version=$1 -X '$pkg/release.testKeyLines=$pub'" -o "$d/$1$exe" .)
}

# update_serve <keys> <command...> runs a command as the node "updater" beside both releases, signed with the keys.
update_serve() {
	update_keys=$d/$1
	shift
	node_run updater "$fakerelease" serve "$update_keys" "v0.1.1=$d/v0.1.1$exe" "v0.1.0=$d/v0.1.0$exe" -- "$@"
}

# update_install runs the one-line installer of this system for v0.1.0 and leaves the installed program in old. The
# folder is the default of the user where it is empty.
update_install() {
	prefix=$1
	(
		export QRELAY_VERSION=v0.1.0 QRELAY_INSTALL_PREFIX="$prefix"
		if [ -n "$exe" ]; then
			# The file stands in for the PATH of the user in the registry.
			export QRELAY_INSTALL_USER_PATH_FILE="$d/userpath"
			update_serve keys powershell -NoProfile -ExecutionPolicy Bypass -Command \
				'$ErrorActionPreference = "Stop"; irm "$env:QRELAY_INSTALL_BASE_URL/latest/download/install.ps1" | iex'
		else
			update_serve keys sh -c 'curl -fsSL "$QRELAY_INSTALL_BASE_URL/latest/download/install.sh" | sh'
		fi
	) >"$d/install.log" 2>&1 || fail "the installer failed: $(cat "$d/install.log")"
	if [ -z "$prefix" ]; then
		prefix=$(node_home updater)/.local
		if [ -n "$exe" ]; then prefix=$(node_home updater)/localappdata/Programs/qrelay; fi
	fi
	old=$prefix/bin/qrelay$exe
	[ -f "$old" ] || fail "nothing is installed at $old: $(cat "$d/install.log")"
}
