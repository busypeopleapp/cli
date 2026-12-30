package docs

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// indent is the indentation of a level of the tree.
const indent = "  "

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the folders and pages of a folder"),
		ArgsUsage: loc.Get("[folder]"),
		Description: loc.Get(
			"Without folder, the root. --tree lists the folders under it too, as deep as they go (100 entries at most); --project lists the pages linked to a project instead. In the interactive view, as in a file explorer, Enter opens a folder or a page, Backspace goes up to the parent folder, and ctrl+o previews a page with its pictures.",
		),
		Flags: append(app.ListFlags(loc),
			&cli.BoolFlag{Name: flagTree, Aliases: []string{"t"}, Usage: loc.Get("lists the subfolders' content too")},
			&cli.StringFlag{
				Name: refs.FlagProject, Aliases: []string{"p"},
				Usage: loc.Get("lists the pages linked to this `project` instead"),
			},
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			if cmd.IsSet(refs.FlagProject) {
				return o.projectPages(ctx, st, cmd)
			}
			folder, err := o.r.Folder(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			depth := 0
			if cmd.Bool(flagTree) {
				depth = -1
			}
			if env, views := st.Printer.Views(); views {
				return o.explore(ctx, st, env, folder, depth)
			}
			entries, err := o.r.Walk(ctx, folderID(folder), depth)
			if err != nil {
				return err
			}
			rows, _ := entryRows(st, entries, false)
			w := st.Printer.List(entryColumns(st)...).Empty(loc.Get("No page."))
			for i := range rows {
				if err = w.Add(entries[i], rows[i]...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteFolders(st)},
		Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)},
	})
}

// entryColumns are the columns of bp d ls.
func entryColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("ID"), loc.Get("KIND"), loc.Get("NAME"), loc.Get("UPDATED")}
}

// entryRows are the rows of the folders and pages of bp d ls, and the
// pages they open (a zero one for a folder). Names are paths, or, when
// indented, names indented under their folder.
func entryRows(st *app.State, entries []refs.Entry, indented bool) ([][]string, []listedPage) {
	loc := st.Locale
	rows := make([][]string, len(entries))
	pages := make([]listedPage, len(entries))
	for i, e := range entries {
		name := e.Path
		if indented {
			name = strings.Repeat(indent, e.Level) + e.Path[strings.LastIndex(e.Path, refs.PathSeparator)+1:]
		}
		if e.Folder != nil {
			rows[i] = []string{
				e.Folder.Id.String(),
				loc.Get("folder"),
				name + refs.PathSeparator,
				day(loc, e.Folder.UpdatedAt),
			}
			continue
		}
		kind := loc.Get("page")
		if e.Page.IsLink {
			kind = loc.Get("link")
		}
		rows[i] = []string{e.Page.Id.String(), kind, name, day(loc, e.Page.UpdatedAt)}
		pages[i] = listedPage{id: e.Page.Id, name: e.Page.Name}
	}
	return rows, pages
}

func (o *opened) projectPages(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	p, err := o.r.Project(ctx, cmd.String(refs.FlagProject))
	if err != nil {
		return err
	}
	var docs []api.DocumentsDocumentOutput
	err = paging.Fetch(ctx, opts.Options,
		func(ctx context.Context, rng string) (paging.Page[api.DocumentsDocumentOutput], error) {
			res, errList := o.r.Client().DocumentsGetWithResponse(ctx, &api.DocumentsGetParams{
				XBusypeopleWorkspace: o.r.Workspace(), Project: &p.Id, Range: &rng,
			})
			if errList != nil {
				return paging.Page[api.DocumentsDocumentOutput]{}, errList
			}
			return paging.Page[api.DocumentsDocumentOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(d api.DocumentsDocumentOutput) error {
			docs = append(docs, d)
			return nil
		})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return o.documents(ctx, st, loc.Get("Pages of %s", p.Name), loc.Get("No page linked to %s.", p.Slug), docs)
}

// documents lists pages: id, name, last change.
func (o *opened) documents(
	ctx context.Context,
	st *app.State,
	title, empty string,
	docs []api.DocumentsDocumentOutput,
) error {
	loc := st.Locale
	rows := make([][]string, len(docs))
	raw := make([]any, len(docs))
	pages := make([]listedPage, len(docs))
	for i, d := range docs {
		rows[i] = []string{d.Id.String(), d.Name, day(loc, d.UpdatedAt)}
		raw[i] = d
		pages[i] = listedPage{id: d.Id, name: d.Name}
	}
	return o.list(ctx, st, title, empty, []string{loc.Get("ID"), loc.Get("NAME"), loc.Get("UPDATED")}, rows, raw, pages)
}

func searchCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "search",
		Usage:     loc.Get("Search the pages by words of their names and text"),
		ArgsUsage: loc.Get("<words...>"),
		Description: loc.Get(
			"Pages whose name or text holds words starting with each one, best first.",
		),
		Flags: append(app.ListFlags(loc),
			&cli.StringSliceFlag{
				Name: flagLabel, Aliases: []string{"l"},
				Usage: loc.Get("pages with this `label`, category::value (repeat it)"),
			},
			&cli.StringFlag{
				Name:  flagLabels,
				Usage: loc.Get("a label `filter`, such as status::draft and not team::[ops, web]"),
			},
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, app.Field{Title: loc.Get("Words"), Required: true})
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return usage(st, cmd)
			}
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			params := api.DocumentsSearchGetParams{XBusypeopleWorkspace: o.r.Workspace(), Q: strings.Join(args, " ")}
			if labels := cmd.StringSlice(flagLabel); len(labels) > 0 {
				params.HasLabelValue = &labels
			}
			if cmd.IsSet(flagLabels) {
				params.Labels = new(cmd.String(flagLabels))
			}
			var found []api.DocumentsSearchResultOutput
			err = paging.Fetch(ctx, opts.Options,
				func(ctx context.Context, rng string) (paging.Page[api.DocumentsSearchResultOutput], error) {
					params.Range = &rng
					res, errList := o.r.Client().DocumentsSearchGetWithResponse(ctx, &params)
					if errList != nil {
						return paging.Page[api.DocumentsSearchResultOutput]{}, errList
					}
					return paging.Page[api.DocumentsSearchResultOutput]{
						Items:        paging.Body(res.JSON200, res.JSON206).List,
						ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
					}, nil
				},
				func(d api.DocumentsSearchResultOutput) error {
					found = append(found, d)
					return nil
				})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			rows := make([][]string, len(found))
			raw := make([]any, len(found))
			pages := make([]listedPage, len(found))
			excerpts := o.excerpts(ctx, st, found)
			for i, d := range found {
				rows[i] = []string{d.Id.String(), d.Name, excerpts[i]}
				raw[i] = d
				pages[i] = listedPage{id: d.Id, name: d.Name}
			}
			return o.list(ctx, st, loc.Get("Pages"), loc.Get("No page found."),
				[]string{loc.Get("ID"), loc.Get("NAME"), loc.Get("EXCERPT")}, rows, raw, pages)
		},
	}
}

// excerpts are the excerpts of the pages found as the table shows them:
// what they mention named, without the marks around the words found. JSON
// takes them from the pages.
func (o *opened) excerpts(ctx context.Context, st *app.State, found []api.DocumentsSearchResultOutput) []string {
	excerpts := make([]string, len(found))
	if m := st.Printer.Mode(); m == output.JSON || m == output.JSONL {
		return excerpts
	}
	for i, d := range found {
		excerpts[i] = d.Excerpt
	}
	excerpts = o.r.Excerpts(ctx, excerpts)
	for i, e := range excerpts {
		excerpts[i] = blocks.Unmarked(e)
	}
	return excerpts
}

func recentCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "recent",
		Usage: loc.Get("List the pages I opened last"),
		Action: func(ctx context.Context, _ *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.r.Client().DocumentsRecentGetWithResponse(ctx,
				&api.DocumentsRecentGetParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			var recent []api.DocumentsRecentDocumentOutput
			if res.JSON200 != nil {
				recent = res.JSON200.List
			}
			rows := make([][]string, len(recent))
			raw := make([]any, len(recent))
			pages := make([]listedPage, len(recent))
			for i, d := range recent {
				rows[i] = []string{d.Id.String(), d.Name, day(loc, d.OpenedAt)}
				raw[i] = d
				pages[i] = listedPage{id: d.Id, name: d.Name}
			}
			return o.list(ctx, st, loc.Get("Recent pages"), loc.Get("No page opened yet."),
				[]string{loc.Get("ID"), loc.Get("NAME"), loc.Get("OPENED")}, rows, raw, pages)
		},
	}
}

func favoritesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "favorites",
		Aliases: []string{"fav"},
		Usage:   loc.Get("List my favorite pages"),
		Action: func(ctx context.Context, _ *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.r.Client().DocumentsFavoritesGetWithResponse(ctx,
				&api.DocumentsFavoritesGetParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			var docs []api.DocumentsDocumentOutput
			if res.JSON200 != nil {
				docs = res.JSON200.List
			}
			return o.documents(ctx, st, loc.Get("Favorite pages"), loc.Get("No favorite page."), docs)
		},
	}
}

func sharedCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "shared",
		Usage: loc.Get("List the pages and folders shared with me"),
		Description: loc.Get(
			"Those I see while I don't see the folder they are in, so bp d ls doesn't list them.",
		),
		Action: func(ctx context.Context, _ *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.r.Client().DocumentsSharedGetWithResponse(ctx,
				&api.DocumentsSharedGetParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			shared := paging.Body(res.JSON200, res.JSON206)
			if shared == nil {
				shared = &api.DocumentsSharedOutput{}
			}
			var rows [][]string
			var raw []any
			var pages []listedPage
			for _, f := range shared.Folders {
				rows = append(rows, []string{f.Id.String(), loc.Get("folder"), f.Name + refs.PathSeparator})
				raw = append(raw, f)
				pages = append(pages, listedPage{})
			}
			for _, d := range shared.Documents {
				rows = append(rows, []string{d.Id.String(), loc.Get("page"), d.Name})
				raw = append(raw, d)
				pages = append(pages, listedPage{id: d.Id, name: d.Name})
			}
			return o.list(ctx, st, loc.Get("Shared with me"), loc.Get("Nothing shared with me."),
				[]string{loc.Get("ID"), loc.Get("KIND"), loc.Get("NAME")}, rows, raw, pages)
		},
	}
}

func templatesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "templates",
		Usage: loc.Get("List the templates"),
		Commands: []*cli.Command{{
			Name:    verbList,
			Aliases: []string{"ls"},
			Usage:   loc.Get("List the templates, the pages bp d create --template starts from"),
			Action: func(ctx context.Context, _ *cli.Command) error {
				o, err := open(ctx, st)
				if err != nil {
					return err
				}
				res, err := o.r.Client().DocumentsTemplatesGetWithResponse(ctx,
					&api.DocumentsTemplatesGetParams{XBusypeopleWorkspace: o.r.Workspace()})
				if err != nil {
					return st.APIError(o.ws, err)
				}
				var docs []api.DocumentsDocumentOutput
				if res.JSON200 != nil {
					docs = res.JSON200.List
				}
				return o.documents(ctx, st, loc.Get("Templates"), loc.Get("No template."), docs)
			},
		}},
	}
}
