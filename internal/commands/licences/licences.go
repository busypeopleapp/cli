// Package licences is bp licences: the third-party packages BusyPeople is made
// with, and their licenses, those bp ships and those the server of the
// workspace ships in one list.
package licences

import (
	"context"
	"errors"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/licences"
	"busypeople.tech/cli/internal/tui"
)

// The flags of bp licences.
const (
	flagCLI    = "cli"
	flagServer = "server"
	flagName   = "name"
)

// Command is bp licences.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    "licences",
		Aliases: []string{"licenses"},
		Usage:   loc.Get("The packages BusyPeople is made with, and their licenses"),
		Description: loc.Get(
			"Lists the third-party packages bp and the server of the workspace ship. A package both ship is there once, unless its version, its license or its text differs. The server is the one of the current workspace, or of --workspace, even when its session ended; when its list can't be read, bp's own packages are still listed. Without any sign-in, only those are, and no request is made. --json gives the full texts too. In interactive mode, without --cli, --server or --name, it opens a view that searches as you type, where Enter shows a package with the text of its license.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagCLI, Usage: loc.Get("only the packages bp ships, read without any request")},
			&cli.BoolFlag{Name: flagServer, Usage: loc.Get("only the packages the server of the workspace ships")},
			&cli.StringFlag{Name: flagName, Usage: loc.Get("only the packages whose name contains this `text`")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return run(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{flagName: completeNames}})
}

func run(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	filtered := slices.ContainsFunc([]string{flagCLI, flagServer, flagName}, cmd.IsSet)
	if env, ok := st.Printer.Views(); ok && !filtered && !st.Quiet {
		return view(ctx, st, env)
	}
	origins := originsOf(cmd)
	var lists []licences.List
	if slices.Contains(origins, licences.CLI) {
		own, err := ownList(loc)
		if err != nil {
			return err
		}
		lists = append(lists, own)
	}
	if slices.Contains(origins, licences.Server) {
		served, err := serverList(ctx, st)
		switch {
		case err == nil:
			lists = append(lists, served)
		case len(lists) == 0 || ctx.Err() != nil:
			return err
		default:
			if err = st.Printer.Notice(loc.Get("The server's packages are missing: %s", err)); err != nil {
				return err
			}
		}
	}
	filter := licences.Filter{Origins: origins, Name: cmd.String(flagName)}
	found := filter.Apply(licences.Merge(lists...))
	w := st.Printer.List(loc.Get("NAME"), loc.Get("VERSION"), loc.Get("LICENSE"), loc.Get("INCLUDED IN")).
		Empty(loc.Get("No packages.")).
		Open(func(env tui.Env, item int) tea.Cmd { return open(ctx, env, found[item]) })
	for _, l := range found {
		if err := w.Add(l, l.Name, l.Version, l.Licence.Licence, included(loc, l.Origins)); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// originsOf reads --cli and --server: both without them.
func originsOf(cmd *cli.Command) []licences.Origin {
	var origins []licences.Origin
	if cmd.Bool(flagCLI) {
		origins = append(origins, licences.CLI)
	}
	if cmd.Bool(flagServer) {
		origins = append(origins, licences.Server)
	}
	if len(origins) == 0 {
		return []licences.Origin{licences.CLI, licences.Server}
	}
	return origins
}

// ownList is what bp ships.
func ownList(loc i18n.Locale) (licences.List, error) {
	list, err := licences.All()
	if errors.Is(err, licences.ErrNotGenerated) {
		err = loc.Errorf("this bp was built without the list of its packages: build it again after make generate")
	}
	return licences.List{Origin: licences.CLI, Licences: list}, err
}

// serverList is what the server of the workspace ships, read without a
// session.
func serverList(ctx context.Context, st *app.State) (licences.List, error) {
	out := licences.List{Origin: licences.Server}
	ws, c, err := st.Anonymous(ctx)
	if err != nil {
		return out, err
	}
	res, err := c.LicencesGetWithResponse(ctx, nil)
	switch {
	case errors.Is(err, api.ErrNotFound):
		return out, exitcode.New(exitcode.ServerTooOld, st.Locale.Errorf(
			"the server of %s is too old: it doesn't list its packages", ws.Host,
		))
	case err != nil:
		return out, st.APIError(ws, err)
	case res.JSON200 == nil:
		return out, st.Locale.Errorf("the server of %s didn't give its packages", ws.Host)
	}
	for _, l := range res.JSON200.Licences {
		out.Licences = append(out.Licences, licences.Licence{
			Name: l.Name, Version: l.Version, Licence: l.Licence,
			Source: l.Source, Modification: l.Modification, Text: l.Text,
		})
	}
	return out, nil
}

// included names what ships a package.
func included(loc i18n.Locale, origins []licences.Origin) string {
	names := make([]string, len(origins))
	for i, o := range origins {
		names[i] = originName(loc, o)
	}
	return strings.Join(names, ", ")
}

func originName(loc i18n.Locale, o licences.Origin) string {
	if o == licences.Server {
		return loc.Get("server")
	}
	return app.Name
}

// completeNames completes --name with the packages of bp's own list: no
// request for the server's.
func completeNames(context.Context, *cli.Command) ([]complete.Value, error) {
	list, err := licences.All()
	if err != nil {
		return nil, err
	}
	values := make([]complete.Value, len(list))
	for i, l := range list {
		values[i] = complete.Value{Value: l.Name, Description: l.Version + " · " + l.Licence}
	}
	return values, nil
}
