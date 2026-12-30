package members

import (
	"context"
	"errors"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

const (
	flagRole   = "role"
	flagStatus = "status"
	flagGroup  = "group"
	flagBots   = "bots"
	flagSort   = "sort"
)

// errEnough stops reading pages once there are enough members.
var errEnough = errors.New("enough members")

// orders are the values of --sort, and the server's.
var orders = map[string]api.WorkspacesMembersGetParamsOrder{
	"name":   api.WorkspacesMembersGetParamsOrderName,
	"joined": api.WorkspacesMembersGetParamsOrderJoined,
	"role":   api.WorkspacesMembersGetParamsOrderAdminsFirst,
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the members, by name"),
		ArgsUsage: loc.Get("[search]"),
		Description: loc.Get(
			"The words of the search, of 3 characters or more, are looked for in the names and emails. In the interactive mode, a view: Enter shows a member, and for the admins e changes them, a makes them an admin or takes it back, i sends their invitation again, x signs them out, d removes them.",
		),
		Flags: append(app.ListFlags(loc),
			&cli.StringFlag{Name: flagRole, Usage: loc.Get("only those of this `role`: admin or member")},
			&cli.StringFlag{
				Name: flagStatus,
				Usage: loc.Get(
					"only those of this `status`: active, invited (no password yet) or disabled (by the instance)",
				),
			},
			&cli.StringFlag{Name: flagGroup, Aliases: []string{"g"}, Usage: loc.Get("only those of this `group`")},
			&cli.BoolFlag{Name: flagBots, Usage: loc.Get("the bots of the integrations, instead of people")},
			&cli.StringFlag{
				Name:  flagSort,
				Usage: loc.Get("sorts by `name`, joined (the latest first) or role (the admins first)"),
			},
		),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagRole:   complete.Words(roleAdmin, roleMember),
		flagStatus: complete.Words(statusActive, statusInvited, statusDisabled),
		flagGroup:  refs.CompleteGroups(st),
		flagSort:   complete.Words("name", "joined", "role"),
	}})
}

func runList(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	if err = checkFilters(st, cmd); err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	list := func(ctx context.Context) ([]member, error) { return o.list(ctx, cmd, opts.Options) }
	found, err := list(ctx)
	if err != nil {
		return err
	}
	if env, ok := st.Printer.Views(); ok && len(found) > 0 {
		return o.view(ctx, env, found, list)
	}
	w := st.Printer.List(columns(st)...).Empty(loc.Get("No member."))
	for _, m := range found {
		if err = w.Add(m, o.row(m)...); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// checkFilters refuses the wrong values of the flags.
func checkFilters(st *app.State, cmd *cli.Command) error {
	for flag, values := range map[string][]string{
		flagRole: {roleAdmin, roleMember}, flagStatus: {statusActive, statusInvited, statusDisabled},
		flagSort: {"name", "joined", "role"},
	} {
		if err := oneOf(st, cmd, flag, values...); err != nil {
			return err
		}
	}
	return nil
}

// oneOf refuses a value of flag that is none of values.
func oneOf(st *app.State, cmd *cli.Command, flag string, values ...string) error {
	if !cmd.IsSet(flag) {
		return nil
	}
	for _, v := range values {
		if cmd.String(flag) == v {
			return nil
		}
	}
	return app.UsageError{Err: st.Locale.Errorf("--%s takes one of: %s", flag, strings.Join(values, ", "))}
}

// list reads the members the arguments and flags of cmd ask for. The API
// has no filter for the group, the status, nor the members who aren't
// admins: with one, every page is read until there are enough.
func (o *opened) list(ctx context.Context, cmd *cli.Command, opts paging.Options) ([]member, error) {
	params := o.query(cmd)
	role, status := cmd.String(flagRole), cmd.String(flagStatus)
	var group ids
	if ref := cmd.String(flagGroup); ref != "" {
		var err error
		if group, err = o.group(ctx, ref); err != nil {
			return nil, err
		}
	}
	read := opts
	read.All = opts.All || group != nil || status != "" || role == roleMember
	members := []member{}
	err := paging.Fetch(ctx, read,
		func(ctx context.Context, rng string) (paging.Page[member], error) {
			p := params
			p.Range = &rng
			res, err := o.c.WorkspacesMembersGetWithResponse(ctx, &p)
			if err != nil {
				return paging.Page[member]{}, o.r.APIError(err)
			}
			return paging.Page[member]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(m member) error {
			if group != nil && !group[m.UserId] || status != "" && statusOf(m) != status ||
				role == roleMember && m.IsAdmin {
				return nil
			}
			members = append(members, m)
			if !opts.All && len(members) == opts.Limit {
				return errEnough
			}
			return nil
		})
	if err != nil && !errors.Is(err, errEnough) {
		return nil, err //nolint:wrapcheck // The API's error.
	}
	return members, nil
}

// query is what the API filters and sorts by itself.
func (o *opened) query(cmd *cli.Command) api.WorkspacesMembersGetParams {
	params := api.WorkspacesMembersGetParams{
		XBusypeopleWorkspace: o.r.Workspace(), Kind: new(api.WorkspacesMembersGetParamsKind("person")),
	}
	if cmd.Bool(flagBots) {
		params.Kind = new(api.WorkspacesMembersGetParamsKind("bot"))
	}
	if text := strings.Join(cmd.Args().Slice(), " "); text != "" {
		params.Text = &text
	}
	if order, ok := orders[cmd.String(flagSort)]; ok {
		params.Order = &order
	}
	if cmd.String(flagRole) == roleAdmin {
		params.Admin = new(true)
	}
	return params
}

// group reads who is in the group ref names.
func (o *opened) group(ctx context.Context, ref string) (ids, error) {
	g, err := o.r.Group(ctx, ref)
	if err != nil {
		return nil, err
	}
	in := ids{}
	err = paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[uuid.UUID], error) {
			res, errGet := o.c.WorkspacesGroupsGroupIdMembersGetWithResponse(ctx, g.Id,
				&api.WorkspacesGroupsGroupIdMembersGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
			if errGet != nil {
				return paging.Page[uuid.UUID]{}, o.r.APIError(errGet)
			}
			var page []uuid.UUID
			for _, m := range paging.Body(res.JSON200, res.JSON206).List {
				page = append(page, m.UserId)
			}
			return paging.Page[uuid.UUID]{Items: page, ContentRange: res.HTTPResponse.Header.Get("Content-Range")}, nil
		},
		func(id uuid.UUID) error {
			in[id] = true
			return nil
		})
	return in, err //nolint:wrapcheck // The API's error, or none.
}

func columns(st *app.State) []string {
	loc := st.Locale
	return []string{
		loc.Get("EMAIL"), loc.Get("NAME"), loc.Get("ROLE"), loc.Get("POSITION"), loc.Get("STATUS"), loc.Get("SINCE"),
	}
}

func (o *opened) row(m member) []string {
	return []string{named(m), refs.MemberName(m), o.role(m), deref(m.Position), o.status(m), since(o.st.Locale, m)}
}
