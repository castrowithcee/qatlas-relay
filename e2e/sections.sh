# Register of the scenario sections, sourced by run.sh. Each line is "<section>: <needed sections>"; a needed
# section must be listed before the one that needs it. The section "a-b" is the function section_a_b in
# sections/a-b.sh.
scenario_register='
basics:
harness:
connect: harness
shares: harness
relay: shares
access: relay
ssh: relay
ports: relay
shares-release: ports
release-mix: ports
history-release: ports
leave: shares
join: harness
move: connect
service:
local-users: relay
proxy:
nginx:
update:
update-service: update
auto-update: update
user-client:
switch:
history: harness
install:
'

# The sections that also run on RHEL and related systems, in a virtual machine of vm.sh; the sections they need come
# with them. It lists those of the server, its move and updates, the installation of a proxy, and the client as a
# system service.
scenario_rhel='service proxy nginx switch local-users update-service auto-update move install'

for f in "$(dirname "$0")"/sections/*.sh; do . "$f"; done

# sections_select prints the sections to run in register order: the named ones and everything they need, or all.
sections_select() {
	sel=' '
	if [ $# -eq 0 ]; then set -- $(printf '%s\n' "$scenario_register" | sed -n 's/^\([a-z0-9-]*\):.*/\1/p'); fi
	for s in "$@"; do sections_add "$s" || return 1; done
	printf '%s\n' "$scenario_register" | sed -n 's/^\([a-z0-9-]*\):.*/\1/p' | while read -r s; do
		case $sel in *" $s "*) printf '%s ' "$s" ;; esac
	done
}

sections_add() {
	case $1 in '' | *[!a-z0-9-]*) printf 'e2e: bad section name "%s"\n' "$1" >&2; return 1 ;; esac
	case $sel in *" $1 "*) return 0 ;; esac
	line=$(printf '%s\n' "$scenario_register" | grep "^$1:") || {
		printf 'e2e: unknown section "%s"\n' "$1" >&2
		return 1
	}
	sel="$sel$1 "
	for n in ${line#*:}; do sections_add "$n" || return 1; done
}
