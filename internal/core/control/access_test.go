package control

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/client"
	"github.com/castrowithcee/qatlas-relay/internal/core/shares"
)

func TestConfirmAccessSharingTakesTheShareBack(t *testing.T) {
	for _, gives := range []bool{false, true} {
		var shared []string
		var given []client.Right
		handlers := Handlers{
			OpRights: func(context.Context, json.RawMessage) (any, error) { return client.Rights{Given: given}, nil },
			OpAddShare: func(context.Context, json.RawMessage) (any, error) {
				shared = append(shared, "web")
				return shares.Share{Name: "web"}, nil
			},
			OpRemoveShare: func(context.Context, json.RawMessage) (any, error) {
				shared = slices.DeleteFunc(shared, func(s string) bool { return s == "web" })
				return shares.Share{Name: "web"}, nil
			},
			OpAccessConfirm: func(context.Context, json.RawMessage) (any, error) {
				if gives {
					given = []client.Right{{ID: "1", Service: "web"}}
				}
				return nil, &core.Error{Message: "failed"}
			},
		}
		dial := func(ctx context.Context) (net.Conn, error) {
			here, there := net.Pipe()
			go handlers.serve(ctx, there)
			return here, nil
		}
		_, err := ConfirmAccessSharing(t.Context(), dial, client.ConfirmRequest{Service: "web"}, shares.Share{Target: "8080"})
		if err == nil || (len(shared) == 1) != gives {
			t.Errorf("gives %v: shared %v, err %v", gives, shared, err)
		}
	}
}
