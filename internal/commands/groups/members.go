package groups

import (
	"cmp"
	"context"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/memberscmd"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

func membersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "members",
		Usage: loc.Get("List the members of a group, add and remove some"),
		Commands: []*cli.Command{
			membersListCommand(st),
			memberscmd.Command(st, &cli.Command{
				Name: "add", Usage: loc.Get("Add members to a group"), ArgsUsage: loc.Get("<group> <member>..."),
			}, owner(st), addMember, func(g, m string) string { return loc.Get("%s added to %s", m, g) }),
			memberscmd.Command(st, &cli.Command{
				Name: "remove", Aliases: []string{"rm"}, Usage: loc.Get("Remove members from a group"),
				ArgsUsage: loc.Get("<group> <member>..."),
			}, owner(st), removeMember, func(g, m string) string { return loc.Get("%s removed from %s", m, g) }),
		},
	}
}

func membersListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the members of a group, the first added first"),
		ArgsUsage: loc.Get("<group>"),
		Description: loc.Get(
			"In the interactive mode, a view: for the admins, a adds members and d removes one.",
		),
		Flags: app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, g, err := openGroup(ctx, st, cmd)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok {
				return o.membersView(ctx, env, *g, opts.Options)
			}
			members, err := o.members(ctx, g.Id, opts.Options)
			if err != nil {
				return err
			}
			w := st.Printer.List(memberColumns(st)...).Empty(loc.Get("No member."))
			for _, m := range members {
				if err = w.Add(m, memberRow(loc, m)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteGroups(st)}})
}

func memberColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("EMAIL"), loc.Get("NAME"), loc.Get("POSITION"), loc.Get("ADDED")}
}

func memberRow(loc i18n.Locale, m member) []string {
	return []string{named(m), name(m), deref(m.Position), day(loc, m.AddedOn)}
}

// owner is a group, for memberscmd.
func owner(st *app.State) memberscmd.Owner {
	return memberscmd.Owner{
		Complete: refs.CompleteGroups(st),
		Find: func(ctx context.Context, r *refs.Resolver, ref string) (uuid.UUID, string, error) {
			g, err := r.Group(ctx, ref)
			if err != nil {
				return uuid.Nil, "", err
			}
			return g.Id, g.Name, nil
		},
	}
}

func addMember(ctx context.Context, c *api.ClientWithResponses, g, user uuid.UUID, ws api.WorkspaceHeader) error {
	return addMembers(ctx, c, g, ws, user)
}

// addMembers adds several members at once: those already in the group are
// skipped.
func addMembers(
	ctx context.Context, c *api.ClientWithResponses, g uuid.UUID, ws api.WorkspaceHeader, users ...uuid.UUID,
) error {
	return memberscmd.NoContent(c.WorkspacesGroupsGroupIdMembersPostWithResponse(ctx, g,
		&api.WorkspacesGroupsGroupIdMembersPostParams{XBusypeopleWorkspace: ws},
		api.WorkspacesPostGroupMembersInput{Users: users}))
}

func removeMember(ctx context.Context, c *api.ClientWithResponses, g, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.WorkspacesGroupsGroupIdMembersUserIdDeleteWithResponse(ctx, g, user,
		&api.WorkspacesGroupsGroupIdMembersUserIdDeleteParams{XBusypeopleWorkspace: ws}))
}

// pickMembers asks for members of the workspace, but for those of out;
// none can be picked.
func (o *opened) pickMembers(ctx context.Context, env tui.Env, title string, out []member) ([]uuid.UUID, error) {
	in := map[uuid.UUID]bool{}
	for _, m := range out {
		in[m.UserId] = true
	}
	var options []tui.Option[uuid.UUID]
	err := paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[api.WorkspacesWorkspaceMemberOutput], error) {
			res, err := o.c.WorkspacesMembersGetWithResponse(ctx, &api.WorkspacesMembersGetParams{
				XBusypeopleWorkspace: o.r.Workspace(), Range: &rng,
				Kind: new(api.WorkspacesMembersGetParamsKind("person")),
			})
			if err != nil {
				return paging.Page[api.WorkspacesWorkspaceMemberOutput]{}, o.r.APIError(err)
			}
			return paging.Page[api.WorkspacesWorkspaceMemberOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(m api.WorkspacesWorkspaceMemberOutput) error {
			if !in[m.UserId] {
				options = append(
					options,
					tui.Option[uuid.UUID]{Label: person(refs.MemberName(m), m.Email), Value: m.UserId},
				)
			}
			return nil
		})
	if err != nil {
		return nil, err //nolint:wrapcheck // The API's error.
	}
	if len(options) == 0 {
		return nil, nil
	}
	return tui.PickMany(ctx, env, title, options, nil) //nolint:wrapcheck // An aborted form, as is.
}

func name(m member) string { return refs.PersonName(m.FirstName, m.LastName, m.Nickname, m.Email) }

// named is how m is named in the commands: their email, the id of a bot.
func named(m member) string { return cmp.Or(m.Email, m.UserId.String()) }

// label is the name and the email of m.
func label(m member) string { return person(name(m), m.Email) }

func person(name, email string) string {
	if email == "" || name == email {
		return name
	}
	return strings.Join([]string{name, " (", email, ")"}, "")
}

func day(loc i18n.Locale, t time.Time) string { return i18n.Day(loc, t.Local()) }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
