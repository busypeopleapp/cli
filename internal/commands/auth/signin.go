package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/session"
)

func workspaceCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "workspace",
		Aliases:   []string{"ws"},
		Usage:     loc.Get("Sign in to a workspace and make it current"),
		ArgsUsage: loc.Get("<address>"),
		Description: loc.Get(
			`Opens the workspace's sign-in page in the browser; bp gets the session once you signed in. The address is the workspace's, such as team.example.com. With --no-browser, open the link on any device and type the code the page shows.`,
		),
		Flags: []cli.Flag{
			noBrowserFlag(st),
			&cli.StringFlag{Name: flagAlias, Usage: loc.Get("short `name` to give the workspace, for --workspace")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			addr, d, err := discover(ctx, st, cmd)
			if err != nil {
				return err
			}
			list, err := session.LoadWorkspaces(st.ConfigDir)
			if err != nil {
				return err
			}
			alias := cmd.String(flagAlias)
			if err = checkAlias(st, list, alias, addr.Host); err != nil {
				return err
			}
			ws, err := st.Locate(ctx, addr, d)
			if err != nil {
				return err
			}
			if ws.Admin {
				return app.UsageError{
					Err: loc.Errorf("%s is the administration of the instance: use bp auth instance", addr.Host),
				}
			}
			ws.Alias = alias
			if err = signIn(ctx, st, cmd, list, ws); err != nil {
				return err
			}
			list.Current = ws.Host
			if err = list.Save(st.ConfigDir); err != nil {
				return err
			}
			return st.Printer.Message(ws, loc.Get("Signed in to %s (%s) as %s", ws.Name, ws.Host, ws.Email))
		},
	}
}

func instanceCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "instance",
		Aliases:   []string{"in"},
		Usage:     loc.Get("Sign in to the administration of an instance"),
		ArgsUsage: loc.Get("<address>"),
		Description: loc.Get(
			`Signs in on the instance's administration host (admin.example.com), as an instance administrator; bp admin and bp api admin use this session. Any address of the instance will do: its administration host, its domain or a workspace.`,
		),
		Flags: []cli.Flag{noBrowserFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			addr, d, err := discover(ctx, st, cmd)
			if err != nil {
				return err
			}
			admin, err := session.ParseAddress(strings.Replace(addr.Origin, addr.Hostname, d.AdminHostname(), 1))
			if err != nil {
				return err
			}
			list, err := session.LoadWorkspaces(st.ConfigDir)
			if err != nil {
				return err
			}
			ws := &session.Workspace{
				Host:      admin.Host,
				URL:       admin.Origin,
				APIURL:    d.APIURL,
				AppDomain: d.AppDomain,
				Admin:     true,
			}
			if err = signIn(ctx, st, cmd, list, ws); err != nil {
				return err
			}
			if err = list.Save(st.ConfigDir); err != nil {
				return err
			}
			return st.Printer.Message(ws, loc.Get("Signed in to the administration of %s as %s", ws.Host, ws.Email))
		},
	}
}

// discover reads the address argument, and what its host says of its
// instance.
func discover(ctx context.Context, st *app.State, cmd *cli.Command) (session.Address, session.Discovery, error) {
	if cmd.Args().Len() != 1 {
		return session.Address{}, session.Discovery{}, app.UsageError{
			Err: st.Locale.Errorf("give one address, such as team.example.com"),
		}
	}
	return st.Discover(ctx, cmd.Args().First())
}

// signIn signs in to ws through the browser, keeps its token, and puts it
// in list (not saved).
func signIn(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	list *session.Workspaces,
	ws *session.Workspace,
) error {
	loc := st.Locale
	c, err := session.NewClient(ctx, st.HTTP, ws.APIURL, ws.ID, st.DeviceName, nil)
	if err != nil {
		return st.APIError(ws, err)
	}
	noBrowser := cmd.Bool(flagNoBrowser)
	res, err := session.SignIn{
		Origin:    ws.URL,
		API:       c,
		NoBrowser: noBrowser,
		OpenURL:   st.OpenURL,
		Show: func(link string, opened bool) error {
			text := loc.Get("Open this link to sign in to %s:", ws.Host)
			switch {
			case noBrowser:
				text = loc.Get(
					"Open this link on any device, sign in to %s, then type the code the page shows:",
					ws.Host,
				)
			case opened:
				text = loc.Get("Sign in to %s in your browser. If it didn't open, open this link:", ws.Host)
			}
			if noticeErr := st.Printer.Notice(text); noticeErr != nil {
				return noticeErr
			}
			return st.Printer.Notice(link)
		},
		ReadCode: func(ctx context.Context) (string, error) {
			return st.Ask(
				ctx,
				loc.Get("Code"),
				"XXXX-XXXX-XXXX",
				loc.Errorf("no code given: type the code the page shows"),
			)
		},
		WrongCode: func() error {
			if _, ok := st.Printer.Views(); !ok {
				return exitcode.New(exitcode.Unauthenticated,
					loc.Errorf("the code is wrong or has expired: run the command again to get another one"))
			}
			return st.Printer.Notice(
				loc.Get("The code is wrong or has expired: type it again, or open the link again to get another one."),
			)
		},
	}.Run(ctx)
	if errors.Is(err, api.ErrUnauthorized) {
		// There was no session yet: it isn't one that ended.
		return exitcode.New(exitcode.Unauthenticated,
			loc.Errorf("the sign-in was refused or took too long: run the command again"))
	}
	if err != nil {
		return st.APIError(ws, err)
	}
	ws.UserID, ws.Email, ws.InstanceAdmin = res.UserID, res.Email, res.InstanceAdmin
	ws.Expires, ws.Refreshed = res.Expires, time.Now().UTC().Truncate(time.Second)
	inKeychain, err := st.Tokens().Set(ws.Host, res.Token)
	if err != nil {
		return err
	}
	if !inKeychain {
		if err = st.Printer.Notice(
			loc.Get(
				"No keychain here: the session's token is kept in the tokens folder of %s, readable by you only.",
				st.ConfigDir,
			),
		); err != nil {
			return err
		}
	}
	list.Put(*ws)
	return nil
}

// checkAlias refuses an alias another workspace has, or that is the host
// of another one.
func checkAlias(st *app.State, list *session.Workspaces, alias, host string) error {
	if alias == "" {
		return nil
	}
	for _, ws := range list.List {
		if ws.Host != host && (ws.Alias == alias || ws.Host == alias) {
			return app.UsageError{Err: st.Locale.Errorf("the alias %s is taken by %s", alias, ws.Host)}
		}
	}
	return nil
}

func noBrowserFlag(st *app.State) cli.Flag {
	return &cli.BoolFlag{
		Name:  flagNoBrowser,
		Usage: st.Locale.Get("don't open the browser: open the link on any device, then type the code it shows"),
	}
}

const (
	flagNoBrowser = "no-browser"
	flagAlias     = "alias"
)
