package docs

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
)

// maxImport is the largest file the server imports, 1 MiB.
const maxImport = 1 << 20

// The import formats, as --format takes them.
const (
	importMarkdown = "md"
	importHTML     = "html"
)

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "create",
		Aliases:   []string{"new"},
		Usage:     loc.Get("Create a page"),
		ArgsUsage: loc.Get("<title>"),
		Description: loc.Get(
			"Empty, or holding the text of --body, --body-file or --editor, or a copy of the page of --template. In the root without --folder.",
		),
		Flags: append([]cli.Flag{
			folderFlag(loc.Get("creates it in this `folder`")),
			&cli.StringFlag{Name: flagTemplate, Usage: loc.Get("starts from this template, or any `page`")},
			&cli.StringFlag{
				Name: refs.FlagProject, Aliases: []string{"p"},
				Usage: loc.Get("links it to this `project`"),
			},
		}, richtext.Flags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return runCreate(ctx, st, cmd)
		},
	}, complete.Spec{Flags: map[string]complete.Func{
		flagFolder:       refs.CompleteFolders(st),
		flagTemplate:     refs.CompletePages(st),
		refs.FlagProject: refs.CompleteProjects(st),
	}})
}

// runCreate is bp d create.
func runCreate(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd,
		app.Field{Title: loc.Get("Title"), Required: true},
		app.Field{Title: loc.Get("Folder (optional)"), Flag: flagFolder, Complete: refs.CompleteFolders(st)},
	)
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return usage(st, cmd)
	}
	if cmd.IsSet(flagTemplate) && richtext.Given(cmd) {
		return app.UsageError{Err: loc.Errorf("give --template or the page's text, not both")}
	}
	text, given, err := richtext.Read(ctx, st, cmd, "")
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	body := api.DocumentsPostDocumentInput{Name: args[0]}
	if body.Folder, err = o.folder(ctx, cmd.String(flagFolder)); err != nil {
		return err
	}
	if cmd.IsSet(flagTemplate) {
		template, errTemplate := o.r.Page(ctx, cmd.String(flagTemplate))
		if errTemplate != nil {
			return errTemplate
		}
		body.Template = &template.Id
	}
	res, err := o.r.Client().DocumentsPostWithResponse(ctx,
		&api.DocumentsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	page := res.JSON201
	if given && strings.TrimSpace(text) != "" {
		if _, err = o.r.SavePage(ctx, page.Id, text, 0); err != nil {
			return err
		}
	}
	if err = o.linkProject(ctx, st, cmd, page.Id); err != nil {
		return err
	}
	return st.Printer.Message(page, loc.Get("page %s created (%s)", o.r.PagePath(ctx, page), page.Id))
}

func importCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "import",
		Usage:     loc.Get("Import Markdown or HTML files as pages"),
		ArgsUsage: loc.Get("<file...>"),
		Description: loc.Get(
			"Each file makes a page named after its first heading (the title of HTML), else its file name; - reads stdin. The format comes from the extension (.html, .htm), else --format. 1 MiB a file at most.",
		),
		Flags: []cli.Flag{
			folderFlag(loc.Get("imports them in this `folder`")),
			&cli.StringFlag{Name: flagFormat, Aliases: []string{"f"}, Usage: loc.Get("the `format`: md or html")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() == 0 {
				return usage(st, cmd)
			}
			format := cmd.String(flagFormat)
			if format != "" && format != importMarkdown && format != importHTML {
				return app.UsageError{Err: loc.Errorf("--format takes md or html")}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			folder, err := o.folder(ctx, cmd.String(flagFolder))
			if err != nil {
				return err
			}
			for _, name := range cmd.Args().Slice() {
				if err = o.importFile(ctx, st, name, format, folder); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// importFile imports the file name as a page of folder.
func (o *opened) importFile(ctx context.Context, st *app.State, name, format string, folder *uuid.UUID) error {
	loc := st.Locale
	var data []byte
	var err error
	if name == richtext.Stdin {
		data, err = io.ReadAll(st.Stdin)
	} else {
		data, err = os.ReadFile(filepath.Clean(name))
	}
	if err != nil {
		return loc.Errorf("can't read %s: %v", name, err)
	}
	if len(data) > maxImport {
		return loc.Errorf("%s is larger than 1 MiB, the most a page imports", name)
	}
	body := api.DocumentsImportInput{
		Content: string(data), Folder: folder, Format: api.DocumentsImportInputFormatMarkdown,
	}
	ext := strings.ToLower(filepath.Ext(name))
	if format == importHTML || (format == "" && (ext == ".html" || ext == ".htm")) {
		body.Format = api.DocumentsImportInputFormatHtml
	}
	if !hasTitle(string(data), body.Format) && name != richtext.Stdin {
		body.Name = new(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
	}
	res, err := o.r.Client().DocumentsImportPostWithResponse(ctx,
		&api.DocumentsImportPostParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	page := res.JSON201
	return st.Printer.Message(page, loc.Get("%s imported as %s (%s)", name, o.r.PagePath(ctx, page), page.Id))
}

func editCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbEdit,
		Usage:     loc.Get("Change the text of a page"),
		ArgsUsage: loc.Get("<page>"),
		Description: loc.Get(
			"Its Markdown, from --body or --body-file, or written in the editor (--editor, and by default in the interactive mode), is saved as a new version. If someone saved the page meanwhile, nothing is saved and bp exits with code 6: read it again and write the change on it.",
		),
		Flags: richtext.Flags(st),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return runEdit(ctx, st, cmd)
		},
	}, pageArgs(st))
}

// runEdit is bp d edit.
func runEdit(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(
		ctx,
		cmd,
		app.Field{Title: loc.Get("Page"), Required: true, Complete: refs.CompletePages(st)},
	)
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return usage(st, cmd)
	}
	_, views := st.Printer.Views()
	if !richtext.Given(cmd) && !views {
		return app.UsageError{Err: loc.Errorf("give the text with --body, --body-file or --editor")}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	page, err := o.r.Page(ctx, args[0])
	if err != nil {
		return err
	}
	current, err := o.r.PageMarkdown(ctx, page.Id)
	if err != nil {
		return err
	}
	var text string
	if richtext.Given(cmd) {
		text, _, err = richtext.Read(ctx, st, cmd, current.Markdown)
	} else {
		text, err = richtext.Edit(ctx, st, current.Markdown)
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == strings.TrimSpace(current.Markdown) {
		return st.Printer.Message(page, loc.Get("page %s unchanged", page.Name))
	}
	version, err := o.r.SavePage(ctx, page.Id, text, current.Version)
	if err != nil {
		return err
	}
	return st.Printer.Message(page, loc.Get("page %s saved (version %d)", page.Name, version))
}

func renameCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "rename",
		Aliases:   []string{"mv"},
		Usage:     loc.Get("Rename a page"),
		ArgsUsage: loc.Get("<page> <title>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Page"), Required: true, Complete: refs.CompletePages(st)},
				app.Field{Title: loc.Get("New title"), Required: true},
			)
			if err != nil {
				return err
			}
			if len(args) != 2 { //nolint:mnd // A page and its title.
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
			res, err := o.r.Client().DocumentsDocumentIdPatchWithResponse(ctx, page.Id,
				&api.DocumentsDocumentIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.DocumentsPatchDocumentInput{Name: &args[1]})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("page %s renamed %s", page.Name, args[1]))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompletePages(st)}})
}

func moveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "move",
		Usage:     loc.Get("Move a page to another folder, or link it into one more"),
		ArgsUsage: loc.Get("<page>"),
		Description: loc.Get(
			"--to moves the page to the folder (/ for the root); with --link, the page stays where it is and shows in that folder too. --unlink takes it out of a folder it is linked into.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagTo, Usage: loc.Get("the `folder` to move it to")},
			&cli.BoolFlag{Name: flagLink, Usage: loc.Get("links it into the folder of --to instead")},
			&cli.StringFlag{Name: flagUnlink, Usage: loc.Get("unlinks it from this `folder`")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return runMove(ctx, st, cmd)
		},
	}, complete.Spec{
		Args: []complete.Func{refs.CompletePages(st)},
		Flags: map[string]complete.Func{
			flagTo:     refs.CompleteFolders(st),
			flagUnlink: refs.CompleteFolders(st),
		},
	})
}

// runMove is bp d move.
func runMove(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 1 {
		return usage(st, cmd)
	}
	if cmd.IsSet(flagTo) == cmd.IsSet(flagUnlink) {
		return app.UsageError{Err: loc.Errorf("give --to or --unlink")}
	}
	if cmd.Bool(flagLink) && !cmd.IsSet(flagTo) {
		return app.UsageError{Err: loc.Errorf("--link goes with --to")}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	page, err := o.r.Page(ctx, cmd.Args().First())
	if err != nil {
		return err
	}
	if cmd.IsSet(flagUnlink) {
		return o.unlink(ctx, st, page, cmd.String(flagUnlink))
	}
	to := cmd.String(flagTo)
	folder, err := o.folder(ctx, to)
	if err != nil {
		return err
	}
	if cmd.Bool(flagLink) {
		if folder == nil {
			return app.UsageError{Err: loc.Errorf("a page can't be linked into the root: move it there")}
		}
		_, err = o.r.Client().DocumentsDocumentIdFoldersFolderIdPutWithResponse(ctx, page.Id, *folder,
			&api.DocumentsDocumentIdFoldersFolderIdPutParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(page, loc.Get("page %s linked into %s", page.Name, to))
	}
	_, err = o.r.Client().DocumentsDocumentIdMovePostWithResponse(ctx, page.Id,
		&api.DocumentsDocumentIdMovePostParams{XBusypeopleWorkspace: o.r.Workspace()},
		api.DocumentsMoveDocumentInput{Folder: folder})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(page, loc.Get("page %s moved to %s", page.Name, to))
}

// unlink takes page out of the folder ref names.
func (o *opened) unlink(
	ctx context.Context,
	st *app.State,
	page *api.DocumentsDocumentDetailsOutput,
	ref string,
) error {
	folder, err := o.r.Folder(ctx, ref)
	if err != nil {
		return err
	}
	if folder == nil {
		return app.UsageError{Err: st.Locale.Errorf("a page is never linked into the root")}
	}
	_, err = o.r.Client().DocumentsDocumentIdFoldersFolderIdDeleteWithResponse(ctx, page.Id, folder.Id,
		&api.DocumentsDocumentIdFoldersFolderIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(page, st.Locale.Get("page %s unlinked from %s", page.Name, ref))
}

// folder is the id of the folder ref names, nil for the root.
func (o *opened) folder(ctx context.Context, ref string) (*uuid.UUID, error) {
	folder, err := o.r.Folder(ctx, ref)
	if err != nil || folder == nil {
		return nil, err
	}
	return &folder.Id, nil
}

// linkProject links the page id to the project of --project, if given.
func (o *opened) linkProject(ctx context.Context, st *app.State, cmd *cli.Command, id uuid.UUID) error {
	if !cmd.IsSet(refs.FlagProject) {
		return nil
	}
	p, err := o.r.Project(ctx, cmd.String(refs.FlagProject))
	if err != nil {
		return err
	}
	_, err = o.r.Client().DocumentsDocumentIdProjectsProjectPutWithResponse(ctx, id, p.Id,
		&api.DocumentsDocumentIdProjectsProjectPutParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return nil
}

// folderFlag is --folder, with its usage.
func folderFlag(usage string) cli.Flag {
	return &cli.StringFlag{Name: flagFolder, Usage: usage}
}

// hasTitle tells whether the server names a page imported from text: by
// its first heading, or the title of HTML.
func hasTitle(text string, format api.DocumentsImportInputFormat) bool {
	if format == api.DocumentsImportInputFormatHtml {
		lower := strings.ToLower(text)
		return strings.Contains(lower, "<title>") || strings.Contains(lower, "<h1")
	}
	for line := range strings.Lines(text) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			return true
		}
	}
	return false
}
