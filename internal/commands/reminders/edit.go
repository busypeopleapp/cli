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
	"busypeople.tech/cli/internal/exitcode"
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
			"when is in 2h, tomorrow 9:00, friday, 17:30 or 2026-12-24 08:00; a day without a time reminds at 9:00. Without --chat, the reminder stands alone and needs a note, its title. A description, on several lines if needed, needs one too. The reminder of a private chat takes neither.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  flagDescription,
				Usage: loc.Get("more about it: a `description` on several lines, - to read it from stdin"),
			},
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
	at, note, description, err := askAdd(ctx, st, cmd)
	if err != nil {
		return err
	}
	if cmd.IsSet(flagMessage) && !cmd.IsSet(flagChat) {
		return app.UsageError{Err: loc.Errorf("--message goes with --chat")}
	}
	if err = checkTexts(st, note, description, cmd.IsSet(flagChat)); err != nil {
		return err
	}
	// The description is always sent, even empty: without it, the server
	// takes bp for a client that knows none, and splits a long note.
	in := api.DocumentsPostReminderInput{Description: &description}
	if note != "" {
		in.Note = &note
	}
	if err = setWhen(st, cmd, at, &in); err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	if description != "" {
		if err = o.takesDescriptions(ctx, st); err != nil {
			return err
		}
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
	return st.Printer.Message(res.JSON201, loc.Get("Reminder set for %s", dueSaid(loc, *res.JSON201)))
}

// askAdd is when the reminder of cmd is due, its note and its description,
// checked: those given, else those of the form.
func askAdd(ctx context.Context, st *app.State, cmd *cli.Command) (string, string, string, error) {
	loc := st.Locale
	var at, note, description string
	var err error
	given := cmd.IsSet(flagDescription)
	if given {
		if description, err = givenDescription(st, cmd); err != nil {
			return at, note, description, err
		}
	}
	args, err := st.Args(ctx, cmd,
		app.Field{Title: loc.Get("When (in 2h, tomorrow 9:00, friday...)"), Required: true},
		app.Field{Title: loc.Get("Note"), Required: !cmd.IsSet(flagChat), Check: checkNote(st)},
		app.Field{
			Title: loc.Get("Description (optional)"), Flag: flagDescription, Long: true, Check: checkDescription(st),
		},
		app.Field{Title: loc.Get("For (optional, me without it)"), Flag: flagFor, Complete: refs.CompleteMembers(st)},
	)
	if err != nil {
		return at, note, description, err
	}
	if len(args) == 0 {
		return at, note, description, app.UsageError{Err: loc.Errorf("say when: in 2h, tomorrow 9:00, 2026-12-24...")}
	}
	if !given { // The form's: a - there is a text.
		if description, err = cleanDescription(st, cmd.String(flagDescription)); err != nil {
			return at, note, description, err
		}
	}
	at = args[0]
	note, err = cleanNote(st, strings.Join(args[1:], " "))
	return at, note, description, err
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

// takesDescriptions refuses a server older than the descriptions of
// reminders: it would drop one without a word. Such a server doesn't know the
// route of one reminder; the others answer that this one doesn't exist.
func (o *opened) takesDescriptions(ctx context.Context, st *app.State) error {
	_, err := o.c.DocumentsRemindersReminderIdGetWithResponse(ctx, uuid.UUID{},
		&api.DocumentsRemindersReminderIdGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if status(err) == http.StatusMethodNotAllowed {
		return o.tooOld(st)
	}
	return nil
}

// setWhen sets the day, time and zone of in from s, read in --tz or the
// local zone; a time past is refused.
func setWhen(st *app.State, cmd *cli.Command, s string, in *api.DocumentsPostReminderInput) error {
	zone := st.Zone
	if cmd.IsSet(flagTZ) {
		zone = cmd.String(flagTZ)
	}
	day, clock, err := readWhen(st, s, zone)
	if err != nil {
		return err
	}
	in.Date = openapi_types.Date{Time: day}
	if clock != "" {
		in.Time = &clock
	}
	if zone != "" {
		in.Zone = &zone
	}
	return nil
}

// readWhen reads the day and the time (HH:MM, empty for a day alone) s names
// in zone, the local one when it is empty; a time past is refused.
func readWhen(st *app.State, s, zone string) (time.Time, string, error) {
	loc := st.Locale
	now := time.Now()
	if zone != "" {
		at, err := location(st, zone)
		if err != nil {
			return time.Time{}, "", err
		}
		now = now.In(at)
	}
	t, timed, err := when.Moment(s, now)
	if err != nil {
		return time.Time{}, "", app.UsageError{
			Err: loc.Errorf("%s is not a time: say in 2h, tomorrow 9:00, friday, 17:30 or 2026-12-24 08:00", s),
		}
	}
	if timed && !t.After(now) || !timed && t.Before(when.Day(now)) {
		return time.Time{}, "", app.UsageError{Err: loc.Errorf("%s is past", s)}
	}
	if !timed {
		return t, "", nil
	}
	return t, t.Format("15:04"), nil // As the API reads it.
}

// location is the time zone of an IANA name.
func location(st *app.State, zone string) (*time.Location, error) {
	at, err := time.LoadLocation(zone)
	if err != nil || zone == "" {
		return nil, app.UsageError{
			Err: st.Locale.Errorf("%s is not a time zone: use an IANA name such as Europe/Paris", zone),
		}
	}
	return at, nil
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
		id, err := reminderArg(ctx, st, cmd, completeReminders(st, false))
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
		return st.Printer.Message(r, loc.Get("Reminder of %s: %s", dueSaid(loc, r), stateOf(st, r, time.Now())))
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{completeReminders(st, false)}})
}

// noLonger is the error of a reminder that can't be changed because it isn't
// there any more, for the user.
func noLonger(st *app.State) error {
	return exitcode.New(exitcode.NotFound, st.Locale.Errorf("this reminder is no longer available"))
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
		if status(err) == http.StatusNotFound {
			return api.DocumentsReminderOutput{}, noLonger(st)
		}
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
			id, err := reminderArg(ctx, st, cmd, completeReminders(st, true))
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
