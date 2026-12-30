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
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// The flags of bp p members ls.
const (
	flagAdmins = "admins"
	flagSource = "source"
)

func membersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "members",
		Aliases: []string{"m"},
		Usage:   loc.Get("Manage the members of a project"),
		Description: loc.Get(
			"A project's members are its own and those of its group. Removing a member, or the admin role, is refused while only the group gives it: change the group's (bp pg members).",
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
		Usage: loc.Get("Grant or take back the admin role of a project"),
		Description: loc.Get(
			"Granting the admin role makes the member a member of the project first if needed; taking it back leaves them a member. bp p members ls --admins lists them.",
		),
		Commands: []*cli.Command{
			adminsChangeCommand(st, true),
			adminsChangeCommand(st, false),
		},
	}
}

func membersListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := append(
		app.ListFlags(loc),
		&cli.BoolFlag{Name: flagAdmins, Usage: loc.Get("only the admins of the project")},
		&cli.StringFlag{
			Name:  flagSource,
			Usage: loc.Get("only the project's own members (project), or its group's (group)"),
		},
		&cli.StringFlag{
			Name: flagSearch, Aliases: []string{"s"},
			Usage: loc.Get("only the members whose names or email hold these `words` (3 characters or more)"),
		},
	)
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the members of a project"),
		ArgsUsage: loc.Get("<project>"),
		Flags:     flags,
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			params := api.ProjectsIdMembersGetParams{}
			switch source := cmd.String(flagSource); source {
			case "":
			case "project", "group":
				params.Source = new(api.ProjectsIdMembersGetParamsSource(source))
			default:
				return app.UsageError{Err: loc.Errorf("--source takes project or group")}
			}
			if cmd.Bool(flagAdmins) {
				params.Admin = new(true)
			}
			if cmd.IsSet(flagSearch) {
				params.Text = new(cmd.String(flagSearch))
			}
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			params.XBusypeopleWorkspace = r.Workspace()
			w := st.Printer.List(loc.Get("EMAIL"), loc.Get("NAME"), loc.Get("ADMIN"), loc.Get("THROUGH"), loc.Get("SINCE")).
				Empty(loc.Get("No member."))
			err = paging.Fetch(ctx, opts.Options, membersPage(r, p.Id, params),
				func(m api.ProjectsProjectMemberOutput) error {
					return w.Add(m, m.Email, refs.PersonName(m.FirstName, m.LastName, m.Nickname, m.Email),
						yesNo(st, m.IsAdmin), through(st, m), i18n.Day(loc, m.Since.Local()))
				})
			if err != nil {
				return st.APIError(ws, err)
			}
			return w.Close(ctx)
		},
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteProjects(st)},
		Flags: map[string]complete.Func{flagSource: complete.Words("project", "group")},
	})
}

// membersPage fetches a page of the members of a project.
func membersPage(
	r *refs.Resolver, project uuid.UUID, params api.ProjectsIdMembersGetParams,
) func(ctx context.Context, rng string) (paging.Page[api.ProjectsProjectMemberOutput], error) {
	return func(ctx context.Context, rng string) (paging.Page[api.ProjectsProjectMemberOutput], error) {
		p := params
		p.Range = &rng
		res, err := r.Client().ProjectsIdMembersGetWithResponse(ctx, project, &p)
		if err != nil {
			return paging.Page[api.ProjectsProjectMemberOutput]{}, err
		}
		return paging.Page[api.ProjectsProjectMemberOutput]{
			Items: paging.Body(
				res.JSON200,
				res.JSON206,
			).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	}
}

// through says where a membership comes from: the project, its group, or
// both.
func through(st *app.State, m api.ProjectsProjectMemberOutput) string {
	var via []string
	if m.MemberVia.Project {
		via = append(via, st.Locale.Get("project"))
	}
	if g := m.MemberVia.Group; g != nil {
		via = append(via, st.Locale.Get("group %s", g.Name))
	}
	return strings.Join(via, ", ")
}

// owner is a project, for memberscmd.
func owner(st *app.State) memberscmd.Owner {
	return memberscmd.Owner{
		Complete: refs.CompleteProjects(st),
		Find: func(ctx context.Context, r *refs.Resolver, ref string) (uuid.UUID, string, error) {
			p, err := r.Project(ctx, ref)
			if err != nil {
				return uuid.Nil, "", err
			}
			return p.Id, p.Name, nil
		},
	}
}

// membersChangeCommand is bp p members add, or rm when add is false.
func membersChangeCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{ArgsUsage: loc.Get("<project> <member>...")}
	if add {
		cmd.Name, cmd.Usage = verbAdd, loc.Get("Add members to a project")
		return memberscmd.Command(st, cmd, owner(st), addMember,
			func(p, m string) string { return loc.Get("%s added to %s", m, p) })
	}
	cmd.Name, cmd.Aliases = verbRm, []string{verbRemove}
	cmd.Usage = loc.Get("Remove members from a project; those its group gives stay")
	return memberscmd.Command(st, cmd, owner(st), removeMember,
		func(p, m string) string { return loc.Get("%s removed from %s", m, p) })
}

// adminsChangeCommand is bp p admins add, or rm when add is false.
func adminsChangeCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{ArgsUsage: loc.Get("<project> <member>...")}
	if add {
		cmd.Name, cmd.Usage = verbAdd, loc.Get("Make members admins of a project")
		return memberscmd.Command(st, cmd, owner(st), addAdmin,
			func(p, m string) string { return loc.Get("%s is an admin of %s", m, p) })
	}
	cmd.Name, cmd.Aliases = verbRm, []string{verbRemove}
	cmd.Usage = loc.Get("Take back the admin role of members of a project; they stay members")
	return memberscmd.Command(st, cmd, owner(st), removeAdmin,
		func(p, m string) string { return loc.Get("%s is no longer an admin of %s", m, p) })
}

func addMember(ctx context.Context, c *api.ClientWithResponses, p, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ProjectsIdMembersUserIdPutWithResponse(
		ctx, p, user, &api.ProjectsIdMembersUserIdPutParams{XBusypeopleWorkspace: ws}))
}

func removeMember(ctx context.Context, c *api.ClientWithResponses, p, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ProjectsIdMembersUserIdDeleteWithResponse(
		ctx, p, user, &api.ProjectsIdMembersUserIdDeleteParams{XBusypeopleWorkspace: ws}))
}

func addAdmin(ctx context.Context, c *api.ClientWithResponses, p, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ProjectsIdAdminsUserIdPutWithResponse(
		ctx, p, user, &api.ProjectsIdAdminsUserIdPutParams{XBusypeopleWorkspace: ws}))
}

func removeAdmin(ctx context.Context, c *api.ClientWithResponses, p, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ProjectsIdAdminsUserIdDeleteWithResponse(
		ctx, p, user, &api.ProjectsIdAdminsUserIdDeleteParams{XBusypeopleWorkspace: ws}))
}
