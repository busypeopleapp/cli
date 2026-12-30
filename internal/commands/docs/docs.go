// Package docs is bp docs (d): the workspace's pages, read, written,
// imported and exported, filed in folders, trashed and restored, the
// user's lists of them (recent, favorites, shared, templates), their
// versions, comments, approvals, access, guests, properties, labels,
// links and the pages to read first.
package docs

import (
	"context"
	"errors"
	"time"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/taskmeta"
	"busypeople.tech/cli/internal/tui"
)

// Command returns bp docs.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "docs",
		Aliases: []string{"d"},
		Usage:   loc.Get("Read and write the pages"),
		Description: loc.Get(
			"A page is named by its id, or by its path from the root: the names of its folders then its own, separated by /, case ignored (Specs/roadmap). A folder is named the same way; / is the root. bp d ls lists them. Without a subcommand in the interactive mode, the explorer of bp d ls, from the root: Enter opens a folder or a page, ctrl+o previews a page, Backspace goes up.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			env, views := st.Printer.Views()
			if cmd.Args().Len() > 0 || !views {
				return cli.ShowSubcommandHelp(cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			return o.explore(ctx, st, env, nil, 0)
		},
		Commands: []*cli.Command{
			listCommand(st),
			showCommand(st),
			createCommand(st),
			importCommand(st),
			exportCommand(st),
			editCommand(st),
			renameCommand(st),
			moveCommand(st),
			trashCommand(st),
			restoreCommand(st),
			purgeCommand(st),
			searchCommand(st),
			recentCommand(st),
			favoritesCommand(st),
			sharedCommand(st),
			favoriteCommand(st, true),
			favoriteCommand(st, false),
			followCommand(st, true),
			followCommand(st, false),
			templatesCommand(st),
			templateCommand(st),
			versionsCommand(st),
			historyCommand(st),
			backlinksCommand(st),
			commentsCommand(st),
			approvalsCommand(st),
			accessCommand(st),
			ownersCommand(st),
			guestsCommand(st),
			propertiesCommand(st),
			taskmeta.LabelsCommand(st, taskmeta.PagesOwner()),
			linkCommand(st, true),
			linkCommand(st, false),
			ReadFirstCommand(st),
			editorsCommand(st),
		},
	}
}

// ReadFirstCommand returns bp docs read-first, which is bp workspace
// read-first too.
func ReadFirstCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "read-first",
		Aliases: []string{"rf"},
		Usage:   loc.Get("The pages newcomers read first: of the workspace, a group or a project"),
		Description: loc.Get(
			"The workspace's list by default; --group for a group of members, --project for a project's members. Pinning, unpinning and ordering take a workspace admin.",
		),
		Commands: []*cli.Command{
			readFirstListCommand(st),
			readFirstPinCommand(st, true),
			readFirstPinCommand(st, false),
			readFirstOrderCommand(st),
		},
	}
}

// The names of subcommands several commands have.
const (
	verbList    = "list"
	verbEdit    = "edit"
	verbGet     = "get"
	verbSet     = "set"
	verbRestore = "restore"
)

// The flags of bp d.
const (
	flagFolder   = "folder"
	flagTree     = "tree"
	flagVersion  = "version"
	flagRaw      = "raw"
	flagTemplate = "template"
	flagFormat   = "format"
	flagOutput   = "output"
	flagTo       = "to"
	flagLink     = "link"
	flagUnlink   = "unlink"
	flagLabel    = "label"
	flagLabels   = "labels"
)

// opened is a session on the workspace.
type opened struct {
	loc i18n.Locale
	ws  *session.Workspace
	r   *refs.Resolver
}

// open opens the workspace's session.
func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{loc: st.Locale, ws: ws, r: refs.New(st, ws, c)}, nil
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// pageArgs completes the arguments of a command taking pages.
func pageArgs(st *app.State) complete.Spec {
	return complete.Spec{Rest: refs.CompletePages(st)}
}

// listedPage is a page of a list, as the views open it.
type listedPage struct {
	id   uuid.UUID
	name string
	// path is where the reader says it is (team.example.com/Specs/Roadmap);
	// its name when empty.
	path string
}

// pagesView shows rows in a table whose Enter opens the page of a row in
// the reader, and ctrl+o prints it with its pictures; pages[i] is the
// page of rows[i], with a zero id for a row that is no page (a folder).
func (o *opened) pagesView(
	ctx context.Context,
	st *app.State,
	env tui.Env,
	title string,
	columns []string,
	rows [][]string,
	pages []listedPage,
) error {
	table := tui.NewTable(env, columns, rows).Title(title).
		OnOpen(func(row int) tea.Cmd {
			if pages[row].id == uuid.Nil {
				return nil
			}
			return openPage(ctx, st, o, env, pages[row])
		}).
		OnPreview(func(row int) tea.Cmd {
			if pages[row].id == uuid.Nil {
				return nil
			}
			return previewPage(ctx, st, o, env, pages[row])
		})
	_, err := env.Run(ctx, table)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// list prints rows, the items of raw, in a table that opens the pages in
// the interactive mode (pagesView), as a list otherwise.
func (o *opened) list(
	ctx context.Context,
	st *app.State,
	title, empty string,
	columns []string,
	rows [][]string,
	raw []any,
	pages []listedPage,
) error {
	if env, views := st.Printer.Views(); views && len(rows) > 0 {
		return o.pagesView(ctx, st, env, title, columns, rows, pages)
	}
	w := st.Printer.List(columns...).Empty(empty)
	for i := range rows {
		if err := w.Add(raw[i], rows[i]...); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// day is a time as the lists show it.
func day(loc i18n.Locale, t time.Time) string {
	return i18n.Moment(loc, t.Local())
}

// pageDetails is a page as bp d show prints it in JSON.
type pageDetails struct {
	api.DocumentsDocumentDetailsOutput

	Path     string `json:"path"`
	Version  int64  `json:"version"`
	Markdown string `json:"markdown"`
}

// trashedAt is when an item went to the trash, as the lists show it.
func trashedAt(loc i18n.Locale, t *time.Time) string {
	if t == nil {
		return "-"
	}
	return day(loc, *t)
}

// withPage runs do on the page the first argument of cmd names, with the
// other arguments. In the interactive mode, run without arguments, a
// form asks for the page, then another for the fields more gives for it
// (completed from it). want is the number of arguments, the page
// included; -1 for any number.
func withPage(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	want int,
	more func(o *opened, page *api.DocumentsDocumentDetailsOutput) []app.Field,
	do func(o *opened, page *api.DocumentsDocumentDetailsOutput, args []string) error,
) error {
	given := cmd.Args().Len() > 0
	if given && want >= 0 && cmd.Args().Len() != want {
		return usage(st, cmd)
	}
	args, err := st.Args(ctx, cmd,
		app.Field{Title: st.Locale.Get("Page"), Required: true, Complete: refs.CompletePages(st)})
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	page, err := o.r.Page(ctx, args[0])
	if err != nil {
		return err
	}
	if !given && more != nil {
		if fields := more(o, page); len(fields) > 0 {
			rest, errArgs := st.Args(ctx, cmd, fields...)
			if errArgs != nil {
				return errArgs
			}
			for len(rest) > 0 && rest[len(rest)-1] == "" {
				rest = rest[:len(rest)-1]
			}
			args = append(args, rest...)
		}
	}
	if want >= 0 && len(args) != want {
		return usage(st, cmd)
	}
	return do(o, page, args[1:])
}
