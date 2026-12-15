package service

import (
	"os/exec"
	"testing"
)

func TestAccessListCounts(t *testing.T) {
	const file = "drwxr-xr-x+ 3 0  0  96 Jan  1 00:00 /usr/local/bin\n"
	for entries, want := range map[string]bool{
		"":                                     false,
		" 0: group:everyone deny delete\n":     false,
		" 0: user:someone allow list,search\n": false,
		" 0: user:someone inherited allow add_file,delete_child\n":       true,
		" 0: group:everyone deny delete\n 1: user:someone allow write\n": true,
	} {
		if got := aclOpens(file + entries); got != want {
			t.Errorf("%q: got %v", entries, got)
		}
	}
	dir := t.TempDir()
	if opens, err := accessListOpens(dir, 0o755); opens || err != nil {
		t.Fatalf("got %v without a list, err %v", opens, err)
	}
	if out, err := exec.Command("/bin/chmod", "+a", "everyone allow add_file", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if opens, err := accessListOpens(dir, 0o755); !opens || err != nil {
		t.Fatalf("got %v with a list, err %v", opens, err)
	}
}
