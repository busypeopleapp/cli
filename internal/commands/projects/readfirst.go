package projects

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/memberscmd"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

func readFirstCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "read-first",
		Aliases: []string{"rf"},
		Usage:   loc.Get("Manage the pages to read first in a project"),
		Description: loc.Get(
			"Pages to read first are pinned on the project's home, in order. pin takes page ids; unpin and order take pinned pages by name or id.",
		),
		Commands: []*cli.Command{
			readFirstListCommand(st),
			pinCommand(st),
			unpinCommand(st),
			orderCommand(st),
		},
	}
}

func readFirstListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the pages to read first, in order"),
		ArgsUsage: loc.Get("<project>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			pages, err := pinned(ctx, st, ws, r, p.Id)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("UPDATED")).
				Empty(loc.Get("No page to read first."))
			for _, page := range pages {
				if err = w.Add(
					page,
					page.Id.String(),
					page.Name,
					i18n.Day(loc, page.UpdatedAt.Local()),
				); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

func pinCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "pin",
		Usage:     loc.Get("Pin pages to read first, after the others"),
		ArgsUsage: loc.Get("<project> <page id>..."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openPages(ctx, st, cmd)
			if err != nil {
				return err
			}
			ids := make([]uuid.UUID, 0, cmd.Args().Len()-1)
			for _, ref := range cmd.Args().Slice()[1:] {
				id, errID := uuid.Parse(ref)
				if errID != nil {
					return app.UsageError{Err: loc.Errorf("%s is not a page id", ref)}
				}
				ids = append(ids, id)
			}
			for _, id := range ids {
				err = memberscmd.NoContent(r.Client().ProjectsIdStartHereDocumentIdPutWithResponse(
					ctx, p.Id, id, &api.ProjectsIdStartHereDocumentIdPutParams{XBusypeopleWorkspace: r.Workspace()}))
				if err != nil {
					return st.APIError(ws, err)
				}
			}
			return st.Printer.Message(
				ids,
				loc.GetN("%d page pinned in %s", "%d pages pinned in %s", len(ids), len(ids), p.Name),
			)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

func unpinCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "unpin",
		Usage:     loc.Get("Unpin pages to read first"),
		ArgsUsage: loc.Get("<project> <page>..."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openPages(ctx, st, cmd)
			if err != nil {
				return err
			}
			pages, err := pinnedOf(ctx, st, ws, r, p.Id, cmd.Args().Slice()[1:])
			if err != nil {
				return err
			}
			names := make([]string, len(pages))
			for i, page := range pages {
				err = memberscmd.NoContent(r.Client().ProjectsIdStartHereDocumentIdDeleteWithResponse(
					ctx, p.Id, page.Id, &api.ProjectsIdStartHereDocumentIdDeleteParams{XBusypeopleWorkspace: r.Workspace()}),
				)
				if err != nil {
					return st.APIError(ws, err)
				}
				names[i] = page.Name
			}
			return st.Printer.Message(pages, loc.Get("unpinned from %s: %s", p.Name, strings.Join(names, ", ")))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}, Rest: completePinned(st)})
}

func orderCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "order",
		Usage:     loc.Get("Put pinned pages first, in this order; the others follow"),
		ArgsUsage: loc.Get("<project> <page>..."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openPages(ctx, st, cmd)
			if err != nil {
				return err
			}
			pages, err := pinnedOf(ctx, st, ws, r, p.Id, cmd.Args().Slice()[1:])
			if err != nil {
				return err
			}
			body := api.DocumentsProjectStartHereOrderInput{Ids: make([]uuid.UUID, len(pages))}
			for i, page := range pages {
				body.Ids[i] = page.Id
			}
			err = memberscmd.NoContent(r.Client().ProjectsIdStartHereOrderPutWithResponse(
				ctx, p.Id, &api.ProjectsIdStartHereOrderPutParams{XBusypeopleWorkspace: r.Workspace()}, body))
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(pages, loc.Get("pages to read first in %s ordered", p.Name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}, Rest: completePinned(st)})
}

// openPages checks that cmd has a project and pages, opens the session
// and resolves the project.
func openPages(
	ctx context.Context, st *app.State, cmd *cli.Command,
) (*session.Workspace, *refs.Resolver, *api.ProjectsProjectOutput, error) {
	if cmd.Args().Len() < 2 {
		return nil, nil, nil, usage(st, cmd)
	}
	ws, r, err := open(ctx, st)
	if err != nil {
		return nil, nil, nil, err
	}
	p, err := r.Project(ctx, cmd.Args().First())
	if err != nil {
		return nil, nil, nil, err
	}
	return ws, r, p, nil
}

// pinned returns a project's pages to read first.
func pinned(
	ctx context.Context, st *app.State, ws *session.Workspace, r *refs.Resolver, project uuid.UUID,
) ([]api.DocumentsStartHerePageOutput, error) {
	res, err := r.Client().ProjectsIdStartHereGetWithResponse(
		ctx, project, &api.ProjectsIdStartHereGetParams{XBusypeopleWorkspace: r.Workspace()})
	if err != nil {
		return nil, st.APIError(ws, err)
	}
	return res.JSON200.List, nil
}

// pinnedOf resolves pinned pages by name or id.
func pinnedOf(
	ctx context.Context, st *app.State, ws *session.Workspace, r *refs.Resolver, project uuid.UUID, refList []string,
) ([]api.DocumentsStartHerePageOutput, error) {
	pages, err := pinned(ctx, st, ws, r, project)
	if err != nil {
		return nil, err
	}
	out := make([]api.DocumentsStartHerePageOutput, len(refList))
	for i, ref := range refList {
		page, errPick := refs.Pick(st.Locale, ref, pages,
			func(p api.DocumentsStartHerePageOutput) (uuid.UUID, []string) { return p.Id, []string{p.Name} },
			st.Locale.Errorf("no page %s to read first: see bp p read-first ls", ref))
		if errPick != nil {
			return nil, errPick
		}
		out[i] = *page
	}
	return out, nil
}

// completePinned completes the pinned pages of the project of cmd's first
// argument.
func completePinned(st *app.State) complete.Func {
	return refs.Cached(st, func(cmd *cli.Command) string { return "project " + cmd.Args().First() + " read-first" },
		func(ctx context.Context, r *refs.Resolver, cmd *cli.Command) ([]complete.Value, error) {
			p, err := r.Project(ctx, cmd.Args().First())
			if err != nil {
				return nil, err
			}
			res, err := r.Client().ProjectsIdStartHereGetWithResponse(
				ctx, p.Id, &api.ProjectsIdStartHereGetParams{XBusypeopleWorkspace: r.Workspace()})
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, len(res.JSON200.List))
			for i, page := range res.JSON200.List {
				values[i] = refs.Named(page.Id, page.Name, "")
			}
			return values, nil
		})
}
