package reminders

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

// pagingAll reads every page.
var pagingAll = paging.Options{All: true}

func addCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "add",
		Aliases:   []string{"set"},
		Usage:     loc.Get("Set a reminder, for me or for another member"),
		ArgsUsage: loc.Get("<when> [note...]"),
		Description: loc.Get(
			"when is in 2h, tomorrow 9:00, friday, 17:30 or 2026-12-24 08:00; a day without a time reminds at 9:00. Without --chat, the reminder stands alone and needs a note.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagFor, Usage: loc.Get("the `member` to remind, me without it")},
			&cli.StringFlag{
				Name:  flagChat,
				Usage: loc.Get("the `chat` it is set from, which the member reminded reads"),
			},
			&cli.StringFlag{
				Name:  flagMessage,
				Usage: loc.Get("the `message` of the chat it is about: its number or id"),
			},
			&cli.StringFlag{
				Name:  flagTZ,
				Usage: loc.Get("the time `zone` of when (IANA, Europe/Paris), the local one without it"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runAdd(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagFor: refs.CompleteMembers(st), flagChat: refs.CompleteChats(st),
		flagMessage: refs.CompleteMessages(st, func(cmd *cli.Command) string { return cmd.String(flagChat) }),
	}})
}

func runAdd(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd,
		app.Field{Title: loc.Get("When (in 2h, tomorrow 9:00, friday...)"), Required: true},
		app.Field{Title: loc.Get("Note"), Required: !cmd.IsSet(flagChat)},
		app.Field{Title: loc.Get("For (optional, me without it)"), Flag: flagFor, Complete: refs.CompleteMembers(st)},
	)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return app.UsageError{Err: loc.Errorf("say when: in 2h, tomorrow 9:00, 2026-12-24...")}
	}
	in := api.DocumentsPostReminderInput{}
	if note := strings.TrimSpace(strings.Join(args[1:], " ")); note != "" {
		in.Note = &note
	}
	if cmd.IsSet(flagMessage) && !cmd.IsSet(flagChat) {
		return app.UsageError{Err: loc.Errorf("--message goes with --chat")}
	}
	if !cmd.IsSet(flagChat) && in.Note == nil {
		return app.UsageError{Err: loc.Errorf("a reminder set without --chat needs a note")}
	}
	if err = setWhen(st, cmd, args[0], &in); err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	if err = o.setChat(ctx, cmd, &in); err != nil {
		return err
	}
	if cmd.IsSet(flagFor) {
		m, errMember := o.r.Member(ctx, cmd.String(flagFor))
		if errMember != nil {
			return errMember
		}
		in.For = &m.ID
	}
	res, err := o.c.DocumentsRemindersPostWithResponse(ctx,
		&api.DocumentsRemindersPostParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(res.JSON201, loc.Get("Reminder set for %s", due(loc, *res.JSON201)))
}

// setChat sets the chat and message of in from --chat and --message.
func (o *opened) setChat(
	ctx context.Context,
	cmd *cli.Command,
	in *api.DocumentsPostReminderInput,
) error {
	if !cmd.IsSet(flagChat) {
		return nil
	}
	chat, err := uuid.Parse(cmd.String(flagChat))
	if err != nil {
		c, errChat := o.r.Chat(ctx, cmd.String(flagChat))
		if errChat != nil {
			return errChat
		}
		chat = c.Id
	}
	in.Chat = &chat
	if !cmd.IsSet(flagMessage) {
		return nil
	}
	message, _, err := o.r.MessageRef(ctx, chat, cmd.String(flagMessage))
	if err != nil {
		return err
	}
	in.Message = &message
	return nil
}

// setWhen sets the day, time and zone of in from s, read in --tz or the
// local zone; a time past is refused.
func setWhen(st *app.State, cmd *cli.Command, s string, in *api.DocumentsPostReminderInput) error {
	loc := st.Locale
	zone := st.Zone
	if cmd.IsSet(flagTZ) {
		zone = cmd.String(flagTZ)
	}
	now := time.Now()
	if zone != "" {
		location, err := time.LoadLocation(zone)
		if err != nil {
			return app.UsageError{Err: loc.Errorf("%s is not a time zone: use an IANA name such as Europe/Paris", zone)}
		}
		now = now.In(location)
		in.Zone = &zone
	}
	t, timed, err := when.Moment(s, now)
	if err != nil {
		return app.UsageError{
			Err: loc.Errorf("%s is not a time: say in 2h, tomorrow 9:00, friday, 17:30 or 2026-12-24 08:00", s),
		}
	}
	if timed && !t.After(now) || !timed && t.Before(when.Day(now)) {
		return app.UsageError{Err: loc.Errorf("%s is past", s)}
	}
	in.Date = openapi_types.Date{Time: t}
	if timed {
		in.Time = new(t.Format("15:04"))
	}
	return nil
}

func doneCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return patchCommand(st, &cli.Command{
		Name:  "done",
		Usage: loc.Get("Mark a reminder done, so that it is not sent"),
		Description: loc.Get(
			"A to-do's reminder is done with its to-do: check the to-do in its page, or complete its task.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{Name: flagUndo, Usage: loc.Get("marks it not done")}},
	}, func(cmd *cli.Command) api.DocumentsPatchReminderInput {
		return api.DocumentsPatchReminderInput{Done: new(!cmd.Bool(flagUndo))}
	})
}

func offCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return patchCommand(st, &cli.Command{
		Name:  "off",
		Usage: loc.Get("Turn a reminder off before it is sent"),
		Flags: []cli.Flag{&cli.BoolFlag{Name: flagUndo, Usage: loc.Get("turns it back on")}},
	}, func(cmd *cli.Command) api.DocumentsPatchReminderInput {
		return api.DocumentsPatchReminderInput{Disabled: new(!cmd.Bool(flagUndo))}
	})
}

// patchCommand completes cmd into a command changing the reminder given
// with the input change makes.
func patchCommand(
	st *app.State,
	cmd *cli.Command,
	change func(cmd *cli.Command) api.DocumentsPatchReminderInput,
) *cli.Command {
	loc := st.Locale
	cmd.ArgsUsage = loc.Get("<reminder id>")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd,
			app.Field{Title: loc.Get("Reminder"), Required: true, Complete: completeReminders(st, false)})
		if err != nil {
			return err
		}
		if len(args) != 1 {
			return app.UsageError{Err: loc.Errorf("%s takes one reminder id", cmd.FullName())}
		}
		id, err := reminderID(st, args[0])
		if err != nil {
			return err
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		r, err := o.patch(ctx, st, id, change(cmd))
		if err != nil {
			return err
		}
		return st.Printer.Message(r, loc.Get("Reminder of %s: %s", due(loc, r), stateOf(st, r, time.Now())))
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{completeReminders(st, false)}})
}

// patch changes the reminder id as in says.
func (o *opened) patch(
	ctx context.Context,
	st *app.State,
	id uuid.UUID,
	in api.DocumentsPatchReminderInput,
) (api.DocumentsReminderOutput, error) {
	res, err := o.c.DocumentsRemindersReminderIdPatchWithResponse(ctx, id,
		&api.DocumentsRemindersReminderIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
	if err != nil {
		if status(err) == http.StatusConflict {
			return api.DocumentsReminderOutput{}, st.Locale.Errorf(
				"this reminder can't change so: it was already sent, or it is a to-do's, done with its to-do",
			)
		}
		return api.DocumentsReminderOutput{}, st.APIError(o.ws, err)
	}
	return *res.JSON200, nil
}

func cancelCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "cancel",
		Usage:     loc.Get("Cancel a reminder I set for someone, before it is sent"),
		ArgsUsage: loc.Get("<reminder id>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Reminder"), Required: true, Complete: completeReminders(st, true)})
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return app.UsageError{Err: loc.Errorf("%s takes one reminder id", cmd.FullName())}
			}
			id, err := reminderID(st, args[0])
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			_, err = o.c.DocumentsRemindersReminderIdDeleteWithResponse(ctx, id,
				&api.DocumentsRemindersReminderIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				if status(err) == http.StatusNotFound {
					return loc.Errorf(
						"no reminder %s that I set for someone and that is not sent yet: see bp rem others",
						id,
					)
				}
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(map[string]string{"cancelled": id.String()}, loc.Get("Reminder cancelled"))
		},
	}, complete.Spec{Args: []complete.Func{completeReminders(st, true)}})
}

// status is the HTTP status of an API error, 0 for other errors.
func status(err error) int {
	if apiErr, ok := errors.AsType[*api.APIError](err); ok {
		return apiErr.Status
	}
	return 0
}
