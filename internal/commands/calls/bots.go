package calls

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/callbots"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
)

func botsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return callbots.Command(st, callbots.Host{
		Title:      loc.Get("Chat"),
		Alone:      loc.Get("<chat>"),
		WithBot:    loc.Get("<chat> <bot>"),
		WithAnyBot: loc.Get("<chat> [bot]"),
		Complete:   complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}},
		Open: func(ctx context.Context, _ *cli.Command, ref string) (*callbots.Call, error) {
			o, err := openChat(ctx, st, ref)
			if err != nil {
				return nil, err
			}
			c, err := o.current(ctx)
			if err != nil {
				return nil, err
			}
			return o.withBots(c), nil
		},
	})
}

// withBots is the call c of the chat, for the commands about its bots.
func (o *opened) withBots(c *call) *callbots.Call {
	return &callbots.Call{
		R: o.r, Label: o.label, Bots: c.Bots,
		Invite: func(ctx context.Context, bot uuid.UUID, project *uuid.UUID) (any, error) {
			res, err := o.r.Client().ChatsIdCallsCallIdBotsPostWithResponse(ctx, o.chat.Id, c.Id,
				&api.ChatsIdCallsCallIdBotsPostParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.ChatsPostCallBotInput{Bot: bot, Project: project})
			if err != nil {
				return nil, err //nolint:wrapcheck // The caller reads the API's error.
			}
			return res.JSON201, nil
		},
		Remove: func(ctx context.Context, bot uuid.UUID) error {
			_, err := o.r.Client().ChatsIdCallsCallIdBotsBotDeleteWithResponse(ctx, o.chat.Id, c.Id, bot,
				&api.ChatsIdCallsCallIdBotsBotDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
			return err //nolint:wrapcheck // The caller reads the API's error.
		},
	}
}
