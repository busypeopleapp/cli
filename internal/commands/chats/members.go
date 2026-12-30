package chats

import (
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
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
)

// member is a member of a chat, named.
type member struct {
	api.ChatsMemberOutput

	Name string `json:"name"`
}

// ban is a ban from a channel, its people named.
type ban struct {
	api.ChatsBanOutput

	Name         string `json:"name"`
	BannedByName string `json:"banned_by_name,omitempty"`
}

func membersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	rm := &cli.Command{
		Name: verbRm, Aliases: []string{verbRemove},
		Usage:     loc.Get("Remove members from a channel or a group"),
		ArgsUsage: loc.Get("<chat> <member>..."),
	}
	return &cli.Command{
		Name:    "members",
		Aliases: []string{"m"},
		Usage:   loc.Get("Manage the members of a chat"),
		Commands: []*cli.Command{
			membersListCommand(st),
			membersAddCommand(st),
			memberscmd.Command(st, rm, owner(st), removeMember,
				func(c, m string) string { return loc.Get("%s removed from %s", m, c) }),
			membersRoleCommand(st),
		},
	}
}

func bansCommand(st *app.State) *cli.Command {
	loc := st.Locale
	add := &cli.Command{
		Name:      verbAdd,
		Usage:     loc.Get("Remove people from a channel, and keep them from joining it again"),
		ArgsUsage: loc.Get("<chat> <member>..."),
	}
	rm := &cli.Command{
		Name: verbRm, Aliases: []string{verbRemove},
		Usage:     loc.Get("Let banned people join a channel again"),
		ArgsUsage: loc.Get("<chat> <member>..."),
	}
	return &cli.Command{
		Name:  "bans",
		Usage: loc.Get("Manage who is banned from a channel"),
		Commands: []*cli.Command{
			bansListCommand(st),
			memberscmd.Command(st, add, owner(st), addBan,
				func(c, m string) string { return loc.Get("%s banned from %s", m, c) }),
			memberscmd.Command(st, rm, owner(st), removeBan,
				func(c, m string) string { return loc.Get("%s no longer banned from %s", m, c) }),
		},
	}
}

func membersListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the members of a chat, its admins first"),
		ArgsUsage: loc.Get("<chat>"),
		Flags:     app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, c, err := openChat(ctx, st, cmd)
			if err != nil {
				return err
			}
			list, err := o.members(ctx, c.Id, opts.Options)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("ROLE"), loc.Get("SINCE")).
				Empty(loc.Get("No member."))
			for _, m := range list {
				if err = w.Add(m, m.User.String(), m.Name, string(m.Role), day(loc, m.JoinedAt)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

func membersAddCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbAdd,
		Usage:     loc.Get("Add members to a channel or a group"),
		ArgsUsage: loc.Get("<chat> <member>..."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, c, people, err := openPeople(ctx, st, cmd)
			if err != nil {
				return err
			}
			body := api.ChatsPostMembersInput{Users: make([]uuid.UUID, len(people))}
			labels := make([]string, len(people))
			for i, m := range people {
				body.Users[i], labels[i] = m.ID, cmd.Args().Get(i+1)
			}
			res, err := o.r.Client().ChatsIdMembersPostWithResponse(ctx, c.Id,
				&api.ChatsIdMembersPostParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			if len(res.JSON200.Added) > 0 {
				if err = regroup(ctx, st, o.r, c); err != nil {
					return err
				}
			}
			if len(res.JSON200.Added) == 0 {
				return st.Printer.Message(res.JSON200, loc.Get("Already in %s, nothing changed", o.name(ctx, c)))
			}
			return st.Printer.Message(
				res.JSON200,
				loc.Get("%s added to %s", strings.Join(labels, ", "), o.name(ctx, c)),
			)
		},
	}, peopleCompletion(st, nil))
}

func membersRoleCommand(st *app.State) *cli.Command {
	loc := st.Locale
	roles := []string{"admin", "member"}
	return complete.Set(&cli.Command{
		Name:      "role",
		Usage:     loc.Get("Make members of a channel its admins, or members again"),
		ArgsUsage: loc.Get("<chat> <member>..."),
		Flags: []cli.Flag{&cli.StringFlag{
			Name: flagRole, Aliases: []string{"r"}, Required: true, Usage: loc.Get("their `role`: admin or member"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			role, err := oneOf(st, cmd, flagRole, roles...)
			if err != nil {
				return err
			}
			o, c, people, err := openPeople(ctx, st, cmd)
			if err != nil {
				return err
			}
			changed := make([]api.ChatsMemberOutput, len(people))
			lines := make([]string, len(people))
			for i, m := range people {
				res, errPatch := o.r.Client().ChatsIdMembersUserIdPatchWithResponse(ctx, c.Id, m.ID,
					&api.ChatsIdMembersUserIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()},
					api.ChatsPatchMemberInput{Role: api.ChatsPatchMemberInputRole(role)})
				if errPatch != nil {
					return st.APIError(o.ws, errPatch)
				}
				changed[i], lines[i] = *res.JSON200, loc.Get("%s: %s", cmd.Args().Get(i+1), role)
			}
			return st.Printer.Message(changed, strings.Join(lines, "\n"))
		},
	}, peopleCompletion(st, map[string]complete.Func{flagRole: complete.Words(roles...)}))
}

func bansListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List who is banned from a channel, the latest first"),
		ArgsUsage: loc.Get("<chat>"),
		Flags:     app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, c, err := openChat(ctx, st, cmd)
			if err != nil {
				return err
			}
			list, err := o.bans(ctx, c.Id, opts.Options)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("BY"), loc.Get("SINCE")).
				Empty(loc.Get("Nobody is banned."))
			for _, b := range list {
				if err = w.Add(b, b.User.String(), b.Name, b.BannedByName, day(loc, b.CreatedAt)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

// members are the members of chat, its admins first.
func (o *opened) members(ctx context.Context, chat uuid.UUID, opts paging.Options) ([]member, error) {
	var list []member
	var ids []uuid.UUID
	err := paging.Fetch(ctx, opts, func(ctx context.Context, rng string) (paging.Page[api.ChatsMemberOutput], error) {
		res, err := o.r.Client().ChatsIdMembersGetWithResponse(ctx, chat,
			&api.ChatsIdMembersGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
		if err != nil {
			return paging.Page[api.ChatsMemberOutput]{}, o.st.APIError(o.ws, err)
		}
		return paging.Page[api.ChatsMemberOutput]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	}, func(m api.ChatsMemberOutput) error {
		list, ids = append(list, member{ChatsMemberOutput: m}), append(ids, m.User)
		return nil
	})
	if err != nil {
		return nil, err
	}
	names, _ := o.r.MemberNames(ctx, nil, ids...)
	for i := range list {
		list[i].Name = personName(names, list[i].User)
	}
	return list, nil
}

// bans are the bans of the channel chat.
func (o *opened) bans(ctx context.Context, chat uuid.UUID, opts paging.Options) ([]ban, error) {
	var list []ban
	var ids []uuid.UUID
	err := paging.Fetch(ctx, opts, func(ctx context.Context, rng string) (paging.Page[api.ChatsBanOutput], error) {
		res, err := o.r.Client().ChatsIdBansGetWithResponse(ctx, chat,
			&api.ChatsIdBansGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
		if err != nil {
			return paging.Page[api.ChatsBanOutput]{}, o.st.APIError(o.ws, err)
		}
		return paging.Page[api.ChatsBanOutput]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	}, func(b api.ChatsBanOutput) error {
		list, ids = append(list, ban{ChatsBanOutput: b}), append(ids, b.User)
		if b.BannedBy != nil {
			ids = append(ids, *b.BannedBy)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	names, _ := o.r.MemberNames(ctx, nil, ids...)
	for i, b := range list {
		list[i].Name = personName(names, b.User)
		if b.BannedBy != nil {
			list[i].BannedByName = personName(names, *b.BannedBy)
		}
	}
	return list, nil
}

// openPeople opens the session, and finds the chat and the members of
// cmd's arguments, <chat> <member>...
func openPeople(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
) (*opened, *api.ChatsChatOutput, []*refs.Member, error) {
	if cmd.Args().Len() < 2 {
		return nil, nil, nil, usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := o.r.Chat(ctx, cmd.Args().First())
	if err != nil {
		return nil, nil, nil, err
	}
	people := make([]*refs.Member, cmd.Args().Len()-1)
	for i, ref := range cmd.Args().Slice()[1:] {
		if people[i], err = o.r.Member(ctx, ref); err != nil {
			return nil, nil, nil, err
		}
	}
	return o, c, people, nil
}

// peopleCompletion completes <chat> <member>...
func peopleCompletion(st *app.State, flags map[string]complete.Func) complete.Spec {
	return complete.Spec{
		Args: []complete.Func{refs.CompleteChats(st)}, Rest: refs.CompleteMembers(st), Flags: flags,
	}
}

// owner is a chat, for memberscmd.
func owner(st *app.State) memberscmd.Owner {
	var chat *api.ChatsChatOutput
	return memberscmd.Owner{
		Complete: refs.CompleteChats(st),
		Find: func(ctx context.Context, r *refs.Resolver, ref string) (uuid.UUID, string, error) {
			c, err := r.Chat(ctx, ref)
			if err != nil {
				return uuid.Nil, "", err
			}
			chat = c
			return c.Id, r.ChatNames(ctx, *c)[c.Id], nil
		},
		After: func(ctx context.Context, r *refs.Resolver) error { return regroup(ctx, st, r, chat) },
	}
}

// regroup makes the encryption of chat, whose members changed, that of the
// devices of its members, and says when this machine can't.
func regroup(ctx context.Context, st *app.State, r *refs.Resolver, chat *api.ChatsChatOutput) error {
	if !private.Is(chat) {
		return nil
	}
	fresh, err := r.Chat(ctx, chat.Id.String())
	if err == nil {
		err = r.Private().Follow(ctx, fresh)
	}
	if err == nil {
		return nil
	}
	return st.Printer.Notice(st.Locale.Get(
		"This chat is encrypted: its keys follow its members once the app of one of them has seen the change (%s)", err,
	))
}

func removeMember(ctx context.Context, c *api.ClientWithResponses, chat, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ChatsIdMembersUserIdDeleteWithResponse(
		ctx, chat, user, &api.ChatsIdMembersUserIdDeleteParams{XBusypeopleWorkspace: ws}))
}

func addBan(ctx context.Context, c *api.ClientWithResponses, chat, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ChatsIdBansUserIdPutWithResponse(
		ctx, chat, user, &api.ChatsIdBansUserIdPutParams{XBusypeopleWorkspace: ws}))
}

func removeBan(ctx context.Context, c *api.ClientWithResponses, chat, user uuid.UUID, ws api.WorkspaceHeader) error {
	return memberscmd.NoContent(c.ChatsIdBansUserIdDeleteWithResponse(
		ctx, chat, user, &api.ChatsIdBansUserIdDeleteParams{XBusypeopleWorkspace: ws}))
}

func day(loc i18n.Locale, t time.Time) string {
	return i18n.Day(loc, t.Local()) //nolint:gosmopolitan // Shown to the user, in their time.
}
