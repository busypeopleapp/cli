// Package members is bp members: who is in the workspace, and for its
// admins inviting, changing and removing them.
package members

import (
	"cmp"
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

const (
	roleAdmin  = "admin"
	roleMember = "member"

	statusActive   = "active"
	statusInvited  = "invited"
	statusDisabled = "disabled"

	// pictureWidth is how wide the picture of a member shows, in pixels.
	pictureWidth = "160"
)

// Command is bp members.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "members",
		Aliases: []string{"mb"},
		Usage:   loc.Get("List the members of the workspace, invite, change and remove them"),
		Description: loc.Get(
			"A member is named by their email, their name when nobody else has it, their id, or me. Everything but list and show is for the admins of the workspace. My own profile is bp me.",
		),
		Commands: []*cli.Command{
			listCommand(st), showCommand(st), inviteCommand(st), updateCommand(st), removeCommand(st),
			adminCommand(st), resendCommand(st), signOutCommand(st), pictureCommand(st),
		},
	}
}

type member = api.WorkspacesWorkspaceMemberOutput

// opened is a session on the workspace.
type opened struct {
	st *app.State
	ws *session.Workspace
	r  *refs.Resolver
	c  *api.ClientWithResponses
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, ws: ws, r: refs.New(st, ws, c), c: c}, nil
}

// member is the member ref names, whole.
func (o *opened) member(ctx context.Context, ref string) (*member, error) {
	m, err := o.r.Member(ctx, ref)
	if err != nil {
		return nil, err
	}
	res, err := o.c.WorkspacesMembersUserIdGetWithResponse(ctx, m.ID,
		&api.WorkspacesMembersUserIdGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "show",
		Usage:     loc.Get("Show a member"),
		ArgsUsage: loc.Get("<member>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, m, err := openMember(ctx, st, cmd)
			if err != nil {
				return err
			}
			if err = st.Printer.Object(m, o.fields(*m)); err != nil {
				return err
			}
			if st.Printer.Mode() != output.Interactive || m.Picture == nil {
				return nil
			}
			return st.Printer.MarkdownPictures(ctx, nil, picture(*m), []string{refs.ShortFilePrefix}, o.r.SmallPicture)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteMembers(st)}})
}

// openMember opens the session, and finds the member of the only argument.
func openMember(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *member, error) {
	args, err := st.Args(ctx, cmd, memberField(st))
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
	m, err := o.member(ctx, args[0])
	return o, m, err
}

func memberField(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("Member"), Required: true, Complete: refs.CompleteMembers(st)}
}

func wrongArgs(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// fields are the details of m.
func (o *opened) fields(m member) []output.Field {
	loc := o.st.Locale
	list := []output.Field{
		{Label: loc.Get("ID"), Value: m.UserId.String()},
		{Label: loc.Get("Name"), Value: refs.MemberName(m)},
	}
	add := func(label, value string) {
		if value != "" {
			list = append(list, output.Field{Label: label, Value: value})
		}
	}
	add(loc.Get("Title"), deref(m.Title))
	add(loc.Get("Middle name"), deref(m.MiddleName))
	add(loc.Get("Nickname"), deref(m.Nickname))
	add(loc.Get("Email"), m.Email)
	add(loc.Get("Role"), o.role(m))
	add(loc.Get("Position"), deref(m.Position))
	add(loc.Get("Status"), o.status(m))
	add(loc.Get("Member since"), since(loc, m))
	add(loc.Get("Time zone"), deref(m.TimeZone))
	if m.Picture != nil {
		add(loc.Get("Picture"), m.Picture.Id.String())
	}
	if m.Bot != nil {
		add(loc.Get("Integration"), m.Bot.Integration.String())
		add(loc.Get("Description"), cmp.Or(m.Bot.Summary, m.Bot.Description))
	}
	return list
}

// picture is the Markdown showing the picture of m; empty without one.
func picture(m member) string {
	if m.Picture == nil {
		return ""
	}
	return strings.Join([]string{
		"![](", refs.ShortFilePrefix, m.Picture.Id.String(), "){width=", pictureWidth, "}\n",
	}, "")
}

func (o *opened) role(m member) string {
	loc := o.st.Locale
	switch {
	case m.Kind == api.WorkspacesWorkspaceMemberOutputKind(api.WorkspacesPostMemberOutputKindBot):
		return loc.Get("bot")
	case m.IsAdmin:
		return loc.Get("admin")
	default:
		return loc.Get("member")
	}
}

// statusOf is the value of --status that finds m.
func statusOf(m member) string {
	switch api.WorkspacesPostMemberOutputAccount(m.Account) {
	case api.WorkspacesPostMemberOutputAccountPending:
		return statusInvited
	case api.WorkspacesPostMemberOutputAccountDisabled:
		return statusDisabled
	case api.WorkspacesPostMemberOutputAccountActive:
	}
	return statusActive
}

func (o *opened) status(m member) string {
	loc := o.st.Locale
	if m.Removed {
		return loc.Get("removed")
	}
	switch statusOf(m) {
	case statusInvited:
		return loc.Get("invited")
	case statusDisabled:
		return loc.Get("disabled")
	default:
		return loc.Get("active")
	}
}

func since(loc i18n.Locale, m member) string { return i18n.Day(loc, m.Since.Local()) }

// named is how m is named in the commands: their email, the id of a bot.
func named(m member) string { return cmp.Or(m.Email, m.UserId.String()) }

// ids of the members of a group.
type ids map[uuid.UUID]bool

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
