package update

import (
	"context"

	"github.com/castrowithcee/qatlas-relay/internal/core/service"
)

// canRestart says whether the client of the signed-in user can go on as the program that replaced its own. A process
// under Windows cannot become another program, so a client that a person started by hand only tells about a release.
func canRestart(ctx context.Context) bool { return service.UserClientInstalled(ctx) }

// restart starts the new program as another process. This one ends right after.
func restart(ctx context.Context, executable string) error {
	return service.RestartUserClient(ctx, executable)
}
