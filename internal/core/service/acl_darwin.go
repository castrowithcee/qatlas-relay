package service

import (
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
)

// accessListOpens reports whether an access list lets others change path. Only ls shows it without cgo.
func accessListOpens(path string, _ fs.FileMode) (bool, error) {
	out, err := exec.Command("/bin/ls", "-lden", path).Output()
	if err != nil {
		return false, fmt.Errorf("read the access list of %s: %w", path, err)
	}
	return aclOpens(string(out)), nil
}

// aclOpens reads what ls -lde prints: the file, then one line for each entry of its list.
func aclOpens(listing string) bool {
	_, entries, _ := strings.Cut(listing, "\n")
	for line := range strings.Lines(entries) {
		_, rights, allows := strings.Cut(line, " allow ")
		if !allows {
			continue
		}
		for _, right := range []string{"write", "append", "delete", "add_file", "add_subdirectory", "chown"} {
			if strings.Contains(rights, right) {
				return true
			}
		}
	}
	return false
}
