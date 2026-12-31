// Package forms is bp forms: the forms that the buttons of bots' messages
// open, shown, submitted and canceled without being asked anything. bp
// messages act opens them, and asks their questions on a terminal.
package forms

import (
	"context"
	"errors"
	"slices"

	"busypeople.tech/server/pkg/integration/forms"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/botforms"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/formview"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// The flags of submit.
const (
	flagValues     = "values-file"
	flagSubmission = "submission"
)

// Command is bp forms.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "forms",
		Aliases: []string{"fm"},
		Usage:   loc.Get("Show, submit and cancel the forms that the buttons of bots open"),
		Description: loc.Get(
			"bp messages act opens a form, with the button of a message, and asks its questions on a terminal. These commands ask no answer: they are for scripts. A form is named by its id, which bp messages act gives in the plain and JSON modes. Only the person who opened it reads it, and it is deleted an hour after its last change.",
		),
		Commands: []*cli.Command{showCommand(st), submitCommand(st), cancelCommand(st)},
	}
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onForm(st, &cli.Command{
		Name:      "show",
		Usage:     loc.Get("Show where a form is, and what it asks"),
		ArgsUsage: loc.Get("<form>"),
		Description: loc.Get(
			"The state is open (to fill in), waiting (for the bot), done, canceled, or failed (the bot gave no form). --json gives the form with its inputs, rules and buttons, the values last sent and what the bot says is wrong with them.",
		),
	}, 1, func(ctx context.Context, _ *cli.Command, c botforms.Client, id uuid.UUID) error {
		s, err := c.Read(ctx, id)
		if err != nil {
			return err
		}
		return formview.Print(ctx, c, s)
	})
}

func submitCommand(st *app.State) *cli.Command {
	loc := st.Locale
	cmd := onForm(st, &cli.Command{
		Name:      "submit",
		Usage:     loc.Get("Send the values of a form with one of its buttons"),
		ArgsUsage: loc.Get("<form> <button>"),
		Description: loc.Get(
			"The button is named by its id. The values are a JSON object, by the id of the input: a text, a number, true or false, the id of an option, or a list of ids; a date is 2027-01-04, a time 09:30, a moment 2027-01-04T09:30:00+01:00. What is left out is empty, even an input the form starts with a value. bp checks them first: when some are wrong, nothing is sent, and --json gives the rules broken by each input. It then waits for the bot, for as long as --wait, and shows the form as it is: still waiting without an answer, which bp forms show reads later. bp never sends a form again by itself.\n\nA button that asks to confirm needs --yes. One for people only is refused but on a terminal, where bp asks, whatever --yes says: it keeps an AI app from pressing it by mistake, not one that calls the API itself.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name: flagValues, Aliases: []string{"F"}, TakesFile: true,
				Usage: loc.Get("reads the values, a JSON object, from this `file`; - reads stdin"),
			},
			&cli.IntFlag{
				Name:  flagSubmission,
				Usage: loc.Get("sends only if the form is still at this submission `number`, as bp forms show gave it"),
			},
			formview.WaitFlag(st),
		},
	}, 2, submit)
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{complete.Words(), completeButtons(st)}})
}

func cancelCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onForm(st, &cli.Command{
		Name:      "cancel",
		Usage:     loc.Get("Cancel a form without sending it"),
		ArgsUsage: loc.Get("<form>"),
	}, 1, func(ctx context.Context, _ *cli.Command, c botforms.Client, id uuid.UUID) error {
		if err := c.Cancel(ctx, id); err != nil {
			return err
		}
		return st.Printer.Message(nil, loc.Get("Form canceled"))
	})
}

func submit(ctx context.Context, cmd *cli.Command, c botforms.Client, id uuid.UUID) error {
	st, loc := c.St, c.St.Locale
	raw := "{}"
	if path := cmd.String(flagValues); path != "" {
		var err error
		if raw, err = st.ReadText(path); err != nil {
			return err
		}
	}
	s, err := c.Read(ctx, id)
	if err != nil {
		return err
	}
	if err = ready(cmd, st, s); err != nil {
		return err
	}
	step, err := botforms.NewStep(loc, s)
	if err != nil {
		return err
	}
	button := buttonOf(step, cmd.Args().Get(1))
	if button == nil {
		return noButton(st, cmd.Args().Get(1), id)
	}
	if _, views := st.Printer.Views(); button.PeopleOnly && !views {
		return exitcode.New(exitcode.Forbidden, loc.Errorf(
			"the button %s is for people only: press it on a terminal, or in the web app", button.ID))
	}
	values, err := step.CheckValues(button.ID, []byte(raw))
	if broken, ok := errors.AsType[*botforms.BrokenError](err); ok {
		return formview.Refuse(c, step, broken)
	}
	if errors.Is(err, botforms.ErrNoButton) {
		return noButton(st, button.ID, id)
	}
	if err != nil {
		return err
	}
	if err = agree(ctx, st, button); err != nil {
		return err
	}
	before := s
	s, err = c.Submit(ctx, before, button.ID, values)
	if broken, ok := errors.AsType[*botforms.BrokenError](err); ok {
		return formview.Refuse(c, step, broken)
	}
	if err != nil {
		return refused(ctx, c, before, err)
	}
	return formview.WaitAndPrint(ctx, c, s, cmd.Duration(formview.FlagWait))
}

// refused is err, of the form s that was not taken; where it is now when it
// moved meanwhile.
func refused(ctx context.Context, c botforms.Client, s *botforms.State, err error) error {
	code, coded := errors.AsType[*exitcode.Error](err)
	_, told := errors.AsType[*conversation.RefusedError](err)
	if told || !coded || code.ExitCode() != exitcode.Conflict {
		return err
	}
	now, errRead := c.Read(ctx, s.Id)
	if errRead != nil || !botforms.Moved(s, now) {
		return err
	}
	return exitcode.New(exitcode.Conflict, c.St.Locale.Errorf(
		"nothing was sent: the form changed meanwhile, it is now at the submission %d and its state is %s, see bp forms show %s",
		now.Submission,
		now.State,
		now.Id,
	))
}

// ready refuses to send a form that is not to fill in, or no longer the one
// the script read.
func ready(cmd *cli.Command, st *app.State, s *botforms.State) error {
	loc := st.Locale
	switch {
	case cmd.IsSet(flagSubmission) && cmd.Int(flagSubmission) != int(s.Submission):
		return exitcode.New(exitcode.Conflict, loc.Errorf(
			"nothing was sent: the form is at the submission %d, see bp forms show %s", s.Submission, s.Id))
	case s.State != botforms.StateOpen:
		return exitcode.New(exitcode.Conflict, loc.Errorf(
			"nothing was sent: the form is not to fill in now, its state is %s", s.State))
	}
	return nil
}

// agree asks what the button wants asked, on a terminal; elsewhere, its own
// question needs --yes.
func agree(ctx context.Context, st *app.State, button *forms.Item) error {
	loc := st.Locale
	env, views := st.Printer.Views()
	if !views {
		if text := botforms.Say(loc, button.Confirm); text != "" && !st.Yes {
			return app.UsageError{Err: loc.Errorf("the button asks: %s Add --yes to go ahead", text)}
		}
		return nil
	}
	err := formview.Agree(ctx, env, st.Yes, button)
	if errors.Is(err, tui.ErrAborted) {
		return loc.Errorf("nothing done")
	}
	return err
}

// onForm completes cmd, whose n arguments start with <form>.
func onForm(
	st *app.State, cmd *cli.Command, n int,
	run func(ctx context.Context, cmd *cli.Command, c botforms.Client, id uuid.UUID) error,
) *cli.Command {
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		if cmd.Args().Len() != n {
			return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
		}
		id, err := uuid.Parse(cmd.Args().First())
		if err != nil {
			return app.UsageError{Err: st.Locale.Errorf(
				"%s is not the id of a form: bp messages act gives it", cmd.Args().First())}
		}
		c, err := client(ctx, st)
		if err != nil {
			return err
		}
		return run(ctx, cmd, c, id)
	}
	return cmd
}

func client(ctx context.Context, st *app.State) (botforms.Client, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return botforms.Client{}, err
	}
	return botforms.Client{St: st, WS: ws, R: refs.New(st, ws, c)}, nil
}

func buttonOf(step *botforms.Step, id string) *forms.Item {
	for _, b := range buttons(step) {
		if b.ID == id {
			return &b
		}
	}
	return nil
}

// buttons are the submit buttons of a form, those hidden too: the values
// given may show them.
func buttons(step *botforms.Step) []forms.Item {
	var list []forms.Item
	for _, g := range step.Form().Groups {
		list = append(list, slices.DeleteFunc(slices.Clone(g.Items), func(it forms.Item) bool {
			return it.Type != forms.TypeSubmit
		})...)
	}
	return list
}

func noButton(st *app.State, button string, id uuid.UUID) error {
	return exitcode.New(exitcode.NotFound, st.Locale.Errorf(
		"the form has no button %s with these values: see bp forms show %s", button, id))
}

// completeButtons completes the buttons of the form a command line names.
func completeButtons(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		id, err := uuid.Parse(cmd.Args().First())
		if err != nil {
			return nil, nil //nolint:nilerr // Nothing to complete.
		}
		c, err := client(ctx, st)
		if err != nil {
			return nil, err
		}
		s, err := c.Read(ctx, id)
		if err != nil || s.Form == nil {
			return nil, err
		}
		step, err := botforms.NewStep(st.Locale, s)
		if err != nil {
			return nil, err
		}
		var values []complete.Value
		for _, b := range buttons(step) {
			values = append(values, complete.Value{Value: b.ID, Description: botforms.Say(st.Locale, b.Label)})
		}
		return values, nil
	}
}
