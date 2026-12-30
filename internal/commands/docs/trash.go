package docs

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
)

func trashCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "trash",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Put pages in the trash"),
		ArgsUsage: loc.Get("<page...>"),
		Description: loc.Get(
			"bp d restore takes them out; bp d trash ls lists the trash, bp d trash empty deletes it for good. A page named ls or empty is written with its path: /ls. Without arguments in the interactive mode, the trash opens: r restores, d deletes for good.",
		),
		Commands: []*cli.Command{trashListCommand(st), trashEmptyCommand(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if done, err := openTrash(ctx, st, cmd); done {
				return err
			}
			if cmd.Args().Len() == 0 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			for _, ref := range cmd.Args().Slice() {
				page, errPage := o.r.Page(ctx, ref)
				if errPage != nil {
					return errPage
				}
				_, err = o.r.Client().DocumentsDocumentIdDeleteWithResponse(ctx, page.Id,
					&api.DocumentsDocumentIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
				if err != nil {
					return st.APIError(o.ws, err)
				}
				if err = st.Printer.Message(page, loc.Get("page %s put in the trash", page.Name)); err != nil {
					return err
				}
			}
			return nil
		},
	}, pageArgs(st))
}

func trashListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the pages and folders in the trash"),
		Action: func(ctx context.Context, _ *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			trash, err := o.trash(ctx, st)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("KIND"), loc.Get("NAME"), loc.Get("TRASHED")).
				Empty(loc.Get("The trash is empty."))
			for _, f := range trash.Folders {
				if err = w.Add(
					f,
					f.Id.String(),
					loc.Get("folder"),
					f.Name+refs.PathSeparator,
					trashedAt(loc, f.TrashedAt),
				); err != nil {
					return err
				}
			}
			for _, d := range trash.Documents {
				if err = w.Add(d, d.Id.String(), loc.Get("page"), d.Name, trashedAt(loc, d.TrashedAt)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func trashEmptyCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "empty",
		Usage: loc.Get("Delete every page and folder of the trash for good"),
		Description: loc.Get(
			"Those I manage, as bp d trash ls lists them. They can't be restored.",
		),
		Action: func(ctx context.Context, _ *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			trash, err := o.trash(ctx, st)
			if err != nil {
				return err
			}
			n := len(trash.Documents) + len(trash.Folders)
			if n == 0 {
				return st.Printer.Message(trash, loc.Get("The trash is empty."))
			}
			question := loc.GetN(
				"Delete %d item of the trash for good?",
				"Delete the %d items of the trash for good?",
				n, n,
			)
			if err = st.Confirm(ctx, question); err != nil {
				return err
			}
			res, err := o.r.Client().DocumentsTrashPurgePostWithResponse(ctx,
				&api.DocumentsTrashPurgePostParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.DocumentsPurgeTrashInput{All: new(true)})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("trash emptied"))
		},
	}
}

func restoreCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      verbRestore,
		Usage:     loc.Get("Take pages out of the trash"),
		ArgsUsage: loc.Get("<page...>"),
		Description: loc.Get(
			"A page is named by its id or its name, as bp d trash ls lists them. It goes back to its folder.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() == 0 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			for _, ref := range cmd.Args().Slice() {
				page, errPage := o.r.Trashed(ctx, ref)
				if errPage != nil {
					return errPage
				}
				_, err = o.r.Client().DocumentsDocumentIdRestorePostWithResponse(ctx, page.Id,
					&api.DocumentsDocumentIdRestorePostParams{XBusypeopleWorkspace: o.r.Workspace()})
				if err != nil {
					return st.APIError(o.ws, err)
				}
				if err = st.Printer.Message(page, loc.Get("page %s restored", page.Name)); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func purgeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "purge",
		Usage:     loc.Get("Delete pages of the trash for good"),
		ArgsUsage: loc.Get("<page...>"),
		Description: loc.Get(
			"A page is named by its id or its name, as bp d trash ls lists them. It can't be restored.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() == 0 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			var pages []*api.DocumentsDocumentOutput
			for _, ref := range cmd.Args().Slice() {
				page, errPage := o.r.Trashed(ctx, ref)
				if errPage != nil {
					return errPage
				}
				pages = append(pages, page)
			}
			question := loc.GetN(
				"Delete %d page for good?",
				"Delete %d pages for good?",
				len(pages), len(pages),
			)
			if err = st.Confirm(ctx, question); err != nil {
				return err
			}
			for _, page := range pages {
				_, err = o.r.Client().DocumentsDocumentIdPurgeDeleteWithResponse(ctx, page.Id,
					&api.DocumentsDocumentIdPurgeDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
				if err != nil {
					return st.APIError(o.ws, err)
				}
				if err = st.Printer.Message(page, loc.Get("page %s deleted for good", page.Name)); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// favoriteCommand is bp d favorite, or unfavorite when on is false.
func favoriteCommand(st *app.State, on bool) *cli.Command {
	loc := st.Locale
	t := toggle{name: "favorite", usage: loc.Get("Add pages to my favorites"), set: favorite,
		done: func(name string) string { return loc.Get("page %s added to my favorites", name) }}
	if !on {
		t = toggle{name: "unfavorite", usage: loc.Get("Take pages out of my favorites"), set: unfavorite,
			done: func(name string) string { return loc.Get("page %s taken out of my favorites", name) }}
	}
	return toggleCommand(st, t)
}

// followCommand is bp d follow, or unfollow when on is false.
func followCommand(st *app.State, on bool) *cli.Command {
	loc := st.Locale
	t := toggle{name: "follow", usage: loc.Get("Follow the changes of pages: I get notified of them"), set: follow,
		done: func(name string) string { return loc.Get("following page %s", name) }}
	if !on {
		t = toggle{name: "unfollow", usage: loc.Get("Stop following the changes of pages"), set: unfollow,
			done: func(name string) string { return loc.Get("no longer following page %s", name) }}
	}
	return toggleCommand(st, t)
}

// toggle is a command turning something of pages on or off.
type toggle struct {
	name, usage string
	// set makes the call for the page id.
	set func(ctx context.Context, o *opened, id uuid.UUID) error
	// done tells it was done to the page name.
	done func(name string) string
}

// toggleCommand is the command of t.
func toggleCommand(st *app.State, t toggle) *cli.Command {
	return complete.Set(&cli.Command{
		Name:      t.name,
		Usage:     t.usage,
		ArgsUsage: st.Locale.Get("<page...>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return eachPage(ctx, st, cmd, func(o *opened, page *api.DocumentsDocumentDetailsOutput) error {
				if err := t.set(ctx, o, page.Id); err != nil {
					return st.APIError(o.ws, err)
				}
				return st.Printer.Message(page, t.done(page.Name))
			})
		},
	}, pageArgs(st))
}

func templateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "template",
		Usage:     loc.Get("Make a page a template, or a page again"),
		ArgsUsage: loc.Get("<page> <on|off>"),
		Description: loc.Get(
			"bp d templates ls lists the templates; bp d create --template starts a page from one.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 2 { //nolint:mnd // A page and on or off.
				return usage(st, cmd)
			}
			var template bool
			switch cmd.Args().Get(1) {
			case "on":
				template = true
			case "off":
			default:
				return app.UsageError{Err: loc.Errorf("expected on or off, not %s", cmd.Args().Get(1))}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			page, err := o.r.Page(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			_, err = o.r.Client().DocumentsDocumentIdTemplatePutWithResponse(ctx, page.Id,
				&api.DocumentsDocumentIdTemplatePutParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.DocumentsPutTemplateInput{Template: template})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			if template {
				return st.Printer.Message(page, loc.Get("page %s is a template", page.Name))
			}
			return st.Printer.Message(page, loc.Get("page %s is no longer a template", page.Name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompletePages(st), complete.Words("on", "off")}})
}

// eachPage runs do on each page the arguments of cmd name.
func eachPage(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	do func(o *opened, page *api.DocumentsDocumentDetailsOutput) error,
) error {
	if cmd.Args().Len() == 0 {
		return usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	for _, ref := range cmd.Args().Slice() {
		page, errPage := o.r.Page(ctx, ref)
		if errPage != nil {
			return errPage
		}
		if err = do(o, page); err != nil {
			return err
		}
	}
	return nil
}

// trash reads the trash.
func (o *opened) trash(ctx context.Context, st *app.State) (*api.DocumentsTrashOutput, error) {
	res, err := o.r.Client().DocumentsTrashGetWithResponse(ctx,
		&api.DocumentsTrashGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	if res.JSON200 == nil {
		return &api.DocumentsTrashOutput{}, nil
	}
	return res.JSON200, nil
}

func favorite(ctx context.Context, o *opened, id uuid.UUID) error {
	_, err := o.r.Client().DocumentsDocumentIdFavoritePutWithResponse(ctx, id,
		&api.DocumentsDocumentIdFavoritePutParams{XBusypeopleWorkspace: o.r.Workspace()})
	return err
}

func unfavorite(ctx context.Context, o *opened, id uuid.UUID) error {
	_, err := o.r.Client().DocumentsDocumentIdFavoriteDeleteWithResponse(ctx, id,
		&api.DocumentsDocumentIdFavoriteDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
	return err
}

func follow(ctx context.Context, o *opened, id uuid.UUID) error {
	_, err := o.r.Client().DocumentsDocumentIdFollowPutWithResponse(ctx, id,
		&api.DocumentsDocumentIdFollowPutParams{XBusypeopleWorkspace: o.r.Workspace()})
	return err
}

func unfollow(ctx context.Context, o *opened, id uuid.UUID) error {
	_, err := o.r.Client().DocumentsDocumentIdFollowDeleteWithResponse(ctx, id,
		&api.DocumentsDocumentIdFollowDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
	return err
}
