# ssh: SSH reaches a real SSH server on another client through "qrelay connect" as its ProxyCommand, but only with a
# right. Both clients are those of the signed-in user.
section_ssh() {
	relay_start
	ssh_dir=$work/ssh
	mkdir -p "$ssh_dir" "$work/nodes/ssh"
	# What the commands of the section are for the shell of the SSH server.
	ssh_server_dir=$ssh_dir ssh_connection='echo "$SSH_CONNECTION"'
	if [ "$system" = windows ]; then
		# The SSH programs of Git take only paths that begin with a slash. Git brings no SSH server: that one is part of
		# Windows, knows only paths of Windows and runs commands with cmd.exe.
		ssh_dir=$(cygpath -u "$ssh_dir")
		ssh_connection='echo %SSH_CONNECTION%'
	fi
	ssh_server_start
	ssh_client_config

	node_run client-b "$qrelay" share add ssh "$ssh_addr" || fail "ssh was not shared"
	wait_for 30 "the server to learn the name" server_services_are 'client-b ssh'
	ssh_refused || fail "the refusal said: $(cat "$ssh_dir/refusal")"
	out=$(node_run client-a "$qrelay" --output json contact) || fail "client-a has no contact text"
	contact=$(printf '%s' "$out" | json_field contact | tr -d '\r')
	out=$(node_run client-b "$qrelay" --output json right give ssh "$contact") || fail "client-b gave no right"
	right=$(printf '%s' "$out" | json_field id | tr -d '\r')
	wait_for 30 "SSH through the relay" ssh_tower 'exit 0'

	[ "$(ssh_tower "$ssh_connection" | tr -d '\r' | cut -d' ' -f4)" = "${ssh_addr#*:}" ] || fail "SSH did not reach the server on $ssh_addr"
	head -c 3000000 "$qrelay" >"$ssh_dir/data"
	if [ "$system" = windows ]; then
		ssh_data_windows
	else
		ssh_tower cat <"$ssh_dir/data" >"$ssh_dir/copy" || fail "SSH passed no data"
		cmp "$ssh_dir/data" "$ssh_dir/copy" || fail "SSH changed the data"
	fi
	ssh_status=0
	ssh_tower 'exit 7' || ssh_status=$?
	[ "$ssh_status" = 7 ] || fail "SSH returned $ssh_status instead of 7"

	node_run client-b "$qrelay" right revoke "$right" || fail "the right was not taken back"
	wait_for 30 "client-a to learn that the right ended" ssh_refused
	node_stop sshd
	relay_stop
}

# ssh_data_windows passes data each way over SSH, and both ways at once through the ProxyCommand alone: the SSH server of
# Windows hangs when a command answers that much while it still reads, also without the relay.
ssh_data_windows() {
	ssh_cat="\"$(cygpath -w /usr/bin/cat.exe)\""
	ssh_files=$(cygpath -w "$ssh_server_dir")
	ssh_tower "$ssh_cat >\"$ssh_files\\sent\"" <"$ssh_dir/data" || fail "SSH sent no data"
	cmp "$ssh_dir/data" "$ssh_dir/sent" || fail "SSH changed the data it sent"
	ssh_tower "$ssh_cat \"$ssh_files\\data\"" >"$ssh_dir/copy" || fail "SSH fetched no data"
	cmp "$ssh_dir/data" "$ssh_dir/copy" || fail "SSH changed the data it fetched"

	echo_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$echo_addr"
	wait_for 30 "the service on $echo_addr" port_open "$echo_addr"
	node_run client-b "$qrelay" share add echo "$echo_addr" || fail "echo was not shared"
	node_run client-b "$qrelay" right give echo "$contact" >/dev/null || fail "client-b gave no right to echo"
	wait_for 30 "the right to echo" ssh_echo /dev/null
	ssh_echo "$ssh_dir/data" >"$ssh_dir/copy" || fail "the ProxyCommand passed no data"
	cmp "$ssh_dir/data" "$ssh_dir/copy" || fail "the ProxyCommand changed the data"
	node_stop echo
}

ssh_echo() { node_run client-a "$qrelay" connect echo client-b client-b <"$1"; }

# ssh_server_start starts an SSH server for this account alone, at ssh_addr, and lets the key of the section in.
ssh_server_start() {
	sshd=$(PATH="$PATH:/usr/sbin:/usr/bin" command -v sshd) || fail "this machine has no SSH server"
	ssh-keygen -q -t ed25519 -N '' -C test -f "$ssh_dir/host" || fail "no key for the SSH server"
	ssh-keygen -q -t ed25519 -N '' -C test -f "$ssh_dir/user" || fail "no key for the SSH client"
	cp "$ssh_dir/user.pub" "$ssh_dir/authorized"
	ssh_addr=127.0.0.1:$(free_ports 1 | tr -d '\r')
	cat >"$ssh_dir/sshd_config" <<EOF
ListenAddress $ssh_addr
HostKey $ssh_server_dir/host
AuthorizedKeysFile $ssh_server_dir/authorized
PidFile none
StrictModes no
PasswordAuthentication no
KbdInteractiveAuthentication no
LogLevel VERBOSE
EOF
	node_start sshd "$sshd" -D -e -f "$ssh_server_dir/sshd_config"
	wait_for 30 "the SSH server on $ssh_addr" port_open "$ssh_addr"
}

# ssh_client_config writes the entry that the help shows, with the files of the section.
ssh_client_config() {
	printf 'tower %s\n' "$(cat "$ssh_dir/host.pub")" >"$ssh_dir/known"
	cat >"$ssh_dir/config" <<EOF
Host tower
  ProxyCommand "$qrelay" connect ssh client-b client-b
  User $(id -un)
  IdentityFile $ssh_dir/user
  IdentitiesOnly yes
  UserKnownHostsFile $ssh_dir/known
  GlobalKnownHostsFile none
  StrictHostKeyChecking yes
  BatchMode yes
EOF
}

# ssh_tower runs a command over SSH. What SSH itself says goes to a log that a failed run shows.
ssh_tower() { node_run client-a ssh -E "$work/nodes/ssh/log" -F "$ssh_dir/config" tower "$@"; }

# ssh_refused reports whether SSH fails because client-a has no right.
ssh_refused() {
	if ssh_tower 'exit 0' >"$ssh_dir/refusal" 2>&1 </dev/null; then return 1; fi
	grep -q 'no right to' "$ssh_dir/refusal" || return 1
}
