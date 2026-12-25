// Package admin is bp admin: the administration of an instance, with the
// session bp auth instance opens on its admin host.
package admin

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/session"
)

// The names and aliases commands share.
const (
	cmdList       = "list"
	cmdShow       = "show"
	cmdAdd        = "add"
	cmdCreate     = "create"
	cmdUpdate     = "update"
	cmdDelete     = "delete"
	cmdUsers      = "users"
	cmdWorkspaces = "workspaces"
	aliasList     = "ls"
	aliasEdit     = "edit"
	aliasDelete   = "rm"
)

// Command is bp admin.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "admin",
		Aliases: []string{"adm"},
		Usage: loc.Get(
			"Administer an instance: its workspaces, its users, its plans, its storages, its settings and the servers of its calls",
		),
		Description: loc.Get(
			"For the administrators of the instance, signed in with bp auth instance. It acts on the instance of the current workspace, or on the one of --workspace, given as its admin host: bp -w admin.example.com admin. The admins of a workspace manage it with bp workspace and bp members.",
		),
		Commands: []*cli.Command{
			workspacesCommand(st),
			usersCommand(st),
			plansCommand(st),
			settingsCommand(st),
			storagesCommand(st),
			providersCommand(st),
			nodesCommand(st),
		},
	}
}

// opened is an admin session on an instance.
type opened struct {
	st *app.State
	ws *session.Workspace
	c  *api.ClientWithResponses
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.AdminSession(ctx)
	if err != nil {
		return nil, err
	}
	return &opened{st: st, ws: ws, c: c}, nil
}

// failed is an error of the client, with its exit code and what to do.
func (o *opened) failed(err error) error { return o.st.APIError(o.ws, err) }

// cached completes with fetch, through the admin session, cached a minute
// under key(cmd) for the instance.
func cached(
	st *app.State, key func(cmd *cli.Command) string,
	fetch func(ctx context.Context, o *opened, cmd *cli.Command) ([]complete.Value, error),
) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		find := st.FindAdmin
		if st.Workspace != "" {
			find = func() (*session.Workspaces, *session.Workspace, error) { return st.FindWorkspace("") }
		}
		_, ws, err := find()
		if err != nil {
			return nil, err
		}
		return st.Cache.Load(ctx, ws.Host, key(cmd), func(ctx context.Context) ([]complete.Value, error) {
			o, errOpen := open(ctx, st)
			if errOpen != nil {
				return nil, errOpen
			}
			return fetch(ctx, o, cmd)
		})
	}
}

// collect reads the items of a list that opts asks for.
func collect[T any](
	ctx context.Context, opts paging.Options, fetch func(ctx context.Context, rng string) (paging.Page[T], error),
) ([]T, error) {
	items := []T{}
	err := paging.Fetch(ctx, opts, fetch, func(item T) error {
		items = append(items, item)
		return nil
	})
	return items, err //nolint:wrapcheck // The API's error, or none.
}

// everything reads all the pages of a list.
func everything() paging.Options { return paging.Options{All: true} }

func wrongArgs(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// nameOf is the name of id among names: the id itself when unknown.
func nameOf(names map[uuid.UUID]string, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	if name, ok := names[*id]; ok {
		return name
	}
	return id.String()
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
