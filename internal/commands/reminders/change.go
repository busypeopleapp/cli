package reminders

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/tui"
)

// The longest texts of a reminder, in characters.
const (
	maxNote        = 140
	maxDescription = 4000
)

// The sources of the reminders members set, from a chat or alone.
const (
	sourceTodo = "todo"
	sourceChat = "chat"
	sourceNote = "note"
)

// changes are those of a reminder: nil keeps a value.
type changes struct {
	note, description, when, zone *string
}

func editCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "edit",
		Aliases:   []string{"update"},
		Usage:     loc.Get("Change the text or the date of a reminder I set for myself"),
		ArgsUsage: loc.Get("<reminder id>"),
		Description: loc.Get(
			"Until it is sent. Only what is given changes. Without a flag, in interactive mode, a form shows what it is now.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagNote, Usage: loc.Get("the new `note`: its title, up to 140 characters")},
			&cli.StringFlag{
				Name:  flagDescription,
				Usage: loc.Get("the new `description`, - to read it from stdin; empty removes it"),
			},
			&cli.StringFlag{
				Name: flagWhen,
				Usage: loc.Get(
					"the new `date`, as bp rem add reads it, in the time zone of the reminder; a day alone reminds at 9:00",
				),
			},
			&cli.StringFlag{Name: flagTZ, Usage: loc.Get("the new time `zone` (IANA, Europe/Paris)")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runEdit(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{completeEditable(st)}})
}

func runEdit(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	c, err := changesOf(st, cmd)
	if err != nil {
		return err
	}
	id, err := reminderArg(ctx, st, cmd, completeEditable(st))
	if err != nil {
		return err
	}
	env, views := st.Printer.Views()
	if c == (changes{}) && !views {
		return app.UsageError{Err: loc.Errorf("nothing to change: give --note, --description, --when or --tz")}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	r, err := o.reminder(ctx, st, id)
	if err != nil {
		return err
	}
	if err = o.editable(ctx, st, r); err != nil {
		return err
	}
	if c == (changes{}) {
		if c, err = o.askChanges(ctx, st, env, r); err != nil {
			return err
		}
	}
	if c == (changes{}) {
		return st.Printer.Message(r, loc.Get("Reminder unchanged"))
	}
	if r, err = o.edit(ctx, st, r, c); err != nil {
		return err
	}
	return st.Printer.Message(r, loc.Get("Reminder changed: %s, %s", o.what(st, *r), dueSaid(loc, *r)))
}

// changesOf are the changes the flags of cmd ask for, their texts checked.
func changesOf(st *app.State, cmd *cli.Command) (changes, error) {
	var c changes
	if cmd.IsSet(flagNote) {
		note, err := cleanNote(st, cmd.String(flagNote))
		if err != nil {
			return c, err
		}
		c.note = &note
	}
	if cmd.IsSet(flagDescription) {
		description, err := givenDescription(st, cmd)
		if err != nil {
			return c, err
		}
		c.description = &description
	}
	if cmd.IsSet(flagWhen) {
		c.when = new(cmd.String(flagWhen))
	}
	if cmd.IsSet(flagTZ) {
		c.zone = new(cmd.String(flagTZ))
	}
	return c, nil
}

// editable tells why the text and the date of r can't change: only those of
// a reminder the user set for themselves do, until it is sent.
func (o *opened) editable(ctx context.Context, st *app.State, r *api.DocumentsReminderOutput) error {
	me := o.me(ctx)
	switch {
	case r.Source != sourceChat && r.Source != sourceNote:
		return exitcode.New(exitcode.Conflict, st.Locale.Errorf(
			"the reminder of a page follows its page: change the date there",
		))
	case r.User != me || r.CreatedBy == nil || *r.CreatedBy != me:
		return exitcode.New(exitcode.Conflict, st.Locale.Errorf(
			"only a reminder I set for myself can be changed",
		))
	case r.Sent:
		return exitcode.New(exitcode.Conflict, st.Locale.Errorf(
			"this reminder was already sent: it can't be changed any more",
		))
	}
	return nil
}

// edit makes the changes c of r.
func (o *opened) edit(
	ctx context.Context,
	st *app.State,
	r *api.DocumentsReminderOutput,
	c changes,
) (*api.DocumentsReminderOutput, error) {
	in, err := c.body(st, r)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(in)
	if err != nil {
		return nil, fmt.Errorf("failed to write the reminder: %w", err)
	}
	res, err := o.c.DocumentsRemindersReminderIdPatchWithBodyWithResponse(ctx, r.Id,
		&api.DocumentsRemindersReminderIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()},
		"application/json", bytes.NewReader(data))
	if status(err) == http.StatusNotFound {
		return nil, noLonger(st)
	}
	if status(err) == http.StatusConflict {
		return nil, exitcode.New(exitcode.Conflict, st.Locale.Errorf(
			"this reminder can't be changed: it was sent meanwhile, or I did not set it for myself",
		))
	}
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON200, nil
}

// body is what c sends to change r: only what changes. A date is read in the
// time zone given, else the reminder's, else the local one, then sent too.
func (c changes) body(st *app.State, r *api.DocumentsReminderOutput) (map[string]any, error) {
	in := map[string]any{}
	note, description, zone := deref(r.Note), deref(r.Description), deref(r.Zone)
	if c.note != nil {
		note = *c.note
		in["note"] = note
	}
	if c.description != nil {
		description = *c.description
		in["description"] = description
	}
	if err := checkTexts(st, note, description, r.Chat != nil); err != nil && (c.note != nil || c.description != nil) {
		return nil, err
	}
	if c.zone != nil {
		zone = *c.zone
		if _, err := location(st, zone); err != nil {
			return nil, err
		}
		in["zone"] = zone
	}
	if c.when != nil {
		if zone == "" && st.Zone != "" {
			zone = st.Zone
			in["zone"] = zone
		}
		day, clock, err := readWhen(st, *c.when, zone)
		if err != nil {
			return nil, err
		}
		// Without a time, the one it had goes: a day alone is at 9:00.
		in["date"], in["time"] = day.Format(time.DateOnly), clock
	}
	return in, nil
}

// askChanges asks for the changes of r, in a form that starts with what it
// is now. The reminder of a private chat has no text.
func (o *opened) askChanges(
	ctx context.Context,
	st *app.State,
	env tui.Env,
	r *api.DocumentsReminderOutput,
) (changes, error) {
	loc := st.Locale
	texts := true
	if r.Chat != nil {
		if c, err := o.r.Chat(ctx, r.Chat.String()); err == nil {
			texts = !private.Is(c)
		}
	}
	now := [4]string{
		conversation.Clean(deref(r.Note)), conversation.CleanLines(deref(r.Description)), moment(r), deref(r.Zone),
	}
	answers := now
	note, description, at, zone := &answers[0], &answers[1], &answers[2], &answers[3]
	var fields []tui.FormField
	if texts {
		fields = append(fields,
			tui.FormField{Title: loc.Get("Note"), Value: note, Required: r.Chat == nil, Check: checkNote(st)},
			tui.FormField{
				Title: loc.Get("Description (optional)"), Value: description, Long: true, Check: checkDescription(st),
			},
		)
	}
	fields = append(fields,
		tui.FormField{
			Title: loc.Get("When (in 2h, tomorrow 9:00, friday...)"), Value: at, Required: true,
			Check: func(s string) error {
				if s == now[2] {
					return nil
				}
				_, _, err := readWhen(st, s, *zone)
				return err
			},
		},
		tui.FormField{
			Title: loc.Get("Time zone"), Value: zone, Required: now[3] != "",
			Check: func(s string) error {
				if s == "" {
					return nil
				}
				_, err := location(st, s)
				return err
			},
		},
	)
	if err := tui.Form(ctx, env, fields); err != nil {
		return changes{}, err
	}
	var err error
	if *note, err = cleanNote(st, *note); err != nil {
		return changes{}, err
	}
	if *description, err = cleanDescription(st, *description); err != nil {
		return changes{}, err
	}
	changed := func(i int) *string {
		if answers[i] == now[i] {
			return nil
		}
		return &answers[i]
	}
	return changes{note: changed(0), description: changed(1), when: changed(2), zone: changed(3)}, nil
}

// givenDescription is --description, read from stdin when it is -.
func givenDescription(st *app.State, cmd *cli.Command) (string, error) {
	text := cmd.String(flagDescription)
	if text == "-" {
		var err error
		if text, err = st.ReadText(text); err != nil {
			return "", err
		}
	}
	return cleanDescription(st, text)
}

// cleanNote puts a note on one line, and refuses one too long.
func cleanNote(st *app.State, note string) (string, error) {
	note = strings.Join(strings.Fields(note), " ")
	if n := utf8.RuneCountInString(note); n > maxNote {
		return "", app.UsageError{Err: st.Locale.Errorf(
			"the note has %d characters, %d at most: put the rest in --description", n, maxNote,
		)}
	}
	return note, nil
}

// cleanDescription is a description as the server keeps it, or the error of
// one too long.
func cleanDescription(st *app.State, description string) (string, error) {
	description = strings.TrimSpace(strings.ReplaceAll(description, "\r\n", "\n"))
	if n := utf8.RuneCountInString(description); n > maxDescription {
		return "", app.UsageError{Err: st.Locale.Errorf(
			"the description has %d characters, %d at most", n, maxDescription,
		)}
	}
	return description, nil
}

// checkNote and checkDescription check the fields of a form.
func checkNote(st *app.State) func(string) error {
	return func(s string) error {
		_, err := cleanNote(st, s)
		return err
	}
}

func checkDescription(st *app.State) func(string) error {
	return func(s string) error {
		_, err := cleanDescription(st, s)
		return err
	}
}

// checkTexts refuses a reminder without a note that needs one: one that
// stands alone, or has a description.
func checkTexts(st *app.State, note, description string, chat bool) error {
	switch {
	case note != "":
		return nil
	case !chat:
		return app.UsageError{Err: st.Locale.Errorf("a reminder set without --chat needs a note")}
	case description != "":
		return app.UsageError{Err: st.Locale.Errorf("a description needs a note")}
	}
	return nil
}
