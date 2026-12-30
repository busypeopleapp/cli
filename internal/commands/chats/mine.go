package chats

import (
	"context"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

// The values of --mute that are no time.
const (
	muteOn  = "on"
	muteOff = "off"
)

var (
	// notifyLevels are the values of --notify.
	notifyLevels = []string{"all", "mentions", "none"}
	// emailLevels are the values of --email.
	emailLevels = []string{"batched", "daily", "off"}
)

func joinCommand(st *app.State) *cli.Command {
	loc := st.Locale
	values := refs.CompletePublicChannels(st)
	return complete.Set(&cli.Command{
		Name:      "join",
		Usage:     loc.Get("Join a public channel"),
		ArgsUsage: loc.Get("<chat>"),
		Description: loc.Get(
			"Workspace admins also join closed channels and groups, by their id, which the admin log records.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, c, err := openPicked(ctx, st, cmd, values)
			if err != nil {
				return err
			}
			res, err := o.r.Client().ChatsIdJoinPostWithResponse(ctx, c.Id,
				&api.ChatsIdJoinPostParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("%s joined", o.name(ctx, c)))
		},
	}, complete.Spec{Args: []complete.Func{values}})
}

func leaveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "leave",
		Usage:     loc.Get("Leave a channel or a group"),
		ArgsUsage: loc.Get("<chat>"),
		Description: loc.Get(
			"The last admin of a channel names another one first (bp chats members role). A direct chat is hidden instead: bp chats prefs --hide.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, c, err := openChat(ctx, st, cmd)
			if err != nil {
				return err
			}
			name := o.name(ctx, c)
			if c.Kind == api.ChatsChatOutputKindDirect {
				return app.UsageError{
					Err: loc.Errorf("a direct chat isn't left but hidden: bp chats prefs %s --hide", c.Id),
				}
			}
			if c.Visibility != api.ChatsChatOutputVisibilityPublic {
				if err = st.Confirm(ctx, loc.Get("Leave %s? Only an invitation lets you back in.", name)); err != nil {
					return err
				}
			}
			if _, err = o.r.Client().ChatsIdLeavePostWithResponse(ctx, c.Id,
				&api.ChatsIdLeavePostParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(c, loc.Get("%s left", name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

func prefsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "prefs",
		Usage:     loc.Get("Show or change my notifications of a chat, mute it, hide it"),
		ArgsUsage: loc.Get("<chat>"),
		Description: loc.Get(
			"Without flags, shows them. --mute takes on, off, or when it ends: in 2h, tomorrow 9:00, friday.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagMute, Usage: loc.Get("mutes it (on), until a `time`, or no more (off)")},
			&cli.StringFlag{Name: flagNotify, Usage: loc.Get("`what` notifies me: all, mentions or none")},
			&cli.BoolFlag{Name: flagHide, Usage: loc.Get("hides it from my chats, or shows it with --hide=false")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runPrefs(ctx, st, cmd) },
	}, complete.Spec{
		Args: []complete.Func{refs.CompleteChats(st)},
		Flags: map[string]complete.Func{
			flagMute: complete.Words(muteOn, muteOff), flagNotify: complete.Words(notifyLevels...),
		},
	})
}

func runPrefs(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	var body api.ChatsPatchPrefsInput
	if cmd.IsSet(flagNotify) {
		level, err := oneOf(st, cmd, flagNotify, notifyLevels...)
		if err != nil {
			return err
		}
		body.Notify = new(api.ChatsPatchPrefsInputNotify(level))
	}
	if cmd.IsSet(flagHide) {
		body.Hidden = new(cmd.Bool(flagHide))
	}
	if cmd.IsSet(flagMute) {
		if err := setMute(st, cmd.String(flagMute), &body); err != nil {
			return err
		}
	}
	o, c, err := openChat(ctx, st, cmd)
	if err != nil {
		return err
	}
	if body == (api.ChatsPatchPrefsInput{}) {
		m := c.Membership
		if m == nil {
			return loc.Errorf("you are not a member of %s: join it with bp chats join", o.name(ctx, c))
		}
		return st.Printer.Object(m, []output.Field{
			{Label: loc.Get("Chat"), Value: o.name(ctx, c)},
			{Label: loc.Get("Notifications"), Value: notifications(st, string(m.Notify), m.Muted, m.MutedUntil)},
			{Label: loc.Get("Hidden"), Value: yesNo(st, m.Hidden)},
		})
	}
	m, err := o.setPrefs(ctx, c.Id, body)
	if err != nil {
		return err
	}
	text := loc.Get("%s: notifications %s", o.name(ctx, c), notifications(st, string(m.Notify), m.Muted, m.MutedUntil))
	if m.Hidden {
		text = loc.Get("%s, hidden", text)
	}
	return st.Printer.Message(m, text)
}

func notificationsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "notifications",
		Aliases: []string{"n"},
		Usage:   loc.Get("Show or change the emails about the chat messages I did not read"),
		Commands: []*cli.Command{
			{
				Name:  "get",
				Usage: loc.Get("Show when these emails are sent"),
				Action: func(ctx context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() != 0 {
						return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
					}
					o, err := open(ctx, st)
					if err != nil {
						return err
					}
					res, err := o.r.Client().ChatsNotificationsGetWithResponse(ctx,
						&api.ChatsNotificationsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
					if err != nil {
						return st.APIError(o.ws, err)
					}
					return st.Printer.Object(res.JSON200,
						[]output.Field{{Label: loc.Get("Emails"), Value: string(res.JSON200.Email)}})
				},
			},
			complete.Set(&cli.Command{
				Name:  "set",
				Usage: loc.Get("Choose when these emails are sent"),
				Description: loc.Get(
					"batched sends them a little after the messages, at most hourly and not while I am online; daily sends one digest a day; off sends none.",
				),
				Flags: []cli.Flag{&cli.StringFlag{
					Name: flagEmail, Required: true, Usage: loc.Get("`when`: batched, daily or off"),
				}},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					level, err := oneOf(st, cmd, flagEmail, emailLevels...)
					if err != nil {
						return err
					}
					o, err := open(ctx, st)
					if err != nil {
						return err
					}
					res, err := o.r.Client().ChatsNotificationsPutWithResponse(ctx,
						&api.ChatsNotificationsPutParams{XBusypeopleWorkspace: o.r.Workspace()},
						api.ChatsPutNotificationsInput{Email: api.ChatsPutNotificationsInputEmail(level)})
					if err != nil {
						return st.APIError(o.ws, err)
					}
					return st.Printer.Message(res.JSON200, loc.Get("emails about unread messages: %s", level))
				},
			}, complete.Spec{Flags: map[string]complete.Func{flagEmail: complete.Words(emailLevels...)}}),
		},
	}
}

func readCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "read",
		Usage:     loc.Get("Mark a chat read, or one of the threads I follow"),
		ArgsUsage: loc.Get("<chat>"),
		Flags: []cli.Flag{&cli.StringFlag{
			Name: flagThread, Aliases: []string{"t"},
			Usage: loc.Get("the thread of this `message` instead: its number or id"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, c, err := openChat(ctx, st, cmd)
			if err != nil {
				return err
			}
			var root uuid.UUID
			if cmd.IsSet(flagThread) {
				id, m, errThread := o.r.MessageRef(ctx, c.Id, cmd.String(flagThread))
				if errThread != nil {
					return errThread
				}
				if m != nil && m.ThreadRoot != nil {
					id = *m.ThreadRoot
				}
				root = id
			}
			read, err := o.markRead(ctx, c, root)
			if err != nil {
				return err
			}
			if root != uuid.Nil {
				return st.Printer.Message(read, loc.Get("thread of %s marked read", o.name(ctx, c)))
			}
			return st.Printer.Message(read, loc.Get("%s marked read", o.name(ctx, c)))
		},
	}, complete.Spec{
		Args: []complete.Func{refs.CompleteChats(st)},
		Flags: map[string]complete.Func{
			flagThread: refs.CompleteMessages(st, func(cmd *cli.Command) string { return cmd.Args().First() }),
		},
	})
}

// setPrefs changes the user's preferences for chat.
func (o *opened) setPrefs(
	ctx context.Context,
	chat uuid.UUID,
	body api.ChatsPatchPrefsInput,
) (*api.ChatsMemberOutput, error) {
	res, err := o.r.Client().ChatsIdPrefsPatchWithResponse(ctx, chat,
		&api.ChatsIdPrefsPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
	if err != nil {
		return nil, o.st.APIError(o.ws, err)
	}
	return res.JSON200, nil
}

// markRead marks c read up to its last change, or its thread of root when
// not zero.
func (o *opened) markRead(ctx context.Context, c *api.ChatsChatOutput, root uuid.UUID) (*api.ChatsReadOutput, error) {
	return conversation.Client{St: o.st, WS: o.ws, R: o.r}.MarkRead(ctx, c.Id, root, c.LastSeq)
}

// setMute sets the mute s asks for: on, off, or until a time.
func setMute(st *app.State, s string, body *api.ChatsPatchPrefsInput) error {
	switch s {
	case muteOn, muteOff:
		body.Muted = new(s == muteOn)
		return nil
	}
	now := time.Now()
	if location, err := time.LoadLocation(st.Zone); err == nil && st.Zone != "" {
		now = now.In(location)
	}
	until, _, err := when.Moment(s, now)
	if err != nil {
		return app.UsageError{Err: st.Locale.Errorf(
			"--mute takes on, off, or a time such as in 2h, tomorrow 9:00, friday or 2026-12-24 08:00",
		)}
	}
	if !until.After(now) {
		return app.UsageError{Err: st.Locale.Errorf("%s is past", s)}
	}
	body.Muted, body.MutedUntil = new(true), &until
	return nil
}

// notifications says what notifies the user of a chat: all, mentions,
// none, or muted.
func notifications(st *app.State, level string, muted bool, until *time.Time) string {
	loc := st.Locale
	switch {
	case muted && until != nil:
		return loc.Get("%s, muted until %s", level, moment(loc, until))
	case muted:
		return loc.Get("%s, muted", level)
	}
	return level
}
