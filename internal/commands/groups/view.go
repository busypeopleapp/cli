package groups

import (
	"context"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/tui"
)

// view opens the interactive list of groups, read again with list: Enter
// shows one, m opens its members, and the other keys are the admins'.
func (o *opened) view(
	ctx context.Context, env tui.Env, groups []group, list func(ctx context.Context) ([]group, error),
) error {
	loc := o.st.Locale
	return tui.Records[group]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Groups"), Columns: columns(o.st), Row: row, List: list,
		Open: func(g group) tea.Cmd { return o.open(ctx, env, g) },
		Actions: []tui.RecordAction[group]{
			{Key: "m", Help: loc.Get("members"), Run: func(ctx context.Context, env tui.Env, g group) (string, error) {
				return "", o.membersView(ctx, env, g, paging.Options{All: true})
			}},
			{Key: "n", Help: loc.Get("new"), Always: true, Run: o.createIn},
			{Key: "e", Help: loc.Get("edit"), Run: o.editIn},
			{Key: "d", Help: loc.Get("delete"), Run: func(ctx context.Context, env tui.Env, g group) (string, error) {
				if err := o.st.ConfirmIn(ctx, env, removeQuestion(o.st, g.Name)); err != nil {
					return "", err //nolint:wrapcheck // An aborted form, as is.
				}
				return o.remove(ctx, g)
			}},
		},
	}.Show(ctx, env, groups)
}

// open opens the details of a group in the reader, with its members.
func (o *opened) open(ctx context.Context, env tui.Env, g group) tea.Cmd {
	return o.st.Printer.OpenMarkdown(ctx, env, g.Name, func(ctx context.Context) (string, error) {
		members, err := o.members(ctx, g.Id, paging.Options{All: true})
		if err != nil {
			return "", err
		}
		return output.FieldsMarkdown(o.fields(g, members)), nil
	}, nil, nil)
}

func (o *opened) createIn(ctx context.Context, env tui.Env, _ group) (string, error) {
	var in api.WorkspacesPostGroupInput
	var ids []uuid.UUID
	if err := o.askNew(ctx, env, &in, &ids); err != nil {
		return "", err
	}
	g, err := o.create(ctx, in, ids)
	if err != nil {
		return "", err
	}
	return created(o.st, *g), nil
}

func (o *opened) editIn(ctx context.Context, env tui.Env, g group) (string, error) {
	changes, err := o.ask(ctx, env, g)
	if err != nil {
		return "", err
	}
	if len(changes) == 0 {
		return "", tui.ErrAborted
	}
	now, err := o.update(ctx, g, changes)
	if err != nil {
		return "", err
	}
	return o.st.Locale.Get("%s changed", now.Name), nil
}

// membersView opens the interactive list of the members of g: a adds
// some, d removes one.
func (o *opened) membersView(ctx context.Context, env tui.Env, g group, opts paging.Options) error {
	loc := o.st.Locale
	list := func(ctx context.Context) ([]member, error) { return o.members(ctx, g.Id, opts) }
	members, err := list(ctx)
	if err != nil {
		return err
	}
	return tui.Records[member]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Members of %s", g.Name), Columns: memberColumns(o.st),
		Row: func(m member) []string { return memberRow(loc, m) }, List: list,
		Actions: []tui.RecordAction[member]{
			{
				Key: "a", Help: loc.Get("add"), Always: true,
				Run: func(ctx context.Context, env tui.Env, _ member) (string, error) { return o.addIn(ctx, env, g) },
			},
			{Key: "d", Help: loc.Get("remove"), Run: func(ctx context.Context, _ tui.Env, m member) (string, error) {
				if errRemove := removeMember(ctx, o.c, g.Id, m.UserId, o.r.Workspace()); errRemove != nil {
					return "", o.r.APIError(errRemove)
				}
				return loc.Get("%s removed from %s", named(m), g.Name), nil
			}},
		},
	}.Show(ctx, env, members)
}

// addIn adds members picked among those who aren't in g yet.
func (o *opened) addIn(ctx context.Context, env tui.Env, g group) (string, error) {
	loc := o.st.Locale
	in, err := o.members(ctx, g.Id, paging.Options{All: true})
	if err != nil {
		return "", err
	}
	ids, err := o.pickMembers(ctx, env, loc.Get("Members to add to %s", g.Name), in)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", tui.ErrAborted
	}
	if err = addMembers(ctx, o.c, g.Id, o.r.Workspace(), ids...); err != nil {
		return "", o.r.APIError(err)
	}
	return loc.GetN("%d member added to %s", "%d members added to %s", len(ids), len(ids), g.Name), nil
}
