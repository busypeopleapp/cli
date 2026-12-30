package me

import (
	"context"
	"mime"
	"net/http"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/download"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/upload"
)

const (
	flagOutput  = "output"
	flagConfirm = "confirm"

	stdout = "-"

	exportPending = "pending"
	exportReady   = "ready"
	exportFailed  = "failed"
)

// exported is an export downloaded, for the JSON modes.
type exported struct {
	api.ExportsExportOutput

	Path string `json:"path"`
}

func exportCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "export",
		Usage: loc.Get("Get a copy of my data in this workspace"),
		Description: loc.Get(
			"A ZIP archive of what is mine: profile, messages, tasks, pages, files... It is built within minutes, and kept 7 days.",
		),
		Commands: []*cli.Command{exportCreateCommand(st), exportListCommand(st), exportDownloadCommand(st)},
	}
}

func exportCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "create",
		Aliases:     []string{"new"},
		Usage:       loc.Get("Ask for an export of my data"),
		Description: loc.Get("A mail and a notification tell when it is ready. One an hour."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.ExportsPostWithResponse(ctx, &api.ExportsPostParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			if res.JSON201 == nil {
				return st.Printer.Message(res.JSON200, loc.Get("export %s is still being built", res.JSON200.Id))
			}
			return st.Printer.Message(res.JSON201,
				loc.Get("export %s started: get it with bp me export download once it is ready", res.JSON201.Id))
		},
	}
}

func exportListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List my exports, of every workspace, the latest first"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.exports(ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("WORKSPACE"), loc.Get("ASKED"), loc.Get("STATUS"),
				loc.Get("SIZE"), loc.Get("UNTIL")).Empty(loc.Get("No export: ask for one with bp me export create."))
			for _, e := range list {
				size, until := "", ""
				if e.SizeBytes != nil {
					size = blocks.Size(loc, *e.SizeBytes)
				}
				if e.ExpiresAt != nil {
					until = conversation.Moment(loc, *e.ExpiresAt)
				}
				if err = w.Add(e, e.Id.String(), e.WorkspaceName, conversation.Moment(loc, e.RequestedAt),
					exportStatus(st, e.Status), size, until); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func exportDownloadCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "download",
		Aliases:   []string{"dl"},
		Usage:     loc.Get("Download an export: the latest that is ready, or the one given"),
		ArgsUsage: loc.Get("[export]"),
		Description: loc.Get(
			"To the current folder, or to the file or folder of --output (- for stdout). A file already there is replaced once confirmed (--yes in scripts).",
		),
		Flags: []cli.Flag{&cli.StringFlag{
			Name: flagOutput, Aliases: []string{"o"},
			Usage: loc.Get("writes to this `path`: a file, a folder, or - for stdout"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 1 {
				return app.UsageError{Err: loc.Errorf("expected arguments: %s", cmd.ArgsUsage)}
			}
			ws, c, err := st.TransferSession(ctx, "")
			if err != nil {
				return err
			}
			o := &opened{st: st, ws: ws, r: refs.New(st, ws, c), c: c}
			e, err := o.export(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			return o.download(ctx, e, cmd.String(flagOutput))
		},
	}, complete.Spec{Args: []complete.Func{completeExports(st)}})
}

// export is the export ref names, the latest that is ready without ref.
func (o *opened) export(ctx context.Context, ref string) (*api.ExportsExportOutput, error) {
	loc := o.st.Locale
	list, err := o.exports(ctx)
	if err != nil {
		return nil, err
	}
	if ref == "" {
		for i := range list {
			if list[i].Status == exportReady {
				return &list[i], nil
			}
		}
		return nil, exitcode.New(exitcode.NotFound,
			loc.Errorf("no export is ready: see bp me export ls, or ask for one with bp me export create"))
	}
	e, err := refs.Pick(loc, ref, list, func(e api.ExportsExportOutput) (uuid.UUID, []string) {
		return byName(e.Id)
	}, loc.Errorf("no export %s: see bp me export ls", ref))
	if err != nil {
		return nil, err
	}
	switch e.Status {
	case exportPending:
		return nil, exitcode.New(
			exitcode.Conflict,
			loc.Errorf("this export is still being built: try again in a few minutes"),
		)
	case exportFailed:
		return nil, exitcode.New(
			exitcode.Failure,
			loc.Errorf("this export failed: ask for another with bp me export create"),
		)
	default:
		return e, nil
	}
}

func (o *opened) download(ctx context.Context, e *api.ExportsExportOutput, out string) error {
	loc := o.st.Locale
	// The body as it comes: an archive may be large.
	res, err := o.c.ExportsExportIdContentGet(ctx, e.Id)
	if err != nil {
		return o.r.APIError(err)
	}
	defer func() { _ = res.Body.Close() }()
	name := archiveName(res, e)
	refused := func(err error) error { return upload.Error(o.st, o.ws, name, err) }
	if out == stdout {
		if err = o.st.Printer.Stream(res.Body); err != nil {
			return refused(err)
		}
		return nil
	}
	path := download.Destination(out, name)
	if err = download.Replace(
		o.st,
		path,
		func(question string) error { return o.st.Confirm(ctx, question) },
	); err != nil {
		return err
	}
	if err = download.Save(
		o.st,
		download.File{Name: name, Size: deref(e.SizeBytes)},
		path,
		res.Body,
		refused,
	); err != nil {
		return err
	}
	return o.st.Printer.Message(exported{ExportsExportOutput: *e, Path: path},
		loc.Get("%s downloaded to %s", name, path))
}

// archiveName is the name the server gives the archive.
func archiveName(res *http.Response, e *api.ExportsExportOutput) string {
	_, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
	if err == nil && params["filename"] != "" {
		return download.SafeName(params["filename"])
	}
	return "busypeople-" + e.Id.String() + ".zip"
}

func (o *opened) exports(ctx context.Context) ([]api.ExportsExportOutput, error) {
	res, err := o.c.ExportsGetWithResponse(ctx)
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200.List, nil
}

func exportStatus(st *app.State, status string) string {
	switch status {
	case exportPending:
		return st.Locale.Get("being built")
	case exportReady:
		return st.Locale.Get("ready")
	case exportFailed:
		return st.Locale.Get("failed")
	default:
		return status
	}
}

func completeExports(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "me-exports" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, c: r.Client()}
			list, err := o.exports(ctx)
			var values []complete.Value
			for _, e := range list {
				if e.Status == exportReady {
					values = append(values, complete.Value{
						Value:       e.Id.String(),
						Description: joined(", ", e.WorkspaceName, conversation.Moment(st.Locale, e.RequestedAt)),
					})
				}
			}
			return values, err
		})
}

func eraseCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "erase",
		Usage: loc.Get("Leave this workspace for good, and erase my data from it"),
		Description: loc.Get(
			"At once, and for good: my messages and comments are erased, what only I could see is deleted, and what I shared (pages, tasks, events) stays without my name. My account and my other workspaces stay. Export my data first with bp me export create. It asks twice: a question, then the workspace's slug to type; a script gives --yes and --confirm.",
		),
		Flags: []cli.Flag{&cli.StringFlag{
			Name: flagConfirm, Usage: loc.Get("the `slug` of the workspace, to confirm without being asked"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, loc.Get(
				"Leave %s (%s) for good, and erase my data from it? This can't be undone.", o.ws.Name, o.ws.Host,
			)); err != nil {
				return err
			}
			slug, err := o.typedSlug(ctx, cmd)
			if err != nil {
				return err
			}
			if _, err = o.c.WorkspacesMembersMeDataDeleteWithResponse(ctx,
				&api.WorkspacesMembersMeDataDeleteParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.WorkspacesMemberDataInput{Confirm: slug}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(nil, loc.Get(
				"I left %[1]s, and my data there is being erased. bp auth logout %[1]s forgets its session here.",
				o.ws.Host,
			))
		},
	}
}

// typedSlug is the workspace's slug, given with --confirm or typed: the
// server checks it. --yes alone is not enough.
func (o *opened) typedSlug(ctx context.Context, cmd *cli.Command) (string, error) {
	loc := o.st.Locale
	if slug := cmd.String(flagConfirm); slug != "" {
		return slug, nil
	}
	env, ok := o.st.Printer.Views()
	if !ok {
		return "", app.UsageError{Err: loc.Errorf("give the workspace's slug too, with --confirm")}
	}
	return tui.Input(
		ctx,
		env,
		loc.Get("Type the workspace's slug to erase my data"),
		"",
		nil,
	) //nolint:wrapcheck // The view's own error.
}
