package app

import (
	"context"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/session"
)

// CompleteWorkspaces completes the workspaces signed in to (--workspace,
// and the arguments of bp auth): their host, described by their name, and
// their alias, described by their host.
func CompleteWorkspaces(st *State) complete.Func {
	return func(context.Context, *cli.Command) ([]complete.Value, error) {
		list, err := session.LoadWorkspaces(st.ConfigDir)
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, 0, len(list.List))
		for _, ws := range list.List {
			description := ws.Name
			if ws.Admin {
				description = st.Locale.Get("instance administration")
			}
			values = append(values, complete.Value{Value: ws.Host, Description: description})
			if ws.Alias != "" {
				values = append(values, complete.Value{Value: ws.Alias, Description: ws.Host})
			}
		}
		return values, nil
	}
}
