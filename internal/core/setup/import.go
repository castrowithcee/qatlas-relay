package setup

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-relay/internal/core"
	"github.com/castrowithcee/qatlas-relay/internal/core/control"
	"github.com/castrowithcee/qatlas-relay/internal/core/proxy"
	"github.com/castrowithcee/qatlas-relay/internal/core/server"
	"github.com/castrowithcee/qatlas-relay/internal/core/service"
	"github.com/castrowithcee/qatlas-relay/internal/core/state"
)

// takeNames uses what the export says about the relay for everything that the person did not give.
func (r *Request) takeNames() {
	if r.Import == nil {
		return
	}
	for _, name := range []struct {
		given *string
		said  string
	}{{&r.Domain, r.Import.Domain}, {&r.Relay, r.Import.Relay}, {&r.Operator, r.Import.Operator}} {
		if *name.given == "" {
			*name.given = name.said
		}
	}
}

// planImport finds out whether an import replaces a server, which the person has to agree to.
func (m machine) planImport(ctx context.Context, r Request, p *Plan) error {
	if r.Import == nil {
		return nil
	}
	dir, err := state.Dir(state.RoleServer, state.ModeSystem)
	if err != nil {
		return err
	}
	there, err := state.Exists(dir)
	if err != nil {
		return err
	}
	p.Import, p.Replaces = r.Import, there || m.installed(ctx)
	if p.Replaces && !r.Replace {
		return errReplaces()
	}
	return nil
}

func errReplaces() error {
	return &core.Error{Code: output.CodeConfirmationRequired, Message: "this machine has a server already, whose members and key the import replaces",
		NextStep: "If that is what you want, repeat the command with --replace."}
}

// takeState gives the server the state of the export.
func (m machine) takeState(ctx context.Context, p Plan, done *proxy.Steps) error {
	if p.Import == nil {
		return nil
	}
	return p.Import.Use(func(dir string) error {
		back, err := m.replace(ctx, dir)
		if err == nil {
			done.Add(back)
		}
		return err
	})
}

// ImportForUser gives the server of the signed-in user, which is a test process and does not run, the state of an
// export. It listens where it did before.
func ImportForUser(ctx context.Context, b *server.Backup, replace bool) (err error) {
	if control.Call(ctx, service.DialServer(state.ModeUser), control.OpStatus, nil, new(control.Status)) == nil {
		return &core.Error{Code: output.CodeInvalidRequest, Message: "the server runs", NextStep: "Stop it, then repeat the command."}
	}
	dir, err := state.Dir(state.RoleServer, state.ModeUser)
	if err != nil {
		return err
	}
	if there, err := state.Exists(dir); err != nil {
		return err
	} else if there && !replace {
		return errReplaces()
	}
	config, err := server.LoadConfig(state.ModeUser)
	if err != nil {
		return err
	}
	config.Domain, config.Relay, config.Operator = b.Domain, b.Relay, b.Operator
	aside, err := state.SetAside(dir)
	if err != nil {
		return err
	}
	err = b.Use(func(from string) error { return state.Copy(from, dir) })
	if err == nil {
		err = server.SaveConfig(state.ModeUser, config)
	}
	if err != nil {
		return errors.Join(err, state.PutBack(dir, aside))
	}
	return nil
}
