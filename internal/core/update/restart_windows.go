package update

import "errors"

// canRestart is false because a process under Windows cannot become another program. The client of the signed-in user
// only tells about a release until something starts it again.
const canRestart = false

func restart(string) error { return errors.ErrUnsupported }
