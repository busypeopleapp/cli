package members

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/oapi-codegen/runtime/types"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagProject = "project"
	flagLocale  = "locale"
)

// invitee is someone to invite.
type invitee struct {
	email, first, last string
}

func inviteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "invite",
		Aliases:   []string{"add"},
		Usage:     loc.Get("Invite people to the workspace"),
		ArgsUsage: loc.Get("<email>..."),
		Description: loc.Get(
			`Each with their name, as in a mail: "Ada Lovelace <ada@example.com>"; for one person, --first-name and --last-name give it too. A mail invites them to choose a password, or tells those who have an account that they were added. When the instance sends no mail, bp shows the link to give them. A member removed comes back with their projects and chats.`,
		),
		DisableSliceFlagSeparator: true,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagFirstName, Usage: loc.Get("their first `name`")},
			&cli.StringFlag{Name: flagLastName, Usage: loc.Get("their last `name`")},
			&cli.StringFlag{Name: flagPosition, Usage: loc.Get("their `position`, such as Designer")},
			&cli.StringFlag{Name: flagRole, Usage: loc.Get("their `role`: member (by default) or admin")},
			&cli.StringSliceFlag{
				Name: flagGroup, Aliases: []string{"g"}, Usage: loc.Get("adds them to this `group`; repeatable"),
			},
			&cli.StringSliceFlag{
				Name: flagProject, Aliases: []string{"p"}, Usage: loc.Get("adds them to this `project`; repeatable"),
			},
			&cli.StringFlag{
				Name:  flagLocale,
				Usage: loc.Get("the `language` of a new account, such as fr_FR; the workspace's by default"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runInvite(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagRole:    complete.Words(roleMember, roleAdmin),
		flagGroup:   refs.CompleteGroups(st),
		flagProject: refs.CompleteProjects(st),
		flagLocale:  complete.Words(i18n.Supported()...),
	}})
}

func runInvite(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd,
		app.Field{Title: loc.Get("Email"), Required: true, Check: func(text string) error {
			_, errAddress := st.ParseAddress(text)
			return errAddress
		}},
		app.Field{Title: loc.Get("First name"), Flag: flagFirstName, Required: true},
		app.Field{Title: loc.Get("Last name"), Flag: flagLastName, Required: true},
		app.Field{Title: loc.Get("Position (optional)"), Flag: flagPosition},
		app.Field{Title: loc.Get("Role"), Flag: flagRole, Choices: []tui.Option[string]{
			{Label: loc.Get("member"), Value: roleMember}, {Label: loc.Get("admin"), Value: roleAdmin},
		}},
		app.Field{Title: loc.Get("Group (optional)"), Flag: flagGroup, Complete: refs.CompleteGroups(st)},
	)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return wrongArgs(st, cmd)
	}
	if err = oneOf(st, cmd, flagRole, roleMember, roleAdmin); err != nil {
		return err
	}
	if err = oneOf(st, cmd, flagLocale, i18n.Supported()...); err != nil {
		return err
	}
	people, err := invitees(ctx, st, cmd, args)
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	with, err := o.invitation(ctx, cmd)
	if err != nil {
		return err
	}
	return app.Each(ctx, st, people, func(ctx context.Context, p invitee) (any, string, error) {
		return o.invite(ctx, p, *with)
	})
}

// invitees reads who to invite, and asks for the names missing in the
// interactive mode.
func invitees(ctx context.Context, st *app.State, cmd *cli.Command, args []string) ([]invitee, error) {
	loc := st.Locale
	named := cmd.IsSet(flagFirstName) || cmd.IsSet(flagLastName)
	if named && len(args) > 1 {
		return nil, app.UsageError{Err: loc.Errorf(
			`--first-name and --last-name are for one person: give each as "Ada Lovelace <ada@example.com>"`,
		)}
	}
	people := make([]invitee, len(args))
	for i, arg := range args {
		a, err := st.ParseAddress(arg)
		if err != nil {
			return nil, err
		}
		p := invitee{email: a.Email, first: a.First, last: a.Last}
		if cmd.IsSet(flagFirstName) {
			p.first = strings.TrimSpace(cmd.String(flagFirstName))
		}
		if cmd.IsSet(flagLastName) {
			p.last = strings.TrimSpace(cmd.String(flagLastName))
		}
		if p.first == "" || p.last == "" {
			env, ok := st.Printer.Views()
			if !ok {
				return nil, app.UsageError{Err: loc.Errorf(
					`%s needs a first and a last name: "Ada Lovelace <ada@example.com>", or --first-name and --last-name`,
					p.email,
				)}
			}
			if err = tui.Form(ctx, env, []tui.FormField{
				{Title: loc.Get("First name of %s", p.email), Value: &p.first, Required: true},
				{Title: loc.Get("Last name"), Value: &p.last, Required: true},
			}); err != nil {
				return nil, err
			}
		}
		people[i] = p
	}
	return people, nil
}

// invitation is what the invitations have in common.
func (o *opened) invitation(ctx context.Context, cmd *cli.Command) (*api.WorkspacesPostMemberInput, error) {
	in := &api.WorkspacesPostMemberInput{Admin: new(cmd.String(flagRole) == roleAdmin)}
	if position := cmd.String(flagPosition); position != "" {
		in.Position = &position
	}
	if locale := cmd.String(flagLocale); locale != "" {
		in.Locale = new(api.WorkspacesPostMemberInputLocale(locale))
	}
	var groups, projects []uuid.UUID
	for _, ref := range cmd.StringSlice(flagGroup) {
		g, err := o.r.Group(ctx, ref)
		if err != nil {
			return nil, err
		}
		groups = append(groups, g.Id)
	}
	for _, ref := range cmd.StringSlice(flagProject) {
		p, err := o.r.Project(ctx, ref)
		if err != nil {
			return nil, err
		}
		projects = append(projects, p.Id)
	}
	if groups != nil {
		in.Groups = &groups
	}
	if projects != nil {
		in.Projects = &projects
	}
	return in, nil
}

func (o *opened) invite(ctx context.Context, p invitee, in api.WorkspacesPostMemberInput) (any, string, error) {
	loc := o.st.Locale
	in.Email, in.FirstName, in.LastName = types.Email(p.email), p.first, p.last
	res, err := o.c.WorkspacesMembersPostWithResponse(ctx,
		&api.WorkspacesMembersPostParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
	if err != nil {
		return nil, "", o.r.APIError(err)
	}
	out := res.JSON201
	if err = o.link(p.email, out.ActivationLink); err != nil {
		return nil, "", err
	}
	if out.Account == api.WorkspacesPostMemberOutputAccountPending {
		return out, loc.Get("%s invited", p.email), nil
	}
	return out, loc.Get("%s added to the workspace", p.email), nil
}

// link shows the link to give someone when the instance sends no mail.
func (o *opened) link(email string, link *string) error {
	if deref(link) == "" {
		return nil
	}
	return o.st.Printer.Notice(linkText(o.st, email, *link))
}

func linkText(st *app.State, email, link string) string {
	return st.Locale.Get("This instance sends no mail: give %s this link, to choose a password: %s", email, link)
}

func resendCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return each(st, &cli.Command{
		Name:  "resend",
		Usage: loc.Get("Send again the invitation of members who never chose a password"),
		Description: loc.Get(
			"At most once an hour; the links sent before still work. When the instance sends no mail, bp shows the link to give them.",
		),
	}, nil, func(ctx context.Context, o *opened, m member) (any, string, error) {
		link, err := o.resend(ctx, m)
		if err != nil {
			return nil, "", err
		}
		if err = o.link(m.Email, link); err != nil {
			return nil, "", err
		}
		return resent{m, link}, resentText(st, m, link), nil
	})
}

// resent is an invitation sent again, for the JSON modes.
type resent struct {
	Member         member  `json:"member"`
	ActivationLink *string `json:"activation_link"`
}

func resentText(st *app.State, m member, link *string) string {
	if deref(link) != "" {
		return st.Locale.Get("%s has a new link", named(m))
	}
	return st.Locale.Get("invitation sent again to %s", named(m))
}

// resend sends the invitation of m again; it returns the link to give them
// when the instance sends no mail.
func (o *opened) resend(ctx context.Context, m member) (*string, error) {
	res, err := o.c.WorkspacesMembersUserIdInvitationPostWithResponse(ctx, m.UserId,
		&api.WorkspacesMembersUserIdInvitationPostParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200.ActivationLink, nil
}
