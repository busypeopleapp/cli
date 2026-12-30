// Package callbots is what bp calls and bp events call share about the bots
// of the integrations in a call, which listen to the people who let them:
// who they are, and the subcommands listing, inviting and removing them.
package callbots

import (
	"context"
	"maps"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// Bot is a bot invited to a call or in it.
type Bot = api.CallsrestCallBotOutput

// Call is a call going on, and how its bots change.
type Call struct {
	R *refs.Resolver
	// Label names what the call is of: a chat, an event.
	Label string
	Bots  []Bot
	// Invite invites a bot, a member, telling it the project the call is
	// about when there is one. It returns the API's answer.
	Invite func(ctx context.Context, bot uuid.UUID, project *uuid.UUID) (any, error)
	// Remove takes out a bot, by its Id in the call.
	Remove func(ctx context.Context, bot uuid.UUID) error
}

// Host is what has the call: a chat or an event, the first argument of the
// subcommands.
type Host struct {
	// Title names that argument in the forms.
	Title string
	// Alone, WithBot and WithAnyBot are the arguments of list, invite and
	// remove.
	Alone, WithBot, WithAnyBot string
	// Flags are those of every subcommand, made for each.
	Flags func() []cli.Flag
	// Complete completes the argument, and the flags.
	Complete complete.Spec
	// Open finds the call going on; none is an error.
	Open func(ctx context.Context, cmd *cli.Command, ref string) (*Call, error)
}

// Command is the bots subcommand of the calls of host.
func Command(st *app.State, host Host) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "bots",
		Usage: loc.Get("See the bots listening to the call going on, invite and remove them"),
		Description: loc.Get(
			"The bot of an integration, to transcribe a call for example: one at most in a call. It only hears the people who accept, each asked in the apps at every call.",
		),
		Commands: []*cli.Command{host.list(st), host.invite(st), host.remove(st)},
	}
}

// Names says who bots are and what each is doing: Acme CI (listening).
func Names(loc i18n.Locale, bots []Bot) string {
	names := make([]string, len(bots))
	for i, b := range bots {
		names[i] = strings.Join([]string{b.Name, " (", state(loc, b.State), ")"}, "")
	}
	return strings.Join(names, ", ")
}

func (h Host) list(st *app.State) *cli.Command {
	loc := st.Locale
	return h.command(st, &cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the bots invited to the call going on, or in it"),
		ArgsUsage: h.Alone,
	}, 1, nil, func(ctx context.Context, _ *cli.Command, c *Call, _ string) error {
		w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("STATE"), loc.Get("INVITED"), loc.Get("BY")).
			Empty(loc.Get("No bot."))
		for _, b := range c.Bots {
			by := ""
			if b.InvitedBy != nil {
				by = b.InvitedBy.Name
			}
			if err := w.Add(
				b, b.Id.String(), b.Name, state(loc, b.State), conversation.Moment(loc, b.InvitedAt), by,
			); err != nil {
				return err
			}
		}
		return w.Close(ctx)
	})
}

func (h Host) invite(st *app.State) *cli.Command {
	loc := st.Locale
	completion := completeBots(st)
	cmd := h.command(st, &cli.Command{
		Name:      "invite",
		Usage:     loc.Get("Invite a bot to the call going on"),
		ArgsUsage: h.WithBot,
		Description: loc.Get(
			"For who started the call, and the organizer of its event. A bot is named by its name, its handle (@acme) or its id. It has a minute to join: you get a notification when it doesn't.",
		),
		Flags: []cli.Flag{&cli.StringFlag{
			Name: refs.FlagProject, Aliases: []string{"p"},
			Usage: loc.Get("the `project` the call is about, told to the bot when it sees it"),
		}},
	}, 2, completion, func(ctx context.Context, cmd *cli.Command, c *Call, ref string) error {
		if ref == "" {
			return wrongArgs(st, cmd)
		}
		var project *uuid.UUID
		if named := cmd.String(refs.FlagProject); named != "" {
			p, err := c.R.Project(ctx, named)
			if err != nil {
				return err
			}
			project = &p.Id
		}
		bots, err := able(ctx, c.R)
		if err != nil {
			return err
		}
		bot, err := refs.Pick(loc, ref, bots,
			func(m member) (uuid.UUID, []string) {
				names := []string{refs.MemberName(m)}
				if m.Bot != nil {
					names = append(names, m.Bot.Handle, strings.Join([]string{"@", m.Bot.Handle}, ""))
				}
				return m.UserId, names
			}, loc.Errorf("no bot %s can join calls: see bp m ls --bots", ref))
		if err != nil {
			return err
		}
		invited, err := c.Invite(ctx, bot.UserId, project)
		if err != nil {
			return c.R.APIError(err)
		}
		return st.Printer.Message(invited, loc.Get("%s invited to the call of %s", refs.MemberName(*bot), c.Label))
	})
	return cmd
}

func (h Host) remove(st *app.State) *cli.Command {
	loc := st.Locale
	// The bots of the call of the command line. Not cached: they come and go.
	completion := func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		c, err := h.Open(ctx, cmd, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, len(c.Bots))
		for i, b := range c.Bots {
			values[i] = refs.Named(b.Id, b.Name, state(loc, b.State))
		}
		return values, nil
	}
	return h.command(st, &cli.Command{
		Name:      "remove",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Take a bot out of the call going on, or its invitation back"),
		ArgsUsage: h.WithAnyBot,
		Description: loc.Get(
			"For who started the call, and the organizer of its event. The bot stops listening at once. Without a name, the only one there.",
		),
	}, 2, nil, func(ctx context.Context, cmd *cli.Command, c *Call, ref string) error {
		if len(c.Bots) == 0 {
			return exitcode.New(exitcode.NotFound, loc.Errorf("no bot is in the call of %s", c.Label))
		}
		bot := &c.Bots[0]
		if ref == "" && len(c.Bots) > 1 {
			return wrongArgs(st, cmd)
		}
		if ref != "" {
			var err error
			if bot, err = refs.Pick(loc, ref, c.Bots,
				func(b Bot) (uuid.UUID, []string) { return b.Id, []string{b.Name, b.User.String()} },
				loc.Errorf("no bot %s in the call of %s", ref, c.Label)); err != nil {
				return err
			}
		}
		if err := c.Remove(ctx, bot.Id); err != nil {
			return c.R.APIError(err)
		}
		return st.Printer.Message(bot, loc.Get("%s removed from the call of %s", bot.Name, c.Label))
	}, completion)
}

// command completes cmd, whose first argument is the host and the second,
// when most is 2, a bot, asked for when ask completes it. more completes
// that bot when it isn't asked for.
func (h Host) command(
	st *app.State, cmd *cli.Command, most int, ask complete.Func,
	run func(ctx context.Context, cmd *cli.Command, c *Call, bot string) error, more ...complete.Func,
) *cli.Command {
	fields := []app.Field{{Title: h.Title, Required: true, Complete: h.Complete.Args[0]}}
	spec := complete.Spec{Args: h.Complete.Args[:1:1], Flags: map[string]complete.Func{}}
	maps.Copy(spec.Flags, h.Complete.Flags)
	if ask != nil {
		fields = append(fields, app.Field{Title: st.Locale.Get("Bot"), Required: true, Complete: ask})
		spec.Args = append(spec.Args, ask)
		spec.Flags[refs.FlagProject] = refs.CompleteProjects(st)
	}
	spec.Args = append(spec.Args, more...)
	if h.Flags != nil {
		cmd.Flags = append(cmd.Flags, h.Flags()...)
	}
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd, fields...)
		if err != nil {
			return err
		}
		if len(args) == 0 || args[0] == "" || len(args) > most || ask != nil && len(args) < most {
			return wrongArgs(st, cmd)
		}
		c, err := h.Open(ctx, cmd, args[0])
		if err != nil {
			return err
		}
		return run(ctx, cmd, c, strings.Join(args[1:], ""))
	}
	return complete.Set(cmd, spec)
}

type member = api.WorkspacesWorkspaceMemberOutput

// able are the bots that can be invited to calls now.
func able(ctx context.Context, r *refs.Resolver) ([]member, error) {
	var bots []member
	err := paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[member], error) {
			res, err := r.Client().WorkspacesMembersGetWithResponse(ctx, &api.WorkspacesMembersGetParams{
				XBusypeopleWorkspace: r.Workspace(), Range: &rng,
				Kind: new(api.WorkspacesMembersGetParamsKind("bot")), CanJoinCalls: new(true),
			})
			if err != nil {
				return paging.Page[member]{}, r.APIError(err)
			}
			return paging.Page[member]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(m member) error {
			// A server that doesn't know the filter gives every bot.
			if m.Bot != nil && m.Bot.CanJoinCalls {
				bots = append(bots, m)
			}
			return nil
		})
	return bots, err //nolint:wrapcheck // The API's error.
}

// completeBots completes the bots that can be invited to calls.
func completeBots(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "call bots" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			bots, err := able(ctx, r)
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, len(bots))
			for i, m := range bots {
				values[i] = complete.Value{Value: m.Bot.Handle, Description: refs.MemberName(m)}
			}
			return values, nil
		})
}

func state(loc i18n.Locale, s api.CallsrestCallBotOutputState) string {
	switch s {
	case api.CallsrestCallBotOutputStateInvited:
		return loc.Get("invited, not there yet")
	case api.CallsrestCallBotOutputStateListening:
		return loc.Get("listening")
	case api.CallsrestCallBotOutputStateDisconnected:
		return loc.Get("connection lost")
	}
	return string(s)
}

func wrongArgs(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}
