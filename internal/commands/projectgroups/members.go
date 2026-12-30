package projectgroups

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/memberscmd"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// The flags of bp pg members ls.
const (
	flagAdmins = "admins"
	flagSearch = "search"
)

func membersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "members",
		Aliases: []string{"m"},
		Usage:   loc.Get("Manage the members of a project group"),
		Description: loc.Get(
			"The members of a group are members of each of its projects. Its admins manage it: bp pg admins.",
		),
		Commands: []*cli.Command{
			membersListCommand(st),
			membersChangeCommand(st, true),
			membersChangeCommand(st, false),
		},
	}
}

func adminsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "admins",
		Usage: loc.Get("Grant or take back the admin role of a project group"),
		Description: loc.Get(
			"Granting the admin role makes the member a member of the group first if needed; taking it back leaves them a member. bp pg members ls --admins lists them.",
		),
		Commands: []*cli.Command{
			adminsChangeCommand(st, true),
			adminsChangeCommand(st, false),
		},
	}
}

func membersListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := append(app.ListFlags(loc),
		&cli.BoolFlag{Name: flagAdmins, Usage: loc.Get("only the admins of the group")},
		&cli.StringFlag{
			Name: flagSearch, Aliases: []string{"s"},
			Usage: loc.Get("only the members whose names or email hold these `words` (3 characters or more)"),
		},
	)
	return complete.Set(&cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the members of a project group"),
		ArgsUsage: loc.Get("<group>"),
		Flags:     flags,
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			ws, r, err := openArg(ctx, st, cmd)
			if err != nil {
				return err
			}
			g, err := r.ProjectGroup(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			params := api.ProjectGroupsIdMembersGetParams{XBusypeopleWorkspace: r.Workspace()}
			if cmd.Bool(flagAdmins) {
				params.Admin = new(true)
			}
			if cmd.IsSet(flagSearch) {
				params.Text = new(cmd.String(flagSearch))
			}
			w := st.Printer.List(loc.Get("EMAIL"), loc.Get("NAME"), loc.Get("ADMIN"), loc.Get("SINCE")).
				Empty(loc.Get("No member."))
			err = paging.Fetch(ctx, opts.Options,
				func(ctx context.Context, rng string) (paging.Page[api.ProjectgroupsGroupMemberOutput], error) {
					p := params
					p.Range = &rng
					res, errList := r.Client().ProjectGroupsIdMembersGetWithResponse(ctx, g.Id, &p)
					if errList != nil {
						return paging.Page[api.ProjectgroupsGroupMemberOutput]{}, errList
					}
					return paging.Page[api.ProjectgroupsGroupMemberOutput]{
						Items: paging.Body(
							res.JSON200,
							res.JSON206,
						).List,
						ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
					}, nil
				},
				func(m api.ProjectgroupsGroupMemberOutput) error {
					return w.Add(
						m,
						m.Email,
						refs.PersonName(m.FirstName, m.LastName, m.Nickname, m.Email),
						yesNo(st, m.IsAdmin),
						i18n.Day(st.Locale, m.Since.Local()),
					)
				})
			if err != nil {
				return st.APIError(ws, err)
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjectGroups(st)}})
}

// owner is a project group, for memberscmd.
func owner(st *app.State) memberscmd.Owner {
	return memberscmd.Owner{
		Complete: refs.CompleteProjectGroups(st),
		Find: func(ctx context.Context, r *refs.Resolver, ref string) (uuid.UUID, string, error) {
			g, err := r.ProjectGroup(ctx, ref)
			if err != nil {
				return uuid.Nil, "", err
			}
			return g.Id, g.Name, nil
		},
	}
}

// membersChangeCommand is bp pg members add, or rm when add is false.
func membersChangeCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{ArgsUsage: loc.Get("<group> <member>...")}
	if add {
		cmd.Name, cmd.Usage = verbAdd, loc.Get("Add members to a project group")
		return memberscmd.Command(st, cmd, owner(st), addMember,
			func(g, m string) string { return loc.Get("%s added to %s", m, g) })
	}
	cmd.Name, cmd.Aliases = verbRm, []string{verbRemove}
	cmd.Usage = loc.Get("Remove members from a project group; they keep what they have through other groups")
	return memberscmd.Command(st, cmd, owner(st), removeMember,
		func(g, m string) string { return loc.Get("%s removed from %s", m, g) })
}

// adminsChangeCommand is bp pg admins add, or rm when add is false.
func adminsChangeCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{ArgsUsage: loc.Get("<group> <member>...")}
	if add {
		cmd.Name, cmd.Usage = verbAdd, loc.Get("Make members admins of a project group")
		return memberscmd.Command(st, cmd, owner(st), addAdmin,
			func(g, m string) string { return loc.Get("%s is an admin of %s", m, g) })
	}
	cmd.Name, cmd.Aliases = verbRm, []string{verbRemove}
	cmd.Usage = loc.Get("Take back the admin role of members of a project group; they stay members")
	return memberscmd.Command(st, cmd, owner(st), removeAdmin,
		func(g, m string) string { return loc.Get("%s is no longer an admin of %s", m, g) })
}

func addMember(ctx context.Context, c *api.ClientWithResponses, g, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ProjectGroupsIdMembersUserIdPutWithResponse(
		ctx, g, user, &api.ProjectGroupsIdMembersUserIdPutParams{XBusypeopleWorkspace: ws}))
}

func removeMember(ctx context.Context, c *api.ClientWithResponses, g, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ProjectGroupsIdMembersUserIdDeleteWithResponse(
		ctx, g, user, &api.ProjectGroupsIdMembersUserIdDeleteParams{XBusypeopleWorkspace: ws}))
}

func addAdmin(ctx context.Context, c *api.ClientWithResponses, g, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ProjectGroupsIdAdminsUserIdPutWithResponse(
		ctx, g, user, &api.ProjectGroupsIdAdminsUserIdPutParams{XBusypeopleWorkspace: ws}))
}

func removeAdmin(ctx context.Context, c *api.ClientWithResponses, g, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ProjectGroupsIdAdminsUserIdDeleteWithResponse(
		ctx, g, user, &api.ProjectGroupsIdAdminsUserIdDeleteParams{XBusypeopleWorkspace: ws}))
}
