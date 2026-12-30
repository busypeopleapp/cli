package calls

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

const flagCall = "call"

func guestsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "guests",
		Usage: loc.Get("Manage the guests of a call: people from outside the workspace"),
		Description: loc.Get(
			"For who started the call, in a public channel. A guest gets a link by email, which works until the call ends.",
		),
		Commands: []*cli.Command{guestsListCommand(st), guestsInviteCommand(st), guestsRevokeCommand(st)},
	}
}

func guestsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	cmd := onChat(st, &cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the guests of a call, the last invited first"),
		Flags:   []cli.Flag{callFlag(st)},
	}, func(ctx context.Context, cmd *cli.Command, o *opened) error {
		id, err := o.callOf(ctx, cmd)
		if err != nil {
			return err
		}
		list, err := o.guests(ctx, id)
		if err != nil {
			return err
		}
		w := st.Printer.List(loc.Get("ID"), loc.Get("EMAIL"), loc.Get("NAME"), loc.Get("STATE"), loc.Get("INVITED")).
			Empty(loc.Get("No guest."))
		for _, g := range list {
			if err = w.Add(
				g, g.Id.String(), g.Email, g.Name, string(g.State), conversation.Moment(loc, g.CreatedAt),
			); err != nil {
				return err
			}
		}
		return w.Close(ctx)
	})
	return complete.Set(cmd, complete.Spec{
		Args: []complete.Func{refs.CompleteChats(st)}, Flags: map[string]complete.Func{flagCall: completeCalls(st)},
	})
}

func guestsInviteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "invite",
		Usage:     loc.Get("Invite people to the call going on in a public channel"),
		ArgsUsage: loc.Get("<chat> <email>..."),
		Description: loc.Get(
			"5 guests at most in a call. Someone invited again gets a new link, and the former one stops working.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() < 2 {
				return usage(st, cmd)
			}
			o, err := openChat(ctx, st, cmd.Args().First())
			if err != nil {
				return err
			}
			c, err := o.current(ctx)
			if err != nil {
				return err
			}
			emails := cmd.Args().Slice()[1:]
			res, err := o.r.Client().ChatsIdCallsCallIdGuestsPostWithResponse(ctx, o.chat.Id, c.Id,
				&api.ChatsIdCallsCallIdGuestsPostParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.ChatsPostCallGuestsInput{Emails: emails})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(
				res.JSON201.List, loc.Get("%s invited to the call of %s", strings.Join(emails, ", "), o.label),
			)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

func guestsRevokeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        "revoke",
		Aliases:     []string{"rm"},
		Usage:       loc.Get("Take invitations to a call back"),
		ArgsUsage:   loc.Get("<chat> <email>..."),
		Description: loc.Get("Their link stops working, and they leave the call at once."),
		Flags:       []cli.Flag{callFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() < 2 {
				return usage(st, cmd)
			}
			o, err := openChat(ctx, st, cmd.Args().First())
			if err != nil {
				return err
			}
			id, err := o.callOf(ctx, cmd)
			if err != nil {
				return err
			}
			list, err := o.guests(ctx, id)
			if err != nil {
				return err
			}
			// All of them are found before the first is revoked.
			named := cmd.Args().Slice()[1:]
			guests := make([]api.GuestsrestInvitationOutput, len(named))
			for i, ref := range named {
				g, errPick := refs.Pick(loc, ref, list,
					func(g api.GuestsrestInvitationOutput) (uuid.UUID, []string) { return g.Id, []string{g.Email} },
					loc.Errorf("%s is no guest of this call", ref))
				if errPick != nil {
					return errPick
				}
				guests[i] = *g
			}
			for _, g := range guests {
				if _, err = o.r.Client().ChatsIdCallsCallIdGuestsInvitationDeleteWithResponse(ctx, o.chat.Id, id, g.Id,
					&api.ChatsIdCallsCallIdGuestsInvitationDeleteParams{
						XBusypeopleWorkspace: o.r.Workspace(),
					}); err != nil {
					return st.APIError(o.ws, err)
				}
			}
			return st.Printer.Message(
				nil, loc.Get("%s no longer invited to the call of %s", strings.Join(named, ", "), o.label),
			)
		},
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteChats(st)},
		Rest:  completeGuests(st),
		Flags: map[string]complete.Func{flagCall: completeCalls(st)},
	})
}

func callFlag(st *app.State) cli.Flag {
	return &cli.StringFlag{
		Name: flagCall, Usage: st.Locale.Get("this `call`, by the id bp calls ls gives, instead of the one going on"),
	}
}

// callOf is the call --call names, the one going on without it.
func (o *opened) callOf(ctx context.Context, cmd *cli.Command) (uuid.UUID, error) {
	if ref := cmd.String(flagCall); ref != "" {
		id, err := uuid.Parse(ref)
		if err != nil {
			return id, exitcode.New(exitcode.NotFound, o.st.Locale.Errorf("no call %s: see bp calls ls", ref))
		}
		return id, nil
	}
	c, err := o.current(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	return c.Id, nil
}

// guests are the guests of a call, those no longer invited too.
func (o *opened) guests(ctx context.Context, id uuid.UUID) ([]api.GuestsrestInvitationOutput, error) {
	res, err := o.r.Client().ChatsIdCallsCallIdGuestsGetWithResponse(ctx, o.chat.Id, id,
		&api.ChatsIdCallsCallIdGuestsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.st.APIError(o.ws, err)
	}
	return res.JSON200.List, nil
}

// completeCalls completes the latest calls of the chat a command line
// names.
func completeCalls(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		if cmd.Args().Len() == 0 {
			return nil, nil
		}
		o, err := openChat(ctx, st, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		list, err := o.calls(ctx, paging.Options{Limit: app.DefaultLimit})
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, len(list))
		for i := range list {
			values[i] = complete.Value{
				Value: list[i].Id.String(),
				Description: strings.TrimSpace(
					conversation.Moment(st.Locale, list[i].StartedAt) + " " + list[i].StartedByName,
				),
			}
		}
		return values, nil
	}
}

// completeGuests completes the guests still invited to the call.
func completeGuests(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		o, err := openChat(ctx, st, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		id, err := o.callOf(ctx, cmd)
		if err != nil {
			return nil, err
		}
		list, err := o.guests(ctx, id)
		if err != nil {
			return nil, err
		}
		var values []complete.Value
		for _, g := range list {
			if g.State == "pending" || g.State == "accepted" {
				values = append(values, complete.Value{Value: g.Email, Description: g.Name})
			}
		}
		return values, nil
	}
}
