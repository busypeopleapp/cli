package files

import (
	"context"
	"errors"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// sortCreated sorts by when files were added.
const sortCreated = "created"

// searchedMessages is how many messages --chat looks for files in, without
// --all.
const searchedMessages = 1000

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "list",
		Aliases:     []string{"ls"},
		Usage:       loc.Get("List the files, the latest first"),
		Description: listDescription(st),
		Flags:       listFlags(st),
		Action:      func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd) },
	}, listCompletion(st))
}

// listDescription describes bp files and bp f ls.
func listDescription(st *app.State) string {
	return st.Locale.Get(
		"The files uploaded to the workspace and those its pages show; the files of a chat are listed with --chat. In interactive mode, a view: Enter shows a file, w downloads it to the current folder, o opens it on this computer, d deletes it.",
	)
}

// listFlags are the flags of bp files and bp f ls.
func listFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	return append([]cli.Flag{
		&cli.StringFlag{Name: flagName, Usage: loc.Get("only the files whose name has this `text`")},
		&cli.StringFlag{
			Name: flagType, Aliases: []string{"t"},
			Usage: loc.Get("only the files of this `type`: image, video, audio, text, pdf, or a media type"),
		},
		&cli.StringFlag{Name: flagPage, Usage: loc.Get("only the files this `page` shows, in its order")},
		&cli.StringFlag{
			Name:  flagChat,
			Usage: loc.Get("only the files attached to the latest messages of this `chat`; to all of them with --all"),
		},
		&cli.BoolFlag{Name: flagPending, Usage: loc.Get("the files whose content was never uploaded, instead")},
	}, app.ListFlags(loc, sortCreated)...)
}

func listCompletion(st *app.State) complete.Spec {
	flags := app.ListCompletions(sortCreated)
	flags[flagType] = complete.Words("image", "video", "audio", "text", "pdf")
	flags[flagPage] = refs.CompletePages(st)
	flags[flagChat] = refs.CompleteChats(st)
	return complete.Spec{Flags: flags}
}

func runList(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	opts, err := app.ListOptionsOf(loc, cmd, sortCreated)
	if err != nil {
		return err
	}
	page, chat := cmd.String(flagPage), cmd.String(flagChat)
	filtered := cmd.IsSet(flagName) || cmd.IsSet(flagType) || cmd.Bool(flagPending) || opts.Sort != ""
	switch {
	case page != "" && (filtered || chat != ""):
		return app.UsageError{Err: loc.Errorf("--page lists every file of the page: it takes no other filter or order")}
	case chat != "" && filtered:
		return app.UsageError{Err: loc.Errorf("--chat lists every file of the chat: it takes no other filter or order")}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	list := func(ctx context.Context) ([]api.FilesFileOutput, error) {
		if page != "" {
			return o.pageFiles(ctx, page, opts.Options)
		}
		if chat != "" {
			return o.chatFiles(ctx, chat, opts.Options)
		}
		return o.r.Files(ctx, opts.Options, listParams(cmd, opts))
	}
	found, err := list(ctx)
	if err != nil {
		return err
	}
	if env, views := st.Printer.Views(); views {
		return o.view(ctx, st, env, found, list)
	}
	w := st.Printer.List(columns(st)...)
	for _, f := range found {
		if err = w.Add(f, row(st, &f)...); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// listParams are the filters of the list flags.
func listParams(cmd *cli.Command, opts app.ListOptions) api.FilesGetParams {
	params := api.FilesGetParams{Status: new(api.FilesGetParamsStatusReady)}
	if cmd.Bool(flagPending) {
		params.Status = new(api.FilesGetParamsStatusPending)
	}
	if name := cmd.String(flagName); name != "" {
		params.Name = &name
	}
	if kind := cmd.String(flagType); kind != "" {
		params.Mime = new(mediaTree(kind))
	}
	if opts.Sort == sortCreated && !opts.Desc {
		params.OrderAsc = new(true)
	}
	return params
}

// mediaTree is the start of the media types --type names: image/ for
// image, application/pdf for pdf, a media type itself.
func mediaTree(kind string) string {
	kind = strings.ToLower(kind)
	switch {
	case kind == "pdf":
		return "application/pdf"
	case strings.Contains(kind, "/"):
		return kind
	default:
		return kind + "/"
	}
}

// pageFiles are the files the latest version of the page ref shows, in its
// order; those gone are left out.
func (o *opened) pageFiles(ctx context.Context, ref string, opts paging.Options) ([]api.FilesFileOutput, error) {
	page, err := o.r.Page(ctx, ref)
	if err != nil {
		return nil, err
	}
	text, err := o.r.PageMarkdown(ctx, page.Id)
	if err != nil {
		return nil, err
	}
	return o.files(ctx, refs.FileIDs(text.Markdown), opts)
}

// chatFiles are the files attached to the messages of the chat ref, the
// latest first: those of its searchedMessages latest messages, or of all
// of them with opts.All.
func (o *opened) chatFiles(
	ctx context.Context,
	ref string,
	opts paging.Options,
) ([]api.FilesFileOutput, error) {
	c, err := o.r.Chat(ctx, ref)
	if err != nil {
		return nil, err
	}
	if err = o.r.Private().Follow(ctx, c); err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	read := 0
	err = o.r.LatestMessages(ctx, c.Id, searchedMessages, func(m api.ChatsMessageOutput) bool {
		read++
		if m.Files != nil {
			for _, f := range *m.Files {
				ids = append(ids, f.Id)
			}
		}
		return opts.All || (read < searchedMessages && len(ids) < opts.Limit)
	})
	if err != nil {
		return nil, err
	}
	return o.files(ctx, ids, opts)
}

// files are the files ids, in their order, those gone left out.
func (o *opened) files(ctx context.Context, ids []uuid.UUID, opts paging.Options) ([]api.FilesFileOutput, error) {
	var list []api.FilesFileOutput
	for _, id := range ids {
		if !opts.All && len(list) >= opts.Limit {
			break
		}
		f, err := o.r.File(ctx, id.String())
		if hasCode(err, exitcode.NotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		list = append(list, *f)
	}
	return list, nil
}

// hasCode tells whether err exits with code.
func hasCode(err error, code int) bool {
	e, ok := errors.AsType[*exitcode.Error](err)
	return ok && e.ExitCode() == code
}
