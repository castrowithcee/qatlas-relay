// Package transitions holds the steps that bring the state of an earlier release to this one and runs them.
package transitions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/transition"

	"github.com/castrowithcee/qatlas-relay/internal/core/state"
	"github.com/castrowithcee/qatlas-relay/internal/version"
)

// Register returns the steps for the state in dir, in the order they run. A released transition keeps its ID and
// meaning for good. It is empty until a release changes something the migrations of the databases do not cover.
var Register = func(dir string) []transition.Transition { return nil }

// Run runs the register for the state in dir: state.UserDir for the roles of the signed-in user, the folder of the
// role for a service of the system. The update runs it in the newly installed program, and a role runs it at its
// start; whichever comes first makes the steps, and the other finds nothing to do. report receives one line per
// step.
func Run(ctx context.Context, dir string, report io.Writer) error {
	return transition.Run(ctx, Register(dir), transition.Options{
		Log:     filepath.Join(dir, "transitions", "log.json"),
		Backups: filepath.Join(dir, "transitions", "backups"),
		Version: version.Version,
		Report:  report,
	})
}

// AfterUpdate is the transition step of an update. It covers the state of the signed-in user. The administrator
// updates a program that others run: their state belongs to them, sudo may even keep their home folder, and so
// their roles run the transitions at the next start.
func AfterUpdate(ctx context.Context, report io.Writer) error {
	if os.Geteuid() == 0 {
		_, err := fmt.Fprintln(report, "transitions run at the next start of each role")
		return err
	}
	dir, err := state.UserDir()
	if err != nil {
		return err
	}
	return Run(ctx, dir, report)
}

// Reverted reports whether a failed run left everything as it was, so that the previous program can return.
func Reverted(err error) bool {
	run, ran := errors.AsType[*transition.RunError](err)
	return !errors.Is(err, transition.ErrBackupsKept) && (!ran || run.RolledBack)
}
