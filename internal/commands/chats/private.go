package chats

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
)

func groupCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "group",
		Usage:     loc.Get("Create a group, end-to-end encrypted"),
		ArgsUsage: loc.Get("<member>..."),
		Description: loc.Get(
			"This machine starts its encryption, so it must be one of my devices: see bp e2ee.",
		),
		Flags: []cli.Flag{&cli.StringFlag{Name: flagName, Usage: loc.Get("its `name`; its members otherwise")}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Member"), Required: true, Complete: refs.CompleteMembers(st)})
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			ids, err := o.memberIDs(ctx, args)
			if err != nil {
				return err
			}
			body := api.ChatsPostChatInput{Kind: api.ChatsPostChatInputKindGroup, Members: &ids}
			if name := cmd.String(flagName); name != "" {
				body.Name = &name
			}
			c, err := o.create(ctx, body)
			if err != nil {
				return err
			}
			return st.Printer.Message(c, loc.Get("%s created (%s)", o.name(ctx, c), c.Id))
		},
	}, complete.Spec{Rest: refs.CompleteMembers(st)})
}

func directCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "dm",
		Usage:     loc.Get("Open a direct chat with a member, end-to-end encrypted"),
		ArgsUsage: loc.Get("<member>"),
		Description: loc.Get(
			"The one there already, if any. This machine starts the encryption of a new one, so it must be one of my devices: see bp e2ee. Then write there with bp messages send ada@example.com, or bp chat ada@example.com.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Member"), Required: true, Complete: refs.CompleteMembers(st)})
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			m, err := o.r.Member(ctx, args[0])
			if err != nil {
				return err
			}
			if err = o.r.Private().Ready(ctx); err != nil {
				return err
			}
			res, err := o.r.Client().ChatsDirectPostWithResponse(ctx,
				&api.ChatsDirectPostParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.ChatsPostDirectInput{User: m.ID})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			if err = o.start(ctx, res.JSON200); err != nil {
				return err
			}
			return st.Printer.Message(res.JSON200,
				loc.Get("direct chat with %s (%s)", o.name(ctx, res.JSON200), res.JSON200.Id))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteMembers(st)}})
}

// create creates a chat, and starts its encryption when it is private.
func (o *opened) create(ctx context.Context, body api.ChatsPostChatInput) (*api.ChatsChatOutput, error) {
	if body.Kind == api.ChatsPostChatInputKindGroup ||
		deref(body.Visibility) == api.ChatsPostChatInputVisibilityPrivate {
		// Before anything is made: only its creator's devices start it.
		if err := o.r.Private().Ready(ctx); err != nil {
			return nil, err
		}
	}
	res, err := o.r.Client().ChatsPostWithResponse(ctx,
		&api.ChatsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
	if err != nil {
		return nil, o.st.APIError(o.ws, err)
	}
	return res.JSON201, o.start(ctx, res.JSON201)
}

// start starts the encryption of a chat just made. What failed is only told:
// the chat is there, and the next command on it tries again.
func (o *opened) start(ctx context.Context, c *api.ChatsChatOutput) error {
	if err := o.r.Private().Follow(ctx, c); err != nil {
		return o.st.Printer.Notice(o.st.Locale.Get(
			"The encryption of this chat could not be started, the next command on it tries again: %s", err))
	}
	return nil
}

// memberIDs are the members refs name.
func (o *opened) memberIDs(ctx context.Context, named []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, len(named))
	for i, ref := range named {
		m, err := o.r.Member(ctx, ref)
		if err != nil {
			return nil, err
		}
		ids[i] = m.ID
	}
	return ids, nil
}
