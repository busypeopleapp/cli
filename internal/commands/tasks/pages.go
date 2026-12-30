package tasks

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// linkedPages is the most pages bp t pages ls reads.
const linkedPages = 200

func pagesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "pages",
		Usage: loc.Get("List, link and unlink the pages of a task"),
		Description: loc.Get(
			"A page is named by its id or its path (Specs/roadmap), as bp d ls shows them.",
		),
		Commands: []*cli.Command{
			pagesListCommand(st),
			pageLinkCommand(st, true),
			pageLinkCommand(st, false),
		},
	}
}

func pagesListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the pages linked to a task"),
		ArgsUsage: loc.Get("<task>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			t, err := o.task(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			pages, err := o.pages(ctx, st, t)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("UPDATED")).
				Empty(loc.Get("No page linked to %s.", number(t.Number)))
			for _, p := range pages {
				if err = w.Add(p, p.Id.String(), p.Name, day(loc, &p.UpdatedAt)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, taskCompletion(st))
}

// pageLinkCommand is bp t pages link, or unlink when link is false.
func pageLinkCommand(st *app.State, link bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:      "link",
		Usage:     loc.Get("Link pages to a task"),
		ArgsUsage: loc.Get("<task> <page>..."),
	}
	spec := complete.Spec{Args: []complete.Func{refs.CompleteTasks(st)}, Rest: refs.CompletePages(st)}
	if !link {
		cmd.Name, cmd.Usage = "unlink", loc.Get("Unlink pages from a task")
		spec.Rest = completeLinked(st)
	}
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		return runLink(ctx, st, cmd, link)
	}
	return complete.Set(cmd, spec)
}

// runLink is the action of bp t pages link, or unlink when link is false.
func runLink(ctx context.Context, st *app.State, cmd *cli.Command, link bool) error {
	loc := st.Locale
	if cmd.Args().Len() < 2 {
		return usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	t, err := o.task(ctx, cmd.Args().First())
	if err != nil {
		return err
	}
	ids, err := o.pageIDs(ctx, cmd.Args().Slice()[1:])
	if err != nil {
		return err
	}
	ws := o.r.Workspace()
	for _, id := range ids {
		if link {
			_, err = o.client().DocumentsDocumentIdTasksTaskIdPutWithResponse(ctx, id, t.Id,
				&api.DocumentsDocumentIdTasksTaskIdPutParams{XBusypeopleWorkspace: ws})
		} else {
			_, err = o.client().DocumentsDocumentIdTasksTaskIdDeleteWithResponse(ctx, id, t.Id,
				&api.DocumentsDocumentIdTasksTaskIdDeleteParams{XBusypeopleWorkspace: ws})
		}
		if err != nil {
			return st.APIError(o.ws, err)
		}
	}
	if link {
		return st.Printer.Message(ids, loc.GetN("%d page linked to %s", "%d pages linked to %s", len(ids),
			len(ids), number(t.Number)))
	}
	return st.Printer.Message(ids, loc.GetN("%d page unlinked from %s", "%d pages unlinked from %s", len(ids),
		len(ids), number(t.Number)))
}

// pageIDs are the ids of the pages refs name: ids or paths.
func (o *opened) pageIDs(ctx context.Context, refs []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(refs))
	for _, ref := range refs {
		page, err := o.r.Page(ctx, ref)
		if err != nil {
			return nil, err
		}
		ids = append(ids, page.Id)
	}
	return ids, nil
}

// pages lists the pages linked to t.
func (o *opened) pages(ctx context.Context, st *app.State, t *api.ProjectsTaskOutput) (
	[]api.DocumentsDocumentOutput, error,
) {
	rng := paging.Range(0, linkedPages)
	res, err := o.client().DocumentsGetWithResponse(ctx,
		&api.DocumentsGetParams{XBusypeopleWorkspace: o.r.Workspace(), Task: &t.Id, Range: &rng})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return paging.Body(res.JSON200, res.JSON206).List, nil
}

// completeLinked completes the pages linked to the task of the first
// argument.
func completeLinked(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		o, err := open(ctx, st)
		if err != nil {
			return nil, err
		}
		t, err := o.task(ctx, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		pages, err := o.pages(ctx, st, t)
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, len(pages))
		for i, p := range pages {
			values[i] = complete.Value{Value: p.Id.String(), Description: p.Name}
		}
		return values, nil
	}
}
