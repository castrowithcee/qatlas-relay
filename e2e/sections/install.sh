# install: where no reverse proxy runs, the setup installs Caddy and then Traefik on RHEL and related systems with
# SELinux enforcing: the preview, a failure that leaves nothing behind, the setup and the removal. The vendors are
# played on this machine: a signed package source built here with a stand-in for Caddy and a key of the test, and the
# releases of Traefik with the program that vm.sh brought. It uses the helpers of the section proxy and runs last, as
# it removes the Caddy of the machine. Changes the system itself, so it runs only on a CI machine under RHEL.
section_install() {
	if [ "$system" != linux ] || ! grep -Eq '^ID(_LIKE)?=.*(rhel|centos|rocky|almalinux)' /etc/os-release; then
		echo "e2e: skipped, the section runs only on RHEL and related systems"
		return 0
	fi
	system_only_ci install
	selinux_enforcing || fail "SELinux does not enforce"
	major=$(. /etc/os-release && echo "${VERSION_ID%%.*}")
	vendor=$work/vendor
	mkdir -p "$vendor/www"

	install_caddy_stand_in
	install_vendors
	install_qrelay
	proxy_network
	install_network

	install_caddy
	install_traefik

	sudo systemctl stop qrelay-e2e-vendor
	for unit in $proxy_units traefik.service; do sudo rm -rf "/etc/systemd/system/$unit.d"; done
	sudo systemctl daemon-reload
	sudo ip netns delete "${proxy_netns##*/}"
	sudo sed -i '/ # qrelay-e2e$/d' /etc/hosts
	sudo rm /etc/pki/ca-trust/source/anchors/qrelay-e2e.crt
	sudo update-ca-trust
	system_remove
}

# install_caddy_stand_in packs the Caddy of the machine again, with the effects of the package of its vendor on the
# user, the SELinux switch and the policy, and removes the original.
install_caddy_stand_in() {
	top=$work/rpm
	mkdir -p "$top/SOURCES" "$vendor/www/results/@caddy/caddy/epel-$major-x86_64"
	cp /usr/bin/caddy /usr/lib/systemd/system/caddy.service /etc/caddy/Caddyfile "$top/SOURCES/"
	cat >"$top/caddy.spec" <<'SPEC'
%global debug_package %{nil}
%global __os_install_post %{nil}
Name: caddy
Version: 2.99.0
Release: 1
Summary: Stand-in for the package of the vendor
License: Apache-2.0
AutoReqProv: no
%description
Stand-in.
%install
install -D -m 0755 %{_sourcedir}/caddy %{buildroot}/usr/bin/caddy
install -D -m 0644 %{_sourcedir}/caddy.service %{buildroot}/usr/lib/systemd/system/caddy.service
install -D -m 0644 %{_sourcedir}/Caddyfile %{buildroot}/etc/caddy/Caddyfile
install -d %{buildroot}/var/lib/caddy
%pre
getent group caddy >/dev/null || groupadd -r caddy
getent passwd caddy >/dev/null || useradd -r -g caddy -d /var/lib/caddy -s /sbin/nologin caddy
%post
systemctl daemon-reload
setsebool -P httpd_can_network_connect on
semanage fcontext --add --type httpd_exec_t /usr/bin/caddy 2>/dev/null || :
semanage fcontext --add --type httpd_config_t '/etc/caddy(/.*)?' 2>/dev/null || :
semanage fcontext --add --type httpd_var_lib_t '/var/lib/caddy(/.*)?' 2>/dev/null || :
restorecon -r /usr/bin/caddy /etc/caddy /var/lib/caddy || :
semanage port --add --type http_port_t --proto udp 80 2>/dev/null || :
semanage port --add --type http_port_t --proto udp 443 2>/dev/null || :
semanage port --add --type http_port_t --proto tcp 2019 2>/dev/null || :
%preun
if [ $1 -eq 0 ]; then systemctl disable --quiet --now caddy.service || :; fi
%postun
if [ $1 -eq 0 ]; then
	setsebool -P httpd_can_network_connect off
	semanage fcontext --delete --type httpd_exec_t /usr/bin/caddy 2>/dev/null || :
	semanage fcontext --delete --type httpd_config_t '/etc/caddy(/.*)?' 2>/dev/null || :
	semanage fcontext --delete --type httpd_var_lib_t '/var/lib/caddy(/.*)?' 2>/dev/null || :
	semanage port --delete --type http_port_t --proto udp 80 2>/dev/null || :
	semanage port --delete --type http_port_t --proto udp 443 2>/dev/null || :
	semanage port --delete --type http_port_t --proto tcp 2019 2>/dev/null || :
	systemctl daemon-reload
fi
%files
/usr/bin/caddy
/usr/lib/systemd/system/caddy.service
%dir /etc/caddy
%config(noreplace) /etc/caddy/Caddyfile
%dir %attr(0750,caddy,caddy) /var/lib/caddy
SPEC
	rpmbuild --quiet --define "_topdir $top" -bb "$top/caddy.spec" || fail "the package was not built"

	export GNUPGHOME=$work/gnupg
	mkdir -m 0700 "$GNUPGHOME"
	gpg --batch --quiet --pinentry-mode loopback --passphrase '' --quick-generate-key 'qrelay e2e <e2e@example.invalid>' rsa3072 sign never || fail "no key for the package"
	gpg --batch --armor --export >"$vendor/key.asc"
	test_key=gpg-pubkey-$(gpg --batch --with-colons --list-keys | awk -F: '$1 == "pub" { print tolower(substr($5, 9)); exit }')
	rpmsign --define "_gpg_name e2e@example.invalid" --addsign "$top"/RPMS/*/caddy-*.rpm >/dev/null || fail "the package was not signed"
	gpgconf --kill all
	unset GNUPGHOME
	repo=$vendor/www/results/@caddy/caddy/epel-$major-x86_64
	cp "$top"/RPMS/*/caddy-*.rpm "$repo/"
	createrepo_c --quiet "$repo" || fail "no package source"

	sudo dnf remove -y -q --disablerepo='*' caddy || fail "the Caddy of EPEL was not removed"
	sudo rm -rf /etc/caddy /var/lib/caddy
	if id caddy >/dev/null 2>&1; then sudo userdel caddy; fi
	if getent group caddy >/dev/null; then sudo groupdel caddy; fi
}

# install_vendors serves the source of Caddy and the releases of Traefik under their names, with a certificate of an
# authority that the machine trusts, on an address that the network of the section reaches.
vendor_ip=10.213.0.1
copr_repo='/etc/yum.repos.d/_copr:copr.fedorainfracloud.org:group_caddy:caddy.repo'
install_vendors() {
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj /CN=qrelay-e2e-ca \
		-keyout "$vendor/ca.key" -out "$vendor/ca.crt" 2>/dev/null || fail "no authority for the vendors"
	openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj /CN=vendors \
		-CA "$vendor/ca.crt" -CAkey "$vendor/ca.key" -addext basicConstraints=CA:FALSE \
		-addext "subjectAltName=DNS:download.copr.fedorainfracloud.org,DNS:github.com" \
		-keyout "$vendor/tls.key" -out "$vendor/tls.crt" 2>/dev/null || fail "no certificate for the vendors"
	sudo install -m 0644 "$vendor/ca.crt" /etc/pki/ca-trust/source/anchors/qrelay-e2e.crt
	sudo update-ca-trust

	set -- /var/cache/qrelay-e2e/traefik_v*_linux_amd64.tar.gz
	[ -f "$1" ] || fail "vm.sh brought no release of Traefik"
	name=${1##*/}
	traefik_version=${name#traefik_}
	traefik_version=${traefik_version%_linux_amd64.tar.gz}
	release=$vendor/www/traefik/traefik/releases/download/$traefik_version
	mkdir -p "$release"
	cp "$1" "$release/"
	(cd "$release" && sha256sum "$name" >"traefik_${traefik_version}_checksums.txt")

	cat >"$vendor/serve.py" <<'PY'
import functools, http.server, ssl, sys

root, ip, version = sys.argv[1:4]


class Handler(http.server.SimpleHTTPRequestHandler):
    def send_head(self):
        if self.path == "/traefik/traefik/releases/latest":
            self.send_response(302)
            self.send_header("Location", "/traefik/traefik/releases/tag/" + version)
            self.send_header("Content-Length", "0")
            self.end_headers()
            return None
        return super().send_head()


context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
context.load_cert_chain(sys.argv[4], sys.argv[5])
server = http.server.ThreadingHTTPServer((ip, 443), functools.partial(Handler, directory=root))
server.socket = context.wrap_socket(server.socket, server_side=True)
server.serve_forever()
PY
}

# install_qrelay builds qrelay with the key of the test instead of the key of the vendor, from a copy of the source.
install_qrelay() {
	src=$work/installsrc
	mkdir -p "$src"
	tar -C "$root" --exclude=.git -cf - . | tar -C "$src" -xf -
	cp "$vendor/key.asc" "$src/internal/core/proxy/caddy-copr.asc"
	sed -i "s/gpg-pubkey-d605147e/$test_key/" "$src/internal/core/proxy/install_dnf.go"
	(cd "$src" && node_run builder go build -o "$work/qrelay-install" .) || fail "qrelay with the test key was not built"
	sudo install -m 0755 "$work/qrelay-install" "$system_qrelay"
}

# install_network joins the network of the section, which reaches nothing else, with the server of the vendors.
install_network() {
	ns=${proxy_netns##*/}
	sudo ip link add qe2e0 type veth peer name qe2e1 || fail "no link to the vendors"
	sudo ip link set qe2e1 netns "$ns"
	sudo ip addr add "$vendor_ip/30" dev qe2e0
	sudo ip link set qe2e0 up
	sudo ip -n "$ns" addr add 10.213.0.2/30 dev qe2e1
	sudo ip -n "$ns" link set qe2e1 up
	sudo mkdir -p /etc/systemd/system/traefik.service.d
	printf '[Service]\nNetworkNamespacePath=%s\n' "$proxy_netns" | sudo tee /etc/systemd/system/traefik.service.d/network.conf >/dev/null

	printf '%s download.copr.fedorainfracloud.org github.com # qrelay-e2e\n127.0.0.1 relay.localhost # qrelay-e2e\n' "$vendor_ip" |
		sudo tee -a /etc/hosts >/dev/null
	sudo systemd-run --quiet --collect --unit=qrelay-e2e-vendor python3 -I "$vendor/serve.py" "$vendor/www" "$vendor_ip" \
		"$traefik_version" "$vendor/tls.crt" "$vendor/tls.key" || fail "the vendors do not run"
	wait_for 30 "the server of the vendors" curl -fsS --noproxy '*' --cacert "$vendor/ca.crt" -o /dev/null \
		"https://github.com/traefik/traefik/releases/download/$traefik_version/traefik_${traefik_version}_checksums.txt"
}

# install_run runs qrelay in the network of the section with administrator rights. ip netns exec would hide SELinux.
install_run() { sudo nsenter --net="$proxy_netns" "$system_qrelay" "$@"; }

# install_preview <caddy|traefik> <texts...> answers no to the setup and checks that its question has the texts.
install_preview() {
	kind=$1
	shift
	out=$(printf 'n\n' | sudo script -qec "nsenter --net=$proxy_netns $system_qrelay server setup relay.localhost --install $kind" /dev/null) &&
		fail "a declined setup succeeded"
	for text in "$@"; do
		case $out in *"$text"*) ;; *) fail "the preview of $kind misses $text: $out" ;; esac
	done
	sudo test ! -e /etc/qrelay-server/server.json || fail "a declined setup set the server up"
}

# install_state is what an installation may change, to see that nothing is left.
install_state() {
	getent passwd caddy traefik || :
	getent group caddy traefik || :
	rpm -qa 'gpg-pubkey*' | sort
	rpm -q caddy || :
	sudo ls -d /etc/caddy /var/lib/caddy /etc/traefik /var/lib/traefik /usr/local/bin/traefik /etc/systemd/system/traefik.service 2>/dev/null || :
	ls /etc/yum.repos.d /etc/pki/rpm-gpg
	sudo getsebool httpd_can_network_connect
}

# install_fails <caddy|traefik> makes the service of the proxy fail to start and checks that nothing is left.
install_fails() {
	dir=/etc/systemd/system/$1.service.d
	sudo mkdir -p "$dir"
	printf '[Service]\nExecStartPre=/bin/false\n' | sudo tee "$dir/e2e-fail.conf" >/dev/null
	sudo systemctl daemon-reload
	before=$(install_state)
	out=$(install_run server setup relay.localhost --install "$1" --yes 2>&1) && fail "$1 was installed although it does not start"
	case $out in *"$1 was not installed"*) ;; *) fail "unexpected failure of $1: $out" ;; esac
	case $out in *"failed as well"*) fail "the way back of $1 failed: $out" ;; esac
	after=$(install_state)
	[ "$after" = "$before" ] || fail "$1 left something: before $before, after $after"
	sudo rm "$dir/e2e-fail.conf"
	sudo systemctl daemon-reload
	sudo systemctl reset-failed "$1.service" 2>/dev/null || :
}

# install_setup <caddy|traefik> sets the server up and checks that the route works through the installed proxy.
install_setup() {
	out=$(install_run --output json server setup relay.localhost --install "$1" --yes) || {
		sudo journalctl --no-pager -n 40 -u "$1" -u qrelay-server -u qrelay-e2e-vendor >&2
		fail "the server was not set up with $1: $out"
	}
	case $out in *warning*) fail "the setup could not check the route through $1: $out" ;; *'"proxy":"'"$1"'"'*) ;; *) fail "unexpected answer of the setup: $out" ;; esac
	systemctl is-active --quiet "$1" || fail "$1 does not run"
	selinux_enforcing || fail "SELinux does not enforce"
}

# install_removed <caddy|traefik> removes the relay; the proxy stays.
install_removed() {
	install_run service remove server || fail "the server behind $1 was not removed"
	systemctl is-active --quiet "$1" || fail "$1 went with the relay"
}

install_caddy() {
	install_preview caddy "$copr_repo" /etc/pki/rpm-gpg/RPM-GPG-KEY-caddy-stable "setsebool -P httpd_can_network_connect on"
	# The package turns the switch off when it goes, and the way back keeps the value of the administrator.
	sudo setsebool -P httpd_can_network_connect on
	install_fails caddy
	sudo setsebool -P httpd_can_network_connect off
	install_fails caddy

	install_setup caddy
	connect_switch_is on "after the installation of Caddy"
	install_removed caddy
	connect_switch_is on "after the removal of the relay, as the package holds it"

	sudo dnf remove -y -q --disablerepo='*' caddy || fail "Caddy was not removed"
	sudo rm -rf /etc/caddy /var/lib/caddy "$copr_repo" /etc/pki/rpm-gpg/RPM-GPG-KEY-caddy-stable
	sudo rpm -e "$test_key"
	if id caddy >/dev/null 2>&1; then sudo userdel caddy; fi
}

install_traefik() {
	install_preview traefik /etc/traefik/traefik.yml /etc/systemd/system/traefik.service
	install_fails traefik
	install_setup traefik
	connect_switch_is off "with Traefik"
	install_removed traefik

	sudo systemctl disable --quiet --now traefik
	sudo rm -rf /etc/traefik /var/lib/traefik /usr/local/bin/traefik /etc/systemd/system/traefik.service
	sudo userdel traefik
}
