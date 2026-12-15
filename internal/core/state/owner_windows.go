package state

import "os"

// ownLikeFolder does nothing: the access list of the folder says who may use the file.
func ownLikeFolder(*os.Root, string) error { return nil }
