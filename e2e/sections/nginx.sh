# nginx: the server is set up behind an nginx that already serves a site with a certificate of the test, a client logs
# in through it, the server takes port 443 itself and gives it back, and the removal leaves no trace. With SELinux
# enforcing the switch for the connection of nginx follows the server, and a port that firewalld closes is named and
# left closed. Uses the helpers of the section proxy. Changes the system itself, so it runs only on a CI machine under
# Linux.
section_nginx() {
	if [ "$system" != linux ]; then
		echo "e2e: skipped, the server role is supported only under Linux"
		return 0
	fi
	system_only_ci nginx
	command -v nginx >/dev/null || fail "nginx is not installed"
	proxy_run nginx nginx_behind
}

# nginx_behind is the section within its network.
nginx_behind() {
	sudo install -m 0755 "$qrelay" "$system_qrelay"
	domain=relay.localhost
	echo "127.0.0.1 $domain other.localhost" | sudo tee -a /etc/hosts >/dev/null
	certificate=/etc/nginx/e2e/relay.crt
	key_file=/etc/nginx/e2e/relay.key
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj "/CN=$domain" \
		-addext "subjectAltName=DNS:$domain,DNS:other.localhost" \
		-keyout "$work/nginx.key" -out "$work/nginx-root.crt" 2>/dev/null || fail "no certificate for nginx"
	# A file that is made here gets the SELinux label of the folder, which lets nginx read it.
	sudo install -d /etc/nginx/e2e
	sudo install -m 0644 "$work/nginx-root.crt" "$certificate"
	sudo install -m 0600 "$work/nginx.key" "$key_file"
	printf 'server {\n\tlisten 443 ssl;\n\tserver_name other.localhost;\n\tssl_certificate %s;\n\tssl_certificate_key %s;\n\treturn 200 "other site\\n";\n}\n' \
		"$certificate" "$key_file" | sudo tee /etc/nginx/conf.d/e2e-site.conf >/dev/null
	sudo systemctl restart nginx || fail "nginx does not start"

	proxy_authority
	selinux_enforcing || echo "e2e: skipped the SELinux checks, SELinux does not enforce"
	connect_switch_is off "before the setup"
	before=$(nginx_sum)
	set -- "$domain" --certificate "$certificate" --key "$key_file"
	expect_fail sudo "$system_qrelay" server setup "$@" </dev/null
	[ ! -e /var/lib/qrelay-server ] || fail "a server exists without a confirmation"
	connect_preview "$@"
	[ "$(nginx_sum)" = "$before" ] || fail "the configuration of nginx changed without a confirmation"

	firewall_close
	out=$(sudo "$system_qrelay" --output json server setup "$@" --yes) || {
		sudo journalctl --no-pager -n 30 -u nginx -u qrelay-server >&2
		ps -C nginx -o pid,uid,comm,cgroup,args >&2 || :
		sudo ss -H -ltnp 'sport = :443' >&2 || :
		fail "the server was not set up: $out"
	}
	case $out in *'"address":"https://relay.localhost"'*) ;; *) fail "unexpected answer of the setup: $out" ;; esac
	firewall_reported "$out"
	connect_switch_is on "after the setup"
	proxy_other || fail "the other site is gone"
	out=$("$system_qrelay" --output json status) || fail "qrelay status exited non-zero"
	case $out in *'"domain":"relay.localhost","port_443":"proxy","proxy":"nginx","listen":"127.0.0.1:'*) ;; *) fail "the status does not tell the route: $out" ;; esac

	proxy_client
	proxy_switch

	node_stop client-a
	sudo "$system_qrelay" service remove server || fail "the server was not removed"
	[ "$(nginx_sum)" = "$before" ] || fail "something is left in the configuration of nginx"
	sudo test ! -e /etc/qrelay-server/server.json || fail "the configuration of the server is left"
	[ ! -e "$proxy_socket" ] || fail "the socket of port 443 is left"
	connect_switch_is off "after the removal"
	proxy_other || fail "the other site is gone after the removal"
	sudo rm -rf "$proxy_standin" /etc/nginx/conf.d/e2e-site.conf /etc/nginx/e2e
}

nginx_sum() { sudo find /etc/nginx -type f -exec sha256sum {} + | sort | sha256sum; }

firewall_running() { command -v firewall-cmd >/dev/null 2>&1 && [ "$(sudo firewall-cmd --state 2>/dev/null)" = running ]; }

firewall_config() {
	sudo firewall-cmd --list-all-zones
	sudo firewall-cmd --permanent --list-all-zones
}

# firewall_close closes the ports of a web server until firewall_reported, which checks that the setup named them and
# changed nothing.
firewall_close() {
	firewall_running || {
		echo "e2e: skipped the firewalld checks, firewalld does not run"
		return 0
	}
	sudo firewall-cmd --quiet --remove-service=http --remove-service=https || fail "the firewall was not closed"
	firewall_before=$(firewall_config)
}

# firewall_reported <answer of the setup>
firewall_reported() {
	if ! firewall_running; then
		case $1 in *warning*) fail "the setup could not check the route: $1" ;; esac
		return 0
	fi
	case $1 in
	*'"warning":'*'firewalld blocks ports 80 and 443'*'firewall-cmd --permanent'*'--add-service=https'*'firewall-cmd --reload'*) ;;
	*) fail "the setup does not tell about the closed firewall: $1" ;;
	esac
	[ "$(firewall_config)" = "$firewall_before" ] || fail "the setup changed the firewall"
	sudo firewall-cmd --quiet --reload || fail "the firewall was not opened again"
}
