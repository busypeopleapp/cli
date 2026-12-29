package events

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/callbots"
	"busypeople.tech/cli/internal/exitcode"
)

func callBotsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return callbots.Command(st, callbots.Host{
		Title:      loc.Get("Event"),
		Alone:      loc.Get("<event>"),
		WithBot:    loc.Get("<event> <bot>"),
		WithAnyBot: loc.Get("<event> [bot]"),
		Flags:      func() []cli.Flag { return []cli.Flag{callOccurrenceFlag(st)} },
		Complete:   eventSpec(st),
		Open: func(ctx context.Context, cmd *cli.Command, ref string) (*callbots.Call, error) {
			o, err := open(ctx, st)
			if err != nil {
				return nil, err
			}
			e, err := o.event(ctx, ref)
			if err != nil {
				return nil, err
			}
			occ, err := o.ofCall(ctx, cmd, e)
			if err != nil {
				return nil, err
			}
			c, err := o.call(ctx, e, occ)
			if err != nil {
				return nil, err
			}
			if c.Call == nil {
				return nil, exitcode.New(exitcode.NotFound, loc.Errorf("no call is going on in %s", title(st, e)))
			}
			return o.withBots(e, occ, c.Call.Bots), nil
		},
	})
}

// withBots is the call of an occurrence of e, for the commands about its
// bots.
func (o *opened) withBots(
	e *api.CalendarsEventOutput, occ *api.CalendarsOccurrenceOutput, bots []callbots.Bot,
) *callbots.Call {
	return &callbots.Call{
		R: o.r, Label: title(o.st, e), Bots: bots,
		Invite: func(ctx context.Context, bot uuid.UUID, project *uuid.UUID) (any, error) {
			res, err := o.r.Client().CalendarsEventsIdCallBotsPostWithResponse(ctx, e.Id,
				&api.CalendarsEventsIdCallBotsPostParams{
					XBusypeopleWorkspace: o.r.Workspace(), Occurrence: occ.RecurrenceId,
				}, api.CalendarsPostEventCallBotInput{Bot: bot, Project: project})
			if err != nil {
				return nil, err //nolint:wrapcheck // The caller reads the API's error.
			}
			return res.JSON201, nil
		},
		Remove: func(ctx context.Context, bot uuid.UUID) error {
			_, err := o.r.Client().CalendarsEventsIdCallBotsBotDeleteWithResponse(ctx, e.Id, bot,
				&api.CalendarsEventsIdCallBotsBotDeleteParams{
					XBusypeopleWorkspace: o.r.Workspace(), Occurrence: occ.RecurrenceId,
				})
			return err //nolint:wrapcheck // The caller reads the API's error.
		},
	}
}
