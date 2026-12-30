// Package groups is bp groups: the groups of members of the workspace,
// which give access to pages and are mentioned at once, and for its
// admins making and changing them.
package groups

import (
	"context"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

const (
	flagName        = "name"
	flagDescription = "description"
	flagMember      = "member"
)

// Command is bp groups.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "groups",
		Aliases: []string{"g"},
		Usage:   loc.Get("List the groups of members, and manage them"),
		Description: loc.Get(
			"A group gives its members access to pages together, and is mentioned at once. It is named by its name or its id. Everything but list, show and members list is for the admins of the workspace. The groups of projects are bp pg; the pages a group reads first are bp d read-first --group.",
		),
		Commands: []*cli.Command{
			listCommand(st), showCommand(st), createCommand(st), updateCommand(st), removeCommand(st),
			membersCommand(st),
		},
	}
}

type (
	group  = api.WorkspacesGroupOutput
	member = api.WorkspacesGroupMemberOutput
)

// withMembers is a group and who is in it, for the JSON modes.
type withMembers struct {
	group

	Members []member `json:"members"`
}

// opened is a session on the workspace.
type opened struct {
	st *app.State
	r  *refs.Resolver
	c  *api.ClientWithResponses
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, r: refs.New(st, ws, c), c: c}, nil
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the groups, by name"),
		ArgsUsage: loc.Get("[search]"),
		Description: loc.Get(
			"The search is looked for in the names. In the interactive mode, a view: Enter shows a group, m opens its members, and for the admins n makes a group, e changes one, d deletes one.",
		),
		Flags: app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			search := strings.Join(cmd.Args().Slice(), " ")
			list := func(ctx context.Context) ([]group, error) { return o.list(ctx, search, opts.Options) }
			found, err := list(ctx)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return o.view(ctx, env, found, list)
			}
			w := st.Printer.List(append([]string{loc.Get("ID")}, columns(st)...)...).Empty(loc.Get("No group."))
			for _, g := range found {
				if err = w.Add(g, append([]string{g.Id.String()}, row(g)...)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func columns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("NAME"), loc.Get("MEMBERS"), loc.Get("DESCRIPTION")}
}

func row(g group) []string {
	return []string{g.Name, strconv.FormatInt(g.MembersCount, 10), deref(g.Description)}
}

// list reads the groups whose name holds search.
func (o *opened) list(ctx context.Context, search string, opts paging.Options) ([]group, error) {
	params := api.WorkspacesGroupsGetParams{XBusypeopleWorkspace: o.r.Workspace()}
	if search != "" {
		params.Text = &search
	}
	groups := []group{}
	err := paging.Fetch(ctx, opts,
		func(ctx context.Context, rng string) (paging.Page[group], error) {
			p := params
			p.Range = &rng
			res, err := o.c.WorkspacesGroupsGetWithResponse(ctx, &p)
			if err != nil {
				return paging.Page[group]{}, o.r.APIError(err)
			}
			return paging.Page[group]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(g group) error {
			groups = append(groups, g)
			return nil
		})
	return groups, err //nolint:wrapcheck // The API's error, or none.
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "show",
		Usage:     loc.Get("Show a group and its members"),
		ArgsUsage: loc.Get("<group>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, g, err := openGroup(ctx, st, cmd)
			if err != nil {
				return err
			}
			members, err := o.members(ctx, g.Id, paging.Options{All: true})
			if err != nil {
				return err
			}
			return st.Printer.Object(withMembers{*g, members}, o.fields(*g, members))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteGroups(st)}})
}

// openGroup opens the session, and finds the group of the only argument.
func openGroup(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *group, error) {
	args, err := st.Args(ctx, cmd, groupField(st))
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
	g, err := o.r.Group(ctx, args[0])
	return o, g, err
}

func groupField(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("Group"), Required: true, Complete: refs.CompleteGroups(st)}
}

func wrongArgs(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// fields are the details of g and its members.
func (o *opened) fields(g group, members []member) []output.Field {
	loc := o.st.Locale
	names := make([]string, len(members))
	for i, m := range members {
		names[i] = label(m)
	}
	return []output.Field{
		{Label: loc.Get("ID"), Value: g.Id.String()},
		{Label: loc.Get("Name"), Value: g.Name},
		{Label: loc.Get("Description"), Value: deref(g.Description)},
		{Label: loc.Get("Created"), Value: day(loc, g.CreatedAt)},
		{Label: loc.Get("Members"), Value: strings.Join(names, "\n")},
	}
}

// members reads who is in a group.
func (o *opened) members(ctx context.Context, id uuid.UUID, opts paging.Options) ([]member, error) {
	members := []member{}
	err := paging.Fetch(ctx, opts,
		func(ctx context.Context, rng string) (paging.Page[member], error) {
			res, err := o.c.WorkspacesGroupsGroupIdMembersGetWithResponse(ctx, id,
				&api.WorkspacesGroupsGroupIdMembersGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
			if err != nil {
				return paging.Page[member]{}, o.r.APIError(err)
			}
			return paging.Page[member]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(m member) error {
			members = append(members, m)
			return nil
		})
	return members, err //nolint:wrapcheck // The API's error, or none.
}
