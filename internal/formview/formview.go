// Package formview asks the questions of the forms of bots in the terminal
// (Filler), and prints a form for scripts (Print, Refuse). What to ask and
// what is wrong come from package botforms.
package formview

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"busypeople.tech/server/pkg/integration/forms"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/botforms"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/tui"
)

// Filler asks the questions of a form, one after the other, and sends the
// answers. What is typed is kept in memory only.
type Filler struct {
	Forms botforms.Client
	Env   tui.Env
	// Wait is how long to wait for the bot before asking whether to go on.
	Wait time.Duration
	// Inside is that a view takes the terminal back after Fill: what must be
	// read then waits for the person.
	Inside bool

	// lists are the items read for the pickers, by type and project.
	lists map[string][]tui.Option[string]
}

// Fill fills in the form s, step after step, until it is over: done, or
// canceled. Leaving it is an error that says what becomes of it.
func (f *Filler) Fill(ctx context.Context, s *botforms.State) (*botforms.State, error) {
	loc := f.Env.Locale
	var step *botforms.Step
	for {
		switch s.State {
		case botforms.StateWaiting:
			next, err := f.wait(ctx, s)
			if err != nil {
				return nil, err
			}
			s = next
			continue
		case botforms.StateDone, botforms.StateCanceled:
			return s, nil
		case botforms.StateOpen:
		default:
			return nil, Failed(loc, s)
		}
		var err error
		if step, err = f.begin(ctx, step, s); err != nil {
			return nil, err
		}
		if s, err = f.step(ctx, step, s); err != nil {
			return nil, err
		}
	}
}

// Failed is the error of a form its bot never gave.
func Failed(loc i18n.Locale, s *botforms.State) error {
	if text := botforms.Say(loc, s.Message); text != "" {
		return loc.Errorf("%s gave no form: %s", conversation.Clean(s.Integration.Name), text)
	}
	return loc.Errorf("%s gave no form: use the button again later", conversation.Clean(s.Integration.Name))
}

// Ending is what to say of a form that is over: what its bot says, else
// what became of it.
func Ending(loc i18n.Locale, s *botforms.State) string {
	if text := botforms.Say(loc, s.Message); text != "" {
		return text
	}
	if s.State == botforms.StateCanceled {
		return loc.Get("Form canceled")
	}
	return loc.Get("Form completed")
}

// Agree asks what a button wants asked before sending: whether a person
// presses it, when it is for people only, and its own question. yes, from
// --yes, answers the second only. A no is tui.ErrAborted.
func Agree(ctx context.Context, env tui.Env, yes bool, button *forms.Item) error {
	var questions []string
	if button.PeopleOnly {
		questions = append(questions, env.Locale.Get("This button is for people, not for AI apps. Press it yourself?"))
	}
	if text := botforms.Say(env.Locale, button.Confirm); text != "" && !yes {
		questions = append(questions, text)
	}
	for _, q := range questions {
		agreed, err := tui.Confirm(ctx, env, q, false)
		if err != nil {
			return err //nolint:wrapcheck // An aborted form, as is.
		}
		if !agreed {
			return tui.ErrAborted
		}
	}
	return nil
}

// errMenu is a question left to go back to the buttons.
var errMenu = errors.New("back to the buttons")

// leftError is a form the person left: nothing is asked any more.
type leftError struct{ error }

func isLeft(err error) bool {
	_, left := errors.AsType[leftError](err)
	return left
}

// begin shows the step the form s is at: step again, the one last sent, when
// the bot didn't answer it.
func (f *Filler) begin(ctx context.Context, step *botforms.Step, s *botforms.State) (*botforms.Step, error) {
	if step == nil || s.Failure == nil {
		var err error
		if step, err = botforms.NewStep(f.Env.Locale, s); err != nil {
			return nil, err //nolint:wrapcheck // Says to update bp.
		}
		if err = f.start(ctx, step, s); err != nil {
			return nil, err
		}
	}
	if s.Failure == nil {
		return step, nil
	}
	return step, f.warn(f.Env.Locale.Get(
		"The bot didn't answer in time. Your answers are kept: you can send them again."))
}

// start shows what a step is about: its title, what the bot says, and what
// was already answered.
func (f *Filler) start(ctx context.Context, step *botforms.Step, s *botforms.State) error {
	loc, theme, form := f.Env.Locale, f.Env.Theme, step.Form()
	title := "\n" + theme.Heading().Render(botforms.Say(loc, form.Title)) + " " +
		theme.Faint().Render("· "+conversation.Clean(s.Integration.Name))
	if err := f.Env.Print(title); err != nil {
		return err
	}
	if err := f.text(botforms.SayLines(loc, form.Description)); err != nil {
		return err
	}
	if s.Values != nil {
		for _, it := range step.Inputs() {
			if err := f.answered(ctx, step, &it); err != nil {
				return err
			}
		}
	}
	if text := botforms.Say(loc, s.Message); text != "" {
		if err := f.warn(text); err != nil {
			return err
		}
	}
	for _, it := range step.Inputs() {
		if text, wrong := s.Errors[it.ID]; wrong {
			if err := f.warn(label(loc, &it) + ": " + botforms.Say(loc, text.Text)); err != nil {
				return err
			}
		}
	}
	return nil
}

// step asks the questions of a step, then which button to press, until the
// form changes.
func (f *Filler) step(ctx context.Context, step *botforms.Step, s *botforms.State) (*botforms.State, error) {
	for {
		if err := f.questions(ctx, step); err != nil {
			return nil, f.left(step, err)
		}
		chosen, err := f.menu(ctx, step)
		if err != nil {
			return nil, f.left(step, err)
		}
		switch {
		case chosen.button != nil:
			next, errPress := f.press(ctx, step, s, chosen.button)
			if errors.Is(errPress, errMenu) {
				continue
			}
			return next, errPress
		case chosen.change:
			if err = f.change(ctx, step); err != nil && !errors.Is(err, tui.ErrAborted) {
				return nil, err
			}
		case chosen.cancel:
			if err = f.Forms.Cancel(ctx, s.Id); err != nil {
				return nil, err
			}
			return f.Forms.Read(ctx, s.Id)
		default:
			return nil, f.left(step, tui.ErrAborted)
		}
	}
}

// questions shows the texts of a step and asks what has no answer yet.
func (f *Filler) questions(ctx context.Context, step *botforms.Step) error {
	for {
		parts, it := step.Next()
		for _, p := range parts {
			if err := f.part(ctx, step, p); err != nil {
				return err
			}
		}
		if it == nil {
			return nil
		}
		if err := f.ask(ctx, step, it); err != nil {
			return err
		}
	}
}

// choice is what the person chose once all is answered; to leave when zero.
type choice struct {
	button         *forms.Item
	change, cancel bool
}

func (f *Filler) menu(ctx context.Context, step *botforms.Step) (choice, error) {
	loc := f.Env.Locale
	var choices []choice
	var options []tui.Option[int]
	add := func(name string, c choice) {
		options = append(options, tui.Option[int]{Label: name, Value: len(choices)})
		choices = append(choices, c)
	}
	first := 0
	for _, b := range step.Buttons() {
		if b.Style == forms.StylePrimary {
			first = len(choices)
		}
		name := label(loc, &b)
		if b.Style == forms.StyleDanger {
			name = "⚠ " + name
		}
		if b.PeopleOnly {
			name += " " + loc.Get("(for people only)")
		}
		add(name, choice{button: &b})
	}
	if len(step.Inputs()) > 0 {
		add(loc.Get("Change an answer"), choice{change: true})
	}
	add(loc.Get("Cancel the form"), choice{cancel: true})
	add(loc.Get("Leave, and continue later"), choice{})
	n, err := tui.Choices[int]{Title: loc.Get("What next?"), Options: options}.One(ctx, f.Env, first)
	if err != nil {
		return choice{}, err
	}
	return choices[n], nil
}

// change asks again an answer the person picks.
func (f *Filler) change(ctx context.Context, step *botforms.Step) error {
	loc := f.Env.Locale
	inputs := step.Inputs()
	options := make([]tui.Option[int], len(inputs))
	for i := range inputs {
		text, err := f.shown(ctx, step, &inputs[i])
		if err != nil {
			return err
		}
		options[i] = tui.Option[int]{Label: label(loc, &inputs[i]) + ": " + text, Value: i}
	}
	n, err := tui.Choices[int]{Title: loc.Get("Which answer?"), Options: options}.One(ctx, f.Env, 0)
	if err != nil {
		return err
	}
	return f.ask(ctx, step, &inputs[n])
}

// press sends the answers with a button, and waits for the bot. errMenu goes
// back to the questions left, then the buttons.
func (f *Filler) press(
	ctx context.Context, step *botforms.Step, s *botforms.State, button *forms.Item,
) (*botforms.State, error) {
	loc := f.Env.Locale
	values, err := step.Check(button.ID)
	if err != nil {
		return nil, f.refused(step, err)
	}
	switch err = Agree(ctx, f.Env, f.Forms.St.Yes, button); {
	case errors.Is(err, tui.ErrAborted):
		return nil, errMenu
	case err != nil:
		return nil, err
	}
	text := botforms.Say(loc, button.Waiting)
	if text == "" {
		text = loc.Get("Waiting for %s…", conversation.Clean(s.Integration.Name))
	}
	next, err := f.send(ctx, step, s, button.ID, values, text)
	code, coded := errors.AsType[*exitcode.Error](err)
	switch {
	case err == nil:
		return next, nil
	case coded && code.ExitCode() == exitcode.Conflict:
		return f.conflict(ctx, step, s, err)
	case isLeft(err), coded && (code.ExitCode() == exitcode.NotFound || code.ExitCode() == exitcode.Unauthenticated):
		return nil, err
	case step.Unsent:
		return nil, f.refused(step, err)
	}
	return nil, err
}

// send sends the values, once, and waits for the bot.
func (f *Filler) send(
	ctx context.Context, step *botforms.Step, s *botforms.State, button string, values map[string]any, waiting string,
) (*botforms.State, error) {
	step.Unsent = true // What it starts with isn't sent either.
	// The work may still run once the person leaves: it hands over what it
	// got rather than sharing it.
	accepted, answered := make(chan struct{}, 1), make(chan *botforms.State, 1)
	err := tui.RunTask(ctx, f.Env, waiting, func(ctx context.Context, _ func(done, total int64)) error {
		next, err := f.Forms.Submit(ctx, s, button, values)
		if err != nil {
			return err
		}
		accepted <- struct{}{}
		if next, err = f.Forms.Wait(ctx, next, f.Wait); err != nil {
			return err
		}
		answered <- next
		return nil
	})
	select {
	case <-accepted:
		step.Unsent = false
	default:
	}
	switch {
	case errors.Is(err, tui.ErrAborted) && step.Unsent:
		return nil, leftError{f.Env.Locale.Errorf(
			"form left while it was being sent: use its button again to see whether it was")}
	case errors.Is(err, tui.ErrAborted):
		return nil, f.left(step, err)
	case err != nil:
		return nil, err
	}
	return <-answered, nil
}

// conflict is what to do of a form the server refused to take, err says why:
// what was typed is kept, to send it again unless the form is over.
func (f *Filler) conflict(
	ctx context.Context, step *botforms.Step, s *botforms.State, err error,
) (*botforms.State, error) {
	loc := f.Env.Locale
	if why, ok := errors.AsType[*conversation.RefusedError](err); ok {
		if why.Over {
			return nil, f.over(ctx, step, err)
		}
		return nil, errors.Join(errMenu, f.warn(loc.Get(
			"The bot doesn't answer right now, or was removed from the channel. The form is still open and your answers are kept.",
		)))
	}
	next, errRead := f.Forms.Read(ctx, s.Id)
	switch code, _ := errors.AsType[*exitcode.Error](errRead); {
	case code != nil && code.ExitCode() == exitcode.NotFound:
		return nil, f.over(ctx, step, botforms.Over(loc, errRead))
	case errRead != nil || !botforms.Moved(s, next):
		return nil, errors.Join(errMenu, f.warn(err.Error()))
	case next.Submission == s.Submission && next.State != botforms.StateWaiting:
		return nil, f.over(ctx, step, botforms.Over(loc, err)) // Ended, not sent.
	}
	return next, f.warn(loc.Get(
		"The form was already sent, maybe from somewhere else: this is where it is now.",
	))
}

// over is err, of a form that can no longer be sent. What the person typed is
// shown for them to copy, as bp writes it nowhere.
func (f *Filler) over(ctx context.Context, step *botforms.Step, err error) error {
	loc := f.Env.Locale
	var typed []string
	for _, it := range step.Inputs() {
		if text := f.whole(ctx, step, &it); text != "" {
			typed = append(typed, f.Env.Theme.Label().Render(label(loc, &it)+":")+" "+text)
		}
	}
	if len(typed) == 0 {
		return err
	}
	head := loc.Get("The form can no longer be sent. Here are your answers, to copy them: bp doesn't keep them.")
	if errPrint := f.warn(head); errPrint != nil {
		return errors.Join(err, errPrint)
	}
	if errPrint := f.Env.Print(strings.Join(typed, "\n")); errPrint != nil {
		return errors.Join(err, errPrint)
	}
	if f.Inside {
		back := []tui.Option[bool]{{Label: loc.Get("Go back"), Value: true}}
		// Leaving it goes back too.
		_, _ = tui.Pick(ctx, f.Env, loc.Get("Once you copied them:"), back)
	}
	return err
}

// whole is the answer to an input as it was typed: a long text keeps its lines, under
// the label. Empty without one.
func (f *Filler) whole(ctx context.Context, step *botforms.Step, it *forms.Item) string {
	v := step.Value(it)
	if v == nil {
		return ""
	}
	if text, ok := v.(string); ok && it.Type == forms.TypeMultiline {
		return "\n" + conversation.CleanLines(text)
	}
	text, err := f.shown(ctx, step, it)
	if err != nil {
		return conversation.Clean(strings.Join(ids(v), ", ")) // Their names can't be read.
	}
	return text
}

// refused says why nothing was sent, and has the answers to correct asked
// again.
func (f *Filler) refused(step *botforms.Step, err error) error {
	broken, ok := errors.AsType[*botforms.BrokenError](err)
	if !ok {
		return errors.Join(errMenu, f.warn(err.Error()))
	}
	known := map[string]bool{}
	for _, it := range step.Inputs() {
		rules := broken.Fields[it.ID]
		if len(rules) == 0 {
			continue
		}
		known[it.ID] = true
		step.Again(it.ID)
		if err = f.warn(label(f.Env.Locale, &it) + ": " + step.Explain(&it, rules[0])); err != nil {
			return err
		}
	}
	if len(known) == 0 {
		for _, line := range step.Wrong(broken) {
			if err = f.warn(line); err != nil {
				return err
			}
		}
	}
	return errMenu
}

// wait waits for the bot, and asks whether to go on when it takes long.
func (f *Filler) wait(ctx context.Context, s *botforms.State) (*botforms.State, error) {
	loc := f.Env.Locale
	for {
		answered := make(chan *botforms.State, 1)
		err := tui.RunTask(ctx, f.Env, loc.Get("Waiting for %s…", conversation.Clean(s.Integration.Name)),
			func(ctx context.Context, _ func(done, total int64)) error {
				next, err := f.Forms.Wait(ctx, s, f.Wait)
				if err == nil {
					answered <- next
				}
				return err
			})
		if err != nil {
			return nil, f.left(nil, err)
		}
		if s = <-answered; s.State != botforms.StateWaiting {
			return s, nil
		}
		again, err := tui.YesNo(ctx, f.Env, loc.Get("Keep waiting?"), loc.Get("The bot hasn't answered yet."), true)
		if err == nil && !again {
			err = tui.ErrAborted
		}
		if err != nil {
			return nil, f.left(nil, err)
		}
	}
}

// left is err, but says what becomes of the form when the person leaves it.
func (f *Filler) left(step *botforms.Step, err error) error {
	loc := f.Env.Locale
	switch {
	case !errors.Is(err, tui.ErrAborted):
		return err
	case step != nil && step.Unsent:
		return leftError{loc.Errorf(
			"form left: it stays open, and its button opens it again, but the answers not sent yet are lost")}
	}
	return leftError{loc.Errorf("form left: it stays open, and its button opens it again")}
}

// part shows a title, a text or an input that only shows.
func (f *Filler) part(ctx context.Context, step *botforms.Step, p botforms.Part) error {
	loc, theme := f.Env.Locale, f.Env.Theme
	if p.Group != nil {
		if title := botforms.Say(loc, p.Group.Title); title != "" {
			if err := f.Env.Print("\n" + theme.Heading().Render(title)); err != nil {
				return err
			}
		}
		return f.text(botforms.SayLines(loc, p.Group.Description))
	}
	if p.Item.Type != forms.TypeInfo {
		return f.answered(ctx, step, p.Item)
	}
	// An entity would write a character that Clean takes away.
	text := strings.ReplaceAll(botforms.SayLines(loc, p.Item.Text), "&#", "&amp;#")
	if name := callout(loc, p.Item.Callout); name != "" {
		text = "**" + name + "**\n\n" + text
	}
	rendered, err := f.Forms.St.Printer.RenderMarkdown(text)
	if err != nil {
		return err //nolint:wrapcheck // Says what it is about.
	}
	return f.Env.Print(strings.Trim(rendered, "\n"))
}

// answered shows an input with its answer.
func (f *Filler) answered(ctx context.Context, step *botforms.Step, it *forms.Item) error {
	text, err := f.shown(ctx, step, it)
	if err != nil {
		return err
	}
	return f.Env.Print(f.Env.Theme.Label().Render(label(f.Env.Locale, it)+":") + " " + text)
}

// shown is the answer to an input as the person reads it, on one line.
func (f *Filler) shown(ctx context.Context, step *botforms.Step, it *forms.Item) (string, error) {
	loc := f.Env.Locale
	v := step.Value(it)
	if on, ok := v.(bool); ok || it.Type == forms.TypeCheckbox || it.Type == forms.TypeSwitch {
		if on {
			return loc.Get("Yes"), nil
		}
		return loc.Get("No"), nil
	}
	if v == nil {
		return "-", nil
	}
	if it.Type != forms.TypeSelect && !it.Type.Picker() {
		return conversation.Clean(step.Typed(it, v)), nil
	}
	options, err := f.options(ctx, it)
	if err != nil {
		return "", err
	}
	var names []string
	for _, id := range ids(v) {
		names = append(names, nameOf(loc, options, id))
	}
	return strings.Join(names, ", "), nil
}

func (f *Filler) text(text string) error {
	if text == "" {
		return nil
	}
	return f.Env.Print(f.Env.Theme.Faint().Render(text))
}

func (f *Filler) warn(text string) error {
	return f.Env.Print(f.Env.Theme.Bad().Render("! ") + text)
}

func callout(loc i18n.Locale, c forms.Callout) string {
	switch c {
	case forms.CalloutInfo:
		return loc.Get("Information")
	case forms.CalloutTip:
		return loc.Get("Tip")
	case forms.CalloutWarning:
		return "⚠ " + loc.Get("Warning")
	case forms.CalloutDanger:
		return "⚠ " + loc.Get("Danger")
	case forms.CalloutSuccess:
		return "✓ " + loc.Get("Success")
	}
	return ""
}

func label(loc i18n.Locale, it *forms.Item) string {
	return botforms.Say(loc, it.Label)
}

func nameOf(loc i18n.Locale, options []tui.Option[string], id string) string {
	i := slices.IndexFunc(options, func(o tui.Option[string]) bool { return sameID(o.Value, id) })
	if i < 0 {
		return loc.Get("Unavailable")
	}
	return options[i].Label
}

// sameID compares the ids of two options, or of two items whatever their
// case.
func sameID(a, b string) bool {
	if a == b {
		return true
	}
	first, err := uuid.Parse(a)
	if err != nil {
		return false
	}
	second, err := uuid.Parse(b)
	return err == nil && first == second
}

// ids are the options or items a value chooses.
func ids(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []string:
		return v
	case []any:
		var list []string
		for _, one := range v {
			if id, ok := one.(string); ok {
				list = append(list, id)
			}
		}
		return list
	}
	return nil
}
