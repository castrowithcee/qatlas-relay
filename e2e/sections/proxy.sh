# proxy: the server is set up behind the Caddy of the machine, a client logs in through it, a refusing Caddy stays as it
# was, the server takes port 443 itself and gives it back, and the removal leaves no trace. The workflow or vm.sh
# installs Caddy. Changes the system itself, so it runs only on a CI machine under Linux.
section_proxy() {
	if [ "$system" != linux ]; then
		echo "e2e: skipped, the server role is supported only under Linux"
		return 0
	fi
	system_only_ci proxy
	command -v caddy >/dev/null || fail "Caddy is not installed"
	proxy_network
	sudo nsenter --net="$proxy_netns" setpriv --reuid "$(id -u)" --regid "$(id -g)" --init-groups \
		env "PATH=$PATH" "TEST_TIME_SCALE=${TEST_TIME_SCALE:-1}" "work=$work" "root=$root" "home=$home" "qrelay=$qrelay" \
		"standin=$standin" "exe=$exe" sh -euc '. "$root/e2e/lib.sh"; . "$root/e2e/sections.sh"; home_use "$home"; proxy_behind' \
		"$root/e2e/run.sh" || fail "the section proxy failed"
	sudo systemctl stop caddy
	for unit in $proxy_units; do sudo rm -rf "/etc/systemd/system/$unit.d"; done
	sudo systemctl daemon-reload
	sudo ip netns delete "${proxy_netns##*/}"
	system_remove
}

# proxy_network makes a network of its own for the section and puts the units that use port 443 into it: a CI machine may
# run a program that holds the port on one address, and then neither Caddy nor the relay can take it on all of them.
proxy_netns=/run/netns/qrelay-e2e
proxy_units='caddy.service qrelay-server.service qrelay-server.socket'
proxy_network() {
	sudo ip netns add "${proxy_netns##*/}" || fail "no network for the section"
	sudo ip -n "${proxy_netns##*/}" link set lo up || fail "the network of the section has no loopback"
	for unit in $proxy_units; do
		sudo mkdir -p "/etc/systemd/system/$unit.d"
		printf '[%s]\nNetworkNamespacePath=%s\n' "$(case $unit in *.socket) echo Socket ;; *) echo Service ;; esac)" "$proxy_netns" |
			sudo tee "/etc/systemd/system/$unit.d/network.conf" >/dev/null
	done
	sudo systemctl daemon-reload
}

# proxy_behind is the section within its network.
proxy_behind() {
	sudo install -m 0755 "$qrelay" "$system_qrelay"
	domain=relay.localhost # Caddy makes its own certificate for such a name
	echo "127.0.0.1 $domain" | sudo tee -a /etc/hosts >/dev/null
	other=127.0.0.1:$(free_ports 1)
	printf 'http://%s {\n\trespond "other site"\n}\n' "$other" >"$work/Caddyfile"
	sudo install -m 0644 "$work/Caddyfile" /etc/caddy/Caddyfile
	sudo systemctl restart caddy || fail "Caddy does not start"

	proxy_authority

	expect_fail sudo "$system_qrelay" server setup "$domain" </dev/null
	[ ! -e /var/lib/qrelay-server ] || fail "a server exists without a confirmation"
	proxy_untouched

	out=$(sudo "$system_qrelay" --output json server setup "$domain" --yes) || {
		sudo journalctl --no-pager -n 30 -u caddy -u qrelay-server >&2
		# What the search for the proxy looks at: its user, its control group and who holds port 443.
		ps -C caddy -o pid,uid,comm,cgroup,args >&2 || :
		sudo ss -H -ltnp 'sport = :443' >&2 || :
		fail "the server was not set up: $out"
	}
	case $out in *'"address":"https://relay.localhost"'*) ;; *) fail "unexpected answer of the setup: $out" ;; esac
	case $out in *warning*) fail "the setup could not check the route: $out" ;; esac
	[ "$(curl -fsS "http://$other/")" = "other site" ] || fail "the other site is gone"
	out=$("$system_qrelay" --output json status) || fail "qrelay status exited non-zero"
	case $out in *'"domain":"relay.localhost","port_443":"proxy","proxy":"caddy","listen":"127.0.0.1:'*) ;; *) fail "the status does not tell the route: $out" ;; esac

	proxy_client
	proxy_import

	# Caddy refuses its configuration, so a change of the route is taken back.
	echo 'broken {' | sudo tee -a /etc/caddy/Caddyfile >/dev/null
	before=$(proxy_sum)
	expect_fail sudo "$system_qrelay" server setup other.localhost --yes
	[ "$(proxy_sum)" = "$before" ] || fail "a refused change left something in the configuration of Caddy"
	sudo sed -i '$d' /etc/caddy/Caddyfile
	wait_for 60 "client-a to come back" client_is client-a connected

	proxy_switch

	node_stop client-a
	sudo "$system_qrelay" service remove server || fail "the server was not removed"
	proxy_untouched
	[ "$(curl -fsS "http://$other/")" = "other site" ] || fail "the other site is gone after the removal"
	[ ! -e "$proxy_socket" ] || fail "the socket of port 443 is left"
	sudo rm -f "$proxy_standin"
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
	cat "$work/caddy-root.crt" "$work/acme-root.crt" >"$work/roots.crt"
	node_start client-a env SSL_CERT_FILE="$work/roots.crt" "$qrelay" service run client --mode user
	wait_for 60 "client-a to connect through Caddy" client_is client-a connected
}

# proxy_import replaces the server with an earlier export of itself. client-a comes back, and what changed since is gone.
proxy_import() {
	password='a long password for the move'
	printf '%s\n' "$password" | sudo "$system_qrelay" server export "$work/proxy.export" --password-stdin || fail "the server was not exported"
	sudo "$system_qrelay" invite add Eve >/dev/null || fail "Eve was not invited"
	printf '%s\n' "$password" | expect_fail sudo "$system_qrelay" server import "$work/proxy.export" --password-stdin --yes
	case $(sudo "$system_qrelay" invite list) in *Eve*) ;; *) fail "a refused import changed the server" ;; esac
	out=$(printf '%s\n' "$password" | sudo "$system_qrelay" --output json server import "$work/proxy.export" --password-stdin --replace --yes) || {
		sudo journalctl --no-pager -n 30 -u caddy -u qrelay-server >&2
		fail "the server was not imported: $out"
	}
	case $out in *warning*) fail "unexpected answer of the import: $out" ;; *'"proxy":"caddy"'*) ;; *) fail "unexpected answer of the import: $out" ;; esac
	case $(sudo "$system_qrelay" invite list) in *Eve*) fail "the import kept the old state" ;; esac
	[ "$(sudo stat -c %U /var/lib/qrelay-server/state.db)" = qrelay-server ] || fail "the state belongs to somebody else"
	sudo sh -c 'ls /var/lib/qrelay-server/replaced-*/state.db' >/dev/null || fail "the old state is lost"
	wait_for 90 "client-a to come back after the import" client_is client-a connected
}

proxy_socket=/usr/local/lib/systemd/system/qrelay-server.socket

# proxy_authority runs a certificate authority of the test and makes the server use it instead of Let's Encrypt.
proxy_authority() {
	acme=127.0.0.1:$(free_ports 1)
	node_start acme "$standin" acme "$acme" "$work/acme-root.crt"
	wait_for 30 "the certificate authority" port_open "$acme"
	printf '[Service]\nEnvironment=QRELAY_ACME_DIRECTORY=http://%s/\n' "$acme" |
		sudo tee /etc/systemd/system/qrelay-server.service.d/test.conf >/dev/null
}

# proxy_switch gives port 443 to the relay and back to Caddy. client-a comes back each time.
proxy_switch() {
	out=$(sudo "$system_qrelay" --output json server setup --port-443 --yes) || {
		sudo journalctl --no-pager -n 30 -u caddy -u qrelay-server -u qrelay-server.socket >&2
		fail "the server did not take port 443: $out"
	}
	case $out in *warning* | *'"port_443":"proxy"'*) fail "unexpected answer of the switch: $out" ;; esac
	proxy_direct
	wait_for 90 "client-a to come back on port 443" client_is client-a connected

	# Caddy does not start, so port 443 stays with the relay.
	echo 'broken {' | sudo tee -a /etc/caddy/Caddyfile >/dev/null
	expect_fail sudo "$system_qrelay" server setup --proxy any --yes
	proxy_direct
	sudo sed -i '$d' /etc/caddy/Caddyfile
	wait_for 90 "client-a to come back after the failed switch" client_is client-a connected

	out=$(sudo "$system_qrelay" --output json server setup --proxy any --yes) || {
		sudo journalctl --no-pager -n 30 -u caddy -u qrelay-server >&2
		fail "the server did not go back behind Caddy: $out"
	}
	case $out in *warning*) fail "unexpected answer of the switch back: $out" ;; *'"proxy":"caddy"'*) ;; *) fail "unexpected answer of the switch back: $out" ;; esac
	[ ! -e "$proxy_socket" ] || fail "the relay kept port 443"
	[ "$(curl -fsS "http://$other/")" = "other site" ] || fail "the other site did not come back"
	wait_for 90 "client-a to come back through Caddy" client_is client-a connected
}

# proxy_direct checks that the relay itself answers on port 443, with a certificate of the authority and without rights.
proxy_direct() {
	if systemctl is-active --quiet caddy; then fail "Caddy still runs"; fi
	out=$("$system_qrelay" --output json status) || fail "qrelay status exited non-zero"
	case $out in *'"port_443":"relay"'*) ;; *) fail "the status does not tell who has port 443: $out" ;; esac
	code=$(curl -sS -o /dev/null -w '%{http_code}' --cacert "$work/acme-root.crt" "https://$domain/") || {
		sudo journalctl --no-pager -n 40 -u qrelay-server -u qrelay-server.socket >&2
		fail "port 443 has no valid certificate"
	}
	[ "$code" = 404 ] || fail "port 443 answers $code"
	pid=$(service_pid qrelay-server)
	grep -q '^CapEff:[[:space:]]*0*$' "/proc/$pid/status" || fail "the server has capabilities"
}

proxy_sum() { sudo cat /etc/caddy/Caddyfile /etc/caddy/qrelay.caddy | sha256sum; }

proxy_untouched() {
	cmp -s "$work/Caddyfile" /etc/caddy/Caddyfile || fail "the Caddyfile changed"
	[ ! -e /etc/caddy/qrelay.caddy ] || fail "the route of qrelay is left"
}
