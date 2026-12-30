package admin

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
)

const flagDeleted = "deleted"

func workspacesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    cmdWorkspaces,
		Aliases: []string{"ws"},
		Usage:   loc.Get("The workspaces of the instance: create, change and delete them, and manage who is in them"),
		Description: loc.Get(
			"A workspace is named by its slug, its name when no other has it, or its id; a user by their email, their id, or me.",
		),
		Commands: []*cli.Command{
			workspaceListCommand(st), workspaceShowCommand(st), workspaceCreateCommand(st), workspaceUpdateCommand(st),
			workspaceDeleteCommand(st), workspaceRestoreCommand(st),
			membersCommand(st), adminsCommand(st), eraseCommand(st), exportCommand(st),
		},
	}
}

// labels are what a workspace shows by name: its plan, its storage, and
// how long it is kept once deleted.
type labels struct {
	plans, storages map[uuid.UUID]string
	purgeDays       int
}

// labels reads what list shows by name.
func (o *opened) labels(ctx context.Context, list ...workspace) (*labels, error) {
	l := &labels{plans: map[uuid.UUID]string{}, storages: map[uuid.UUID]string{}}
	var plans, storages, deleted bool
	for _, w := range list {
		plans, storages, deleted = plans || w.Plan != nil, storages || w.Storage != nil, deleted || w.DeletedAt != nil
	}
	if plans {
		found, err := o.plans(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range found {
			l.plans[p.Id] = p.Name
		}
	}
	if storages {
		found, err := o.storages(ctx)
		if err != nil {
			return nil, err
		}
		for _, s := range found {
			l.storages[s.Id] = s.Name
		}
	}
	if deleted {
		l.purgeDays = o.purgeDays(ctx)
	}
	return l, nil
}

func workspaceListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      cmdList,
		Aliases:   []string{aliasList},
		Usage:     loc.Get("List the workspaces in use, by slug"),
		ArgsUsage: loc.Get("[search]"),
		Description: loc.Get(
			"The search is looked for in the names. In the interactive mode, a view: Enter shows a workspace, m opens its members, n makes one, e changes one, d deletes one, r brings back a deleted one.",
		),
		Flags: append(app.ListFlags(loc), &cli.BoolFlag{
			Name: flagDeleted, Usage: loc.Get("the deleted ones instead, until they are gone for good"),
		}),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			query := api.WorkspacesGetParams{Deleted: new(cmd.Bool(flagDeleted))}
			if search := strings.Join(cmd.Args().Slice(), " "); search != "" {
				query.Name = &search
			}
			return o.listWorkspaces(ctx, query, opts.Options)
		},
	}
}

func (o *opened) listWorkspaces(ctx context.Context, query api.WorkspacesGetParams, opts paging.Options) error {
	loc := o.st.Locale
	found, err := o.workspaces(ctx, query, opts)
	if err != nil {
		return err
	}
	named, err := o.labels(ctx, found...)
	if err != nil {
		return err
	}
	if env, ok := o.st.Printer.Views(); ok && len(found) > 0 {
		return o.workspacesView(ctx, env, found, named, query, opts)
	}
	w := o.st.Printer.List(workspaceColumns(o.st)...).Empty(loc.Get("No workspace."))
	for _, item := range found {
		if err = w.Add(item, o.workspaceRow(item, named)...); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

func workspaceColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("SLUG"), loc.Get("NAME"), loc.Get("PLAN"), loc.Get("STORAGE"), loc.Get("STATE")}
}

func (o *opened) workspaceRow(w workspace, l *labels) []string {
	return []string{w.Slug, w.Name, nameOf(l.plans, w.Plan), nameOf(l.storages, w.Storage), o.stateText(w, l)}
}

// stateText is what the members may do in w, or how long it is kept.
func (o *opened) stateText(w workspace, l *labels) string {
	loc := o.st.Locale
	if w.DeletedAt != nil {
		return loc.Get("deleted, kept until %s",
			i18n.Day(loc, w.DeletedAt.AddDate(0, 0, l.purgeDays).Local()))
	}
	switch api.WorkspacesPatchIDInputState(w.State) {
	case api.WorkspacesPatchIDInputStateReadOnly:
		return loc.Get("read-only")
	case api.WorkspacesPatchIDInputStateLocked:
		return loc.Get("locked")
	case api.WorkspacesPatchIDInputStateActive:
	}
	return loc.Get("active")
}

func workspaceShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        cmdShow,
		Usage:       loc.Get("Show a workspace, in use or deleted"),
		ArgsUsage:   loc.Get("<workspace>"),
		Description: loc.Get("Who is in it: bp adm ws members ls."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, w, err := openWorkspace(ctx, st, cmd, nil)
			if err != nil {
				return err
			}
			shown, err := o.withLocale(ctx, *w)
			if err != nil {
				return err
			}
			l, err := o.labels(ctx, shown)
			if err != nil {
				return err
			}
			return st.Printer.Object(shown, o.workspaceFields(shown, l))
		},
	}, complete.Spec{Args: []complete.Func{complete.Union(completeWorkspaces(st, false), completeWorkspaces(st, true))}})
}

func (o *opened) workspaceFields(w workspace, l *labels) []output.Field {
	loc := o.st.Locale
	fields := []output.Field{
		{Label: loc.Get("ID"), Value: w.Id.String()},
		{Label: loc.Get("Name"), Value: w.Name},
		{Label: loc.Get("Slug"), Value: w.Slug},
		{Label: loc.Get("Address"), Value: w.Url},
	}
	if w.Description != "" {
		fields = append(fields, output.Field{Label: loc.Get("Description"), Value: w.Description})
	}
	if w.Locale != nil {
		fields = append(fields, output.Field{Label: loc.Get("Language"), Value: *w.Locale})
	}
	planName, storageName := nameOf(l.plans, w.Plan), nameOf(l.storages, w.Storage)
	if planName == "" {
		planName = loc.Get("none, so no limit")
	}
	if storageName == "" {
		storageName = loc.Get("none")
	}
	fields = append(fields,
		output.Field{Label: loc.Get("Plan"), Value: planName},
		output.Field{Label: loc.Get("Storage"), Value: storageName},
		output.Field{Label: loc.Get("State"), Value: o.stateText(w, l)},
	)
	if w.DeletedAt != nil {
		fields = append(fields, output.Field{
			Label: loc.Get("Deleted"), Value: i18n.Day(loc, w.DeletedAt.Local()),
		})
	}
	if w.Managed {
		fields = append(fields, output.Field{
			Label: loc.Get("Managed"), Value: loc.Get("outside the instance: it can't be changed here"),
		})
	}
	return fields
}

// openWorkspace opens the session, and finds the workspace of the only
// argument (deleted: see opened.workspace).
func openWorkspace(
	ctx context.Context, st *app.State, cmd *cli.Command, deleted *bool,
) (*opened, *workspace, error) {
	args, err := st.Args(ctx, cmd, workspaceField(st))
	if err != nil {
		return nil, nil, err
	}
	if len(args) != 1 || args[0] == "" {
		return nil, nil, wrongArgs(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, err
	}
	w, err := o.workspace(ctx, args[0], deleted)
	return o, w, err
}

func workspaceField(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("Workspace"), Required: true, Complete: completeWorkspaces(st, false)}
}
