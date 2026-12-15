# proxy: the server is set up behind the Caddy of the machine, a client logs in through it, a refusing Caddy stays as it
# was, and the removal leaves no trace. The workflow installs Caddy. Changes the system itself, so it runs only on a CI
# machine under Linux.
section_proxy() {
	if [ "$(uname -s)" != Linux ]; then
		echo "e2e: skipped, the server role is supported only under Linux"
		return 0
	fi
	[ "${CI:-}" = true ] || fail "the section proxy changes the system and runs only in CI"
	command -v caddy >/dev/null || fail "Caddy is not installed"
	system_install
	domain=relay.localhost # Caddy makes its own certificate for such a name
	echo "127.0.0.1 $domain" | sudo tee -a /etc/hosts >/dev/null
	other=127.0.0.1:$(free_ports 1)
	printf 'http://%s {\n\trespond "other site"\n}\n' "$other" >"$work/Caddyfile"
	sudo install -m 0644 "$work/Caddyfile" /etc/caddy/Caddyfile
	sudo systemctl restart caddy || fail "Caddy does not start"

	expect_fail sudo "$system_qrelay" server setup "$domain" </dev/null
	[ ! -e /var/lib/qrelay-server ] || fail "a server exists without a confirmation"
	proxy_untouched

	out=$(sudo "$system_qrelay" --output json server setup "$domain" --yes) || {
		sudo journalctl --no-pager -n 30 -u caddy -u qrelay-server >&2
		fail "the server was not set up: $out"
	}
	case $out in *'"address":"https://relay.localhost"'*) ;; *) fail "unexpected answer of the setup: $out" ;; esac
	case $out in *warning*) fail "the setup could not check the route: $out" ;; esac
	[ "$(curl -fsS "http://$other/")" = "other site" ] || fail "the other site is gone"
	out=$("$system_qrelay" --output json status) || fail "qrelay status exited non-zero"
	case $out in *'"domain":"relay.localhost","proxy":"caddy","listen":"127.0.0.1:'*) ;; *) fail "the status does not tell the route: $out" ;; esac

	proxy_client

	# Caddy refuses its configuration, so a change of the route is taken back.
	echo 'broken {' | sudo tee -a /etc/caddy/Caddyfile >/dev/null
	before=$(proxy_sum)
	expect_fail sudo "$system_qrelay" server setup other.localhost --yes
	[ "$(proxy_sum)" = "$before" ] || fail "a refused change left something in the configuration of Caddy"
	sudo sed -i '$d' /etc/caddy/Caddyfile
	wait_for 60 "client-a to come back" client_is client-a connected

	node_stop client-a
	sudo "$system_qrelay" service remove server || fail "the server was not removed"
	proxy_untouched
	[ "$(curl -fsS "http://$other/")" = "other site" ] || fail "the other site is gone after the removal"
	sudo rm -f "$proxy_standin"
	system_remove
}

# proxy_client lets client-a into the server and waits until it is connected through Caddy.
proxy_client() {
	# The user of the service cannot read the work folder.
	proxy_standin=/usr/local/bin/qrelay-standin
	sudo install -m 0755 "$standin" "$proxy_standin"
	key=$(sudo -u qrelay-server env STANDIN_MODE=system "$proxy_standin" server-key) || fail "the server has no key"
	rm -rf "${work:?}/nodes/client-a"
	a=$(node_run client-a "$standin" join "https://$domain" "$key") || fail "client-a was not prepared"
	sudo -u qrelay-server env STANDIN_MODE=system "$proxy_standin" admit "$a" client-a || fail "client-a was not admitted"
	sudo cat /var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt >"$work/caddy-root.crt" || fail "Caddy has no root certificate"
	node_start client-a env SSL_CERT_FILE="$work/caddy-root.crt" "$qrelay" service run client --mode user
	wait_for 60 "client-a to connect through Caddy" client_is client-a connected
}

proxy_sum() { sudo cat /etc/caddy/Caddyfile /etc/caddy/qrelay.caddy | sha256sum; }

proxy_untouched() {
	cmp -s "$work/Caddyfile" /etc/caddy/Caddyfile || fail "the Caddyfile changed"
	[ ! -e /etc/caddy/qrelay.caddy ] || fail "the route of qrelay is left"
}
