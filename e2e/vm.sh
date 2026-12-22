#!/bin/sh
# Runs scenario sections in a Rocky Linux virtual machine with SELinux enforcing, on an Ubuntu CI runner.
# Usage: e2e/vm.sh <9|10> [section...]   none named runs the sections of scenario_rhel in sections.sh.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)

die() {
	printf 'e2e/vm: %s\n' "$*" >&2
	exit 1
}

case ${1:-} in
9)
	release=9.9
	sha256=4f88f4209de50813d8054ab97309e7169a580206a0c4ea04f375d36c4846d50e
	;;
10)
	release=10.3
	sha256=68eae06d402c8b19e7dca06e85bdc43a3476089afa3ee20d93d0d43cf9871e9e
	;;
*) die "usage: e2e/vm.sh <9|10> [section...]" ;;
esac
major=$1
shift

[ "${CI:-}" = true ] || die "changes the runner and runs only in CI"
if [ $# -eq 0 ]; then
	# shellcheck source=sections.sh
	. "$here/sections.sh"
	set -- $scenario_rhel
fi
# The names end up in a command line of the machine.
for name in "$@"; do
	case $name in '' | *[!a-z0-9-]*) die "bad section name \"$name\"" ;; esac
done

# No fallback to emulation: it is too slow for the deadlines of the sections.
[ -e /dev/kvm ] || die "this runner has no /dev/kvm"
[ -r /dev/kvm ] && [ -w /dev/kvm ] || sudo chmod 666 /dev/kvm

if ! command -v qemu-system-x86_64 >/dev/null || ! command -v cloud-localds >/dev/null; then
	sudo apt-get update -q -o Dir::Etc::sourcelist=/etc/apt/sources.list.d/ubuntu.sources -o Dir::Etc::sourceparts=-
	sudo apt-get install -y -q qemu-system-x86 qemu-utils cloud-image-utils
fi

# The image of one minor release. It moves to the vault once a newer one is out.
image=Rocky-$major-GenericCloud-Base-$release-20261112.0.x86_64.qcow2
cache=${XDG_CACHE_HOME:-$HOME/.cache}/qrelay-vm
mkdir -p "$cache"
if ! printf '%s  %s\n' "$sha256" "$cache/$image" | sha256sum -c --status 2>/dev/null; then
	curl -fsSL --retry 3 -o "$cache/$image.part" "https://dl.rockylinux.org/pub/rocky/$major/images/x86_64/$image" ||
		curl -fsSL --retry 3 -o "$cache/$image.part" "https://dl.rockylinux.org/vault/rocky/$release/images/x86_64/$image" ||
		die "cannot download $image"
	printf '%s  %s\n' "$sha256" "$cache/$image.part" | sha256sum -c --status || die "$image has the wrong checksum"
	mv "$cache/$image.part" "$cache/$image"
fi

work=$(mktemp -d "${RUNNER_TEMP:-/tmp}/qrelay-vm.XXXXXX")
cleanup() {
	if [ -f "$work/qemu.pid" ]; then kill "$(cat "$work/qemu.pid")" 2>/dev/null || :; fi
	rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

ssh-keygen -q -t ed25519 -N '' -f "$work/key"
cat >"$work/user-data" <<USERDATA
#cloud-config
users:
  - name: ci
    shell: /bin/bash
    sudo: "ALL=(ALL) NOPASSWD:ALL"
    ssh_authorized_keys:
      - $(cat "$work/key.pub")
USERDATA
printf 'instance-id: qrelay-e2e\nlocal-hostname: qrelay-e2e\n' >"$work/meta-data"
cloud-localds "$work/seed.img" "$work/user-data" "$work/meta-data"
qemu-img create -q -f qcow2 -F qcow2 -b "$cache/$image" "$work/disk.qcow2" 20G

port=$(python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')
# Rocky 10 needs the x86-64-v3 level, which only the CPU of the host gives.
qemu-system-x86_64 -enable-kvm -machine q35 -cpu host -smp "$(nproc)" -m 8G \
	-drive "file=$work/disk.qcow2,if=virtio" -drive "file=$work/seed.img,if=virtio,format=raw" \
	-netdev "user,id=net0,hostfwd=tcp:127.0.0.1:$port-:22" -device virtio-net-pci,netdev=net0 \
	-display none -monitor none -serial "file:$work/console.log" -daemonize -pidfile "$work/qemu.pid"

vm() {
	ssh -i "$work/key" -p "$port" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR \
		-o ConnectTimeout=5 -o ServerAliveInterval=15 -o ServerAliveCountMax=8 ci@127.0.0.1 "$@"
}

deadline=$(($(date +%s) + 300))
until vm true </dev/null 2>/dev/null; do
	if [ "$(date +%s)" -ge "$deadline" ]; then
		tail -n 60 "$work/console.log" >&2
		die "the machine does not answer"
	fi
	sleep 3
done
# Exit code 2 is done with warnings.
vm 'sudo cloud-init status --wait >/dev/null || [ $? -eq 2 ]' </dev/null || die "cloud-init failed"

enforcing() { [ "$(vm getenforce </dev/null)" = Enforcing ]; }
enforcing || die "SELinux of the machine does not enforce"

# The release of Traefik that the section install serves instead of its vendor, kept beside the image.
traefik=traefik_v3.8.3_linux_amd64.tar.gz
traefik_sha256=363fd1d499dd6a17b9acab8650a254f9d3581f115c0d46c8f6ad21fc98743cd1
if ! printf '%s  %s\n' "$traefik_sha256" "$cache/$traefik" | sha256sum -c --status 2>/dev/null; then
	curl -fsSL --retry 3 -o "$cache/$traefik.part" "https://github.com/traefik/traefik/releases/download/v3.8.3/$traefik" ||
		die "cannot download $traefik"
	printf '%s  %s\n' "$traefik_sha256" "$cache/$traefik.part" | sha256sum -c --status || die "$traefik has the wrong checksum"
	mv "$cache/$traefik.part" "$cache/$traefik"
fi
vm "sudo mkdir -p /var/cache/qrelay-e2e && sudo tee /var/cache/qrelay-e2e/$traefik >/dev/null" <"$cache/$traefik"

# Caddy comes from EPEL. It needs semanage before its installation to label /usr/bin/caddy as httpd_exec_t. Its package
# also lets the web servers connect anywhere, which a RHEL system does not do by default, so that is taken back.
vm 'set -e
sudo dnf install -y -q createrepo_c diffutils findutils firewalld gnupg2 gzip hostname iproute nginx openssl \
	policycoreutils policycoreutils-python-utils procps-ng python3 rpm-build rpm-sign tar util-linux /usr/bin/script epel-release
sudo dnf install -y -q caddy
sudo setsebool -P httpd_can_network_connect off
sudo systemctl enable --quiet --now firewalld
sudo firewall-cmd --quiet --permanent --add-service=http --add-service=https
sudo firewall-cmd --quiet --reload' </dev/null || die "cannot install the packages"

# The toolchain, the modules and the source go in, so the sections need no network.
(cd "$root" && go mod download)
tar -C "$(go env GOROOT)" -cf - . | vm 'sudo mkdir -p /usr/local/go && sudo tar -C /usr/local/go -xf -'
tar -C "$(go env GOMODCACHE)" -cf - . | vm 'mkdir -p go/pkg/mod && tar -C go/pkg/mod -xf -'
tar -C "$root" --exclude=.git -cf - . | vm 'mkdir -p src && tar -C src -xf -'

status=0
vm "cd src && env PATH=\$PATH:/usr/local/go/bin CI=true TEST_TIME_SCALE=${TEST_TIME_SCALE:-4} TEST_KIND=e2e \
TEST_SLOTS=1 TEST_JOBS=4 scripts/test-run e2e/run.sh $*" </dev/null || status=$?
if ! enforcing; then
	echo "e2e/vm: SELinux does not enforce after the sections" >&2
	[ "$status" -ne 0 ] || status=1
fi
if [ "$status" -ne 0 ]; then
	echo "e2e/vm: SELinux denials:" >&2
	vm 'sudo ausearch -m avc,user_avc -ts boot 2>&1 | tail -n 40' </dev/null >&2 || :
	echo "e2e/vm: journal:" >&2
	vm 'sudo journalctl --no-pager -n 60 -u qrelay -u qrelay-server -u qrelay-server.socket -u qrelay-update -u caddy -u nginx' </dev/null >&2 || :
fi
exit "$status"
