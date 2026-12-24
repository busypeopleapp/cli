// Package open is bp open (o): a task, page, project, chat or event in
// the web app, in the browser.
package open

import (
	"context"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
)

// flagNoBrowser prints the link rather than opening it.
const flagNoBrowser = "no-browser"

// Command is bp open.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "open",
		Aliases:   []string{"o"},
		Usage:     loc.Get("Open a task, page, project, chat or event in the browser"),
		ArgsUsage: loc.Get("[<ref>]"),
		Description: loc.Get(
			"Opens the web app's page of what ref names: a task number (#124), a project or project group slug, a channel, a member for your direct chat (@ and their email, full name or nickname, as in mentions; an email or me alone too), or the id of a page, event or chat. A bare name is tried as a project, then a project group, then a channel; p:, pg: and ch: name the kind (ch:general, or '#general' quoted, since # starts a comment in shells). Without ref, the workspace's home. With --no-browser, or when no browser opens, prints the link.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagNoBrowser, Usage: loc.Get("Print the link rather than opening it")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return run(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{refs.CompleteOpen(st)}})
}

func run(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() > 1 {
		return app.UsageError{Err: loc.Errorf("%s takes one reference at most", cmd.FullName())}
	}
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return err
	}
	link, err := refs.New(st, ws, c).Open(ctx, cmd.Args().First())
	if err != nil {
		return err
	}
	return refs.Browse(st, link, cmd.Bool(flagNoBrowser))
}
