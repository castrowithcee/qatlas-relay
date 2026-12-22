# shares-release: a share that the last published release made works unchanged after the client was updated.
section_shares_release() {
	release_fetch
	relay_setup
	service_addr=127.0.0.1:$(free_ports 1)
	node_start echo "$standin" echo "$service_addr"
	wait_for 30 "the service on $service_addr" port_open "$service_addr"

	# The client of the release shares the service before it joins, then this build takes over its state.
	node_start client-b "$released" service run client --mode user
	wait_for 30 "the released client" node_run client-b "$released" share list
	node_run client-b "$released" share add echo "$service_addr" || fail "the release did not share echo"
	node_stop client-b
	relay_client client-b
	wait_for 30 "the updated client" node_run client-b "$qrelay" share list
	out=$(node_run client-b "$qrelay" --output json share list) || fail "qrelay share list exited non-zero"
	case $out in *"\"name\":\"echo\",\"target\":\"$service_addr\""*) ;; *) fail "the share changed with the update: $out" ;; esac
	node_stop client-b

	for client in client-a client-b; do
		client_key=$(relay_join "$client")
		relay_admit "$client" "$client_key"
	done
	relay_server
	for client in client-a client-b; do relay_client "$client"; done
	for client in client-a client-b; do wait_for 30 "$client to connect" client_is "$client" connected; done
	wait_for 30 "the server to learn the name" server_services_are 'client-b echo'
	contact=$(node_run client-a "$qrelay" --output json contact | json_field contact)
	node_run client-b "$qrelay" right give echo "$contact" || fail "client-b gave no right"
	wait_for 30 "the right to arrive" ports_open_echo
	address=$(printf '%s' "$out" | json_field address)
	ports_answers || fail "the shared service does not answer after the update: $(ports_listed)"
	node_run client-a "$qrelay" port close "${address##*:}" || fail "the port was not closed"
	node_stop echo
	relay_stop
}

# release_fetch downloads the program of the newest version tag, which is the last published release, into released.
release_fetch() {
	repository=https://github.com/castrowithcee/qatlas-relay
	tag=$(git -c versionsort.suffix=-rc ls-remote --tags --refs --sort=-v:refname "$repository.git" 'v*' |
		sed -n '1s|.*refs/tags/||p')
	[ -n "$tag" ] || fail "no release tag"
	mkdir -p "$work/released"
	kind=tar.gz
	if [ "$system" = windows ]; then kind=zip; fi
	archive=$work/released/qrelay.$kind
	curl -fsSL --retry 3 -o "$archive" "$repository/releases/download/$tag/qrelay_${tag}_$(go env GOOS)_$(go env GOARCH).$kind" ||
		fail "the release $tag could not be downloaded"
	if [ "$system" = windows ]; then
		unzip -q "$archive" bin/qrelay.exe -d "$work/released"
	else
		tar -xzf "$archive" -C "$work/released" bin/qrelay
	fi
	released=$work/released/bin/qrelay$exe
	[ "$("$released" version)" = "qrelay $tag" ] || fail "$released is not the release $tag"
}
