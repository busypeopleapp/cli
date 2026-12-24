package chats

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// The values of --visibility.
const (
	visibilityPublic  = "public"
	visibilityClosed  = "closed"
	visibilityPrivate = "private"
)

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "create",
		Aliases:   []string{"new"},
		Usage:     loc.Get("Create a channel"),
		ArgsUsage: loc.Get("<name>"),
		Description: loc.Get(
			"Workspace admins create channels, and become their admins. Anyone joins a public channel; a closed one is on invitation; a private one too, and its messages are end-to-end encrypted, which can't be changed later.",
		),
		Flags: append(channelFlags(st, loc.Get(
			"`who` joins it: public (anyone), closed (those invited) or private (those invited, end-to-end encrypted)",
		)),
			&cli.StringSliceFlag{Name: flagMember, Usage: loc.Get("a `member` to add, repeatable")}),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runCreate(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagVisibility: complete.Words(visibilityPublic, visibilityClosed, visibilityPrivate),
		flagMember:     refs.CompleteMembers(st),
	}})
}

func runCreate(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd,
		app.Field{Title: loc.Get("Name"), Required: true},
		app.Field{Title: loc.Get("Description (optional)"), Flag: flagDescription},
		app.Field{Title: loc.Get("Who joins it"), Flag: flagVisibility, Choices: []tui.Option[string]{
			{Label: loc.Get("anyone in the workspace"), Value: visibilityPublic},
			{Label: loc.Get("those invited"), Value: visibilityClosed},
			{Label: loc.Get("those invited, end-to-end encrypted"), Value: visibilityPrivate},
		}},
	)
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return usage(st, cmd)
	}
	body := api.ChatsPostChatInput{
		Kind: api.ChatsPostChatInputKindChannel, Name: &args[0],
		Visibility: new(api.ChatsPostChatInputVisibilityPublic),
	}
	if cmd.IsSet(flagVisibility) {
		visibility, errVisibility := oneOf(
			st,
			cmd,
			flagVisibility,
			visibilityPublic,
			visibilityClosed,
			visibilityPrivate,
		)
		if errVisibility != nil {
			return errVisibility
		}
		body.Visibility = new(api.ChatsPostChatInputVisibility(visibility))
	}
	if cmd.IsSet(flagDescription) {
		body.Description = new(cmd.String(flagDescription))
	}
	if cmd.IsSet(flagMembersInvite) {
		body.MembersCanInvite = new(cmd.Bool(flagMembersInvite))
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	if cmd.IsSet(flagMember) {
		ids, errMembers := o.memberIDs(ctx, cmd.StringSlice(flagMember))
		if errMembers != nil {
			return errMembers
		}
		body.Members = &ids
	}
	c, err := o.create(ctx, body)
	if err != nil {
		return err
	}
	return st.Printer.Message(c, loc.Get("channel %s created (%s)", o.name(ctx, c), c.Id))
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "update",
		Aliases:   []string{"edit"},
		Usage:     loc.Get("Change a channel, or rename a group"),
		ArgsUsage: loc.Get("<chat>"),
		Description: loc.Get(
			"Only the flags given change. The admins of a channel change it; any member renames a group. Direct chats and topics can't be changed.",
		),
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: flagName, Usage: loc.Get("the new `name`")},
			&cli.BoolFlag{Name: flagArchived, Usage: loc.Get("archives it, or takes it back with --archived=false")},
		}, channelFlags(st, loc.Get("`who` joins it: public (anyone) or closed (those invited)"))...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			body, err := changesOf(st, cmd)
			if err != nil {
				return err
			}
			o, c, err := openChat(ctx, st, cmd)
			if err != nil {
				return err
			}
			res, err := o.r.Client().ChatsIdPatchWithResponse(ctx, c.Id,
				&api.ChatsIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("%s changed", o.name(ctx, res.JSON200)))
		},
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteChats(st)},
		Flags: map[string]complete.Func{flagVisibility: complete.Words(visibilityPublic, visibilityClosed)},
	})
}

func deleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "delete",
		Aliases:     []string{verbRm},
		Usage:       loc.Get("Delete a channel or a group, with all its messages and files"),
		ArgsUsage:   loc.Get("<chat>"),
		Description: loc.Get("bp chats update --archived keeps it, read-only."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, c, err := openChat(ctx, st, cmd)
			if err != nil {
				return err
			}
			name := o.name(ctx, c)
			if err = st.Confirm(ctx, loc.GetN(
				"Delete %s for everyone, with its %d message and its files?",
				"Delete %s for everyone, with its %d messages and their files?",
				int(c.MessagesCount), name, c.MessagesCount,
			)); err != nil {
				return err
			}
			if _, err = o.r.Client().ChatsIdDeleteWithResponse(ctx, c.Id,
				&api.ChatsIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(c, loc.Get("%s deleted", name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

// changesOf reads the flags of update; none given is a usage error.
func changesOf(st *app.State, cmd *cli.Command) (api.ChatsPatchChatInput, error) {
	var body api.ChatsPatchChatInput
	for name, field := range map[string]**string{flagName: &body.Name, flagDescription: &body.Description} {
		if cmd.IsSet(name) {
			*field = new(cmd.String(name))
		}
	}
	for name, field := range map[string]**bool{
		flagArchived: &body.Archived, flagMembersInvite: &body.MembersCanInvite,
	} {
		if cmd.IsSet(name) {
			*field = new(cmd.Bool(name))
		}
	}
	if cmd.IsSet(flagVisibility) {
		visibility, err := visibilityOf(st, cmd)
		if err != nil {
			return body, err
		}
		body.Visibility = new(api.ChatsPatchChatInputVisibility(visibility))
	}
	if body == (api.ChatsPatchChatInput{}) {
		return body, app.UsageError{
			Err: st.Locale.Errorf("nothing to change: give one of the flags of bp chats update --help"),
		}
	}
	return body, nil
}

// channelFlags are the flags create and update share, visibility being the
// usage of --visibility.
func channelFlags(st *app.State, visibility string) []cli.Flag {
	loc := st.Locale
	return []cli.Flag{
		&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`; empty removes it")},
		&cli.StringFlag{
			Name: flagVisibility, Aliases: []string{"V"}, Usage: visibility,
		},
		&cli.BoolFlag{
			Name:  flagMembersInvite,
			Usage: loc.Get("its members invite others, or only its admins with --members-invite=false"),
		},
	}
}

// visibilityOf reads --visibility of a channel there already: one is
// encrypted from its first message on, or never.
func visibilityOf(st *app.State, cmd *cli.Command) (string, error) {
	if cmd.String(flagVisibility) == visibilityPrivate {
		return "", app.UsageError{Err: st.Locale.Errorf(
			"a channel is private from the start, or never: create one with bp chats create --visibility private",
		)}
	}
	return oneOf(st, cmd, flagVisibility, visibilityPublic, visibilityClosed)
}
