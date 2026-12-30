package auth

import (
	"context"
	"time"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/session"
)

// Item is a workspace of bp auth list, in the JSON modes.
type Item struct {
	session.Workspace

	// Current tells whether it is the current workspace.
	Current bool `json:"current"`
}

// Status is bp auth status, in the JSON modes.
type Status struct {
	session.Workspace

	// Session is the session's id, Method how the user signed in.
	Session string `json:"session"`
	Method  string `json:"method"`
	// ServerVersion is the server's version.
	ServerVersion string `json:"server_version"`
}

// Token is bp auth token, in the JSON modes.
type Token struct {
	Host  string `json:"host"`
	Token string `json:"token"`
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the workspaces signed in to, the current one marked"),
		Action: func(ctx context.Context, _ *cli.Command) error {
			list, err := session.LoadWorkspaces(st.ConfigDir)
			if err != nil {
				return err
			}
			w := st.Printer.List(
				loc.Get("ADDRESS"), loc.Get("NAME"), loc.Get("USER"), loc.Get("SESSION"), loc.Get("EXPIRES"),
				loc.Get("CURRENT"),
			).Empty(loc.Get("Not signed in to any workspace: run bp auth workspace <address>."))
			for _, ws := range list.List {
				current := ws.Host == list.Current
				mark := ""
				if current {
					mark = "*"
				}
				name := ws.Name
				if ws.Alias != "" {
					name = loc.Get("%s (alias %s)", ws.Name, ws.Alias)
				}
				if err = w.Add(Item{Workspace: ws, Current: current},
					ws.Host, name, ws.Email, kind(st, &ws), date(loc, ws.Expires), mark); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func useCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "use",
		Aliases:   []string{"u"},
		Usage:     loc.Get("Change the current workspace"),
		ArgsUsage: loc.Get("<workspace>"),
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return app.UsageError{Err: loc.Errorf("give the workspace to use: its address, alias or slug")}
			}
			list, ws, err := st.FindWorkspace(cmd.Args().First())
			if err != nil {
				return err
			}
			if ws.Admin {
				return app.UsageError{
					Err: loc.Errorf("%s is the administration of an instance, not a workspace", ws.Host),
				}
			}
			list.Current = ws.Host
			if err = list.Save(st.ConfigDir); err != nil {
				return err
			}
			return st.Printer.Message(
				Item{Workspace: *ws, Current: true},
				loc.Get("Current workspace: %s (%s)", ws.Name, ws.Host),
			)
		},
	}, workspaceArg(st))
}

func statusCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "status",
		Aliases:   []string{"st"},
		Usage:     loc.Get("Show the user, workspace and session, and the server's version"),
		ArgsUsage: loc.Get("[workspace]"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			// As any command: refreshed when a day old, or BP_TOKEN's.
			ws, c, err := st.Session(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			res, err := c.SessionsGetWithResponse(ctx)
			if err != nil {
				return st.APIError(ws, err)
			}
			version, err := c.MonitoringVersionGetWithResponse(ctx)
			if err != nil {
				return st.APIError(ws, err)
			}
			status := Status{Workspace: *ws}
			if res.JSON200 != nil && res.JSON200.User != nil {
				// The server knows best, and BP_TOKEN's user isn't stored.
				status.Email = string(res.JSON200.User.Email)
				status.UserID = res.JSON200.User.Id.String()
				status.InstanceAdmin = res.JSON200.User.InstanceAdmin
			}
			if res.JSON200 != nil && res.JSON200.Session != nil {
				status.Session = res.JSON200.Session.Id.String()
				status.Method = res.JSON200.Session.Method
				status.Expires = res.JSON200.Session.Expire
			}
			if version.JSON200 != nil {
				status.ServerVersion = version.JSON200.Version
			}
			name := ws.Name
			if ws.Admin {
				name = loc.Get("administration of the instance")
			}
			user := status.Email
			if status.InstanceAdmin {
				user = loc.Get("%s, instance administrator", status.Email)
			}
			return st.Printer.Object(status, []output.Field{
				{Label: loc.Get("Workspace"), Value: loc.Get("%s (%s)", name, ws.Host)},
				{Label: loc.Get("User"), Value: user},
				{Label: loc.Get("Signed in with"), Value: status.Method},
				{Label: loc.Get("Expires"), Value: date(loc, status.Expires)},
				{Label: loc.Get("Server"), Value: loc.Get("%s, version %s", ws.APIURL, status.ServerVersion)},
			})
		},
	}, workspaceArg(st))
}

func refreshCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "refresh",
		Usage:     loc.Get("Refresh the session now"),
		ArgsUsage: loc.Get("[workspace]"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			list, ws, err := st.FindWorkspace(cmd.Args().First())
			if err != nil {
				return err
			}
			c, err := client(ctx, st, ws)
			if err != nil {
				return err
			}
			token, expires, err := session.Refresh(ctx, c)
			if err != nil {
				return st.APIError(ws, err)
			}
			if _, err = st.Tokens().Set(ws.Host, token); err != nil {
				return err
			}
			ws.Expires, ws.Refreshed = expires, time.Now().UTC().Truncate(time.Second)
			if err = list.Save(st.ConfigDir); err != nil {
				return err
			}
			return st.Printer.Message(ws, loc.Get("Session of %s refreshed, until %s", ws.Host, date(loc, ws.Expires)))
		},
	}, workspaceArg(st))
}

func logoutCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "logout",
		Aliases:   []string{"out"},
		Usage:     loc.Get("Sign out: end the session on the server and forget it"),
		ArgsUsage: loc.Get("[workspace]"),
		Flags:     []cli.Flag{&cli.BoolFlag{Name: flagAll, Usage: loc.Get("sign out of every workspace and instance")}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			list, err := session.LoadWorkspaces(st.ConfigDir)
			if err != nil {
				return err
			}
			hosts := make([]string, 0, len(list.List))
			if cmd.Bool(flagAll) {
				for _, ws := range list.List {
					hosts = append(hosts, ws.Host)
				}
			} else {
				_, ws, findErr := st.FindWorkspace(cmd.Args().First())
				if findErr != nil {
					return findErr
				}
				hosts = append(hosts, ws.Host)
			}
			for _, host := range hosts {
				if err = signOut(ctx, st, list, host); err != nil {
					return err
				}
			}
			return nil
		},
	}, workspaceArg(st))
}

func tokenCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "token",
		Usage:     loc.Get("Print the session's token, for scripts"),
		ArgsUsage: loc.Get("[workspace]"),
		Description: loc.Get(
			`Prints the token of the session alone, for tools that call the API themselves (Authorization: Bearer). Anyone who has it acts as you: never share it.`,
		),
		Action: func(_ context.Context, cmd *cli.Command) error {
			_, ws, err := st.FindWorkspace(cmd.Args().First())
			if err != nil {
				return err
			}
			token, err := st.Tokens().Get(ws.Host)
			if err != nil {
				return st.SignInAgain(ws)
			}
			return st.Printer.Value(Token{Host: ws.Host, Token: token}, token)
		},
	}, workspaceArg(st))
}

// signOut ends the session of host on the server when it can be reached,
// and forgets it anyway.
func signOut(ctx context.Context, st *app.State, list *session.Workspaces, host string) error {
	ws, err := list.Find(host)
	if err != nil {
		return err
	}
	if c, clientErr := client(ctx, st, ws); clientErr == nil {
		_, _ = c.SessionsDeleteWithResponse(ctx)
	}
	if err = st.Tokens().Delete(host); err != nil {
		return err
	}
	out := *ws
	list.Remove(host)
	if err = list.Save(st.ConfigDir); err != nil {
		return err
	}
	return st.Printer.Message(out, st.Locale.Get("Signed out of %s", host))
}

// workspaceArg completes the workspace argument.
func workspaceArg(st *app.State) complete.Spec {
	return complete.Spec{Args: []complete.Func{app.CompleteWorkspaces(st)}}
}

const flagAll = "all"
