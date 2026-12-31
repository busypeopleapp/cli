package formview

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/integration/forms"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/botforms"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
)

// FlagWait is --wait, of the commands that make a bot answer.
const FlagWait = "wait"

// WaitFlag is --wait.
func WaitFlag(st *app.State) cli.Flag {
	return &cli.DurationFlag{
		Name: FlagWait, Value: botforms.DefaultWait,
		Usage: st.Locale.Get("waits for the bot to answer a form, for at most this `duration`; 0 doesn't wait"),
	}
}

// WaitAndPrint waits for the bot, for as long as limit, then prints the
// form.
func WaitAndPrint(ctx context.Context, c botforms.Client, s *botforms.State, limit time.Duration) error {
	s, err := c.Wait(ctx, s, limit)
	if err != nil {
		return err //nolint:wrapcheck // Says what it is about.
	}
	return Print(ctx, c, s)
}

// Print prints a form as it is, asking nothing: in the JSON modes as the
// API gives it. A form this bp doesn't know is an error, nothing of it
// shown.
func Print(ctx context.Context, c botforms.Client, s *botforms.State) error {
	loc := c.St.Locale
	fields := []output.Field{
		{Label: loc.Get("Form"), Value: s.Id.String()},
		{Label: loc.Get("State"), Value: s.State},
		{Label: loc.Get("Bot"), Value: conversation.Clean(s.Integration.Name)},
		{Label: loc.Get("Submission"), Value: strconv.Itoa(int(s.Submission))},
	}
	add := func(label, value string) {
		if value != "" {
			fields = append(fields, output.Field{Label: label, Value: value})
		}
	}
	add(loc.Get("Message"), botforms.Say(loc, s.Message))
	if s.Failure != nil {
		add(loc.Get("Failure"), conversation.Clean(*s.Failure))
	}
	if a, ok := conversation.Opens(s.Open); ok {
		link, err := conversation.Client{St: c.St, WS: c.WS, R: c.R}.Use(ctx, nil, a)
		if err != nil {
			return err //nolint:wrapcheck // Says what it is about.
		}
		add(loc.Get("Opens"), link.URL)
	}
	add(loc.Get("Kept until"), conversation.Moment(loc, s.ExpiresAt))
	if s.Form != nil {
		asked, err := inputs(loc, s)
		if err != nil {
			return err
		}
		fields = append(fields, asked...)
	}
	return c.St.Printer.Object(s, fields) //nolint:wrapcheck // Says what it is about.
}

// Refuse prints, in the JSON modes, the rules values break, by input:
// {"fields": {"day": ["required"]}}. The error says them in words, without
// the values.
func Refuse(c botforms.Client, step *botforms.Step, broken *botforms.BrokenError) error {
	if mode := c.St.Printer.Mode(); mode == output.JSON || mode == output.JSONL {
		raw := map[string]any{"fields": broken.Fields}
		if err := c.St.Printer.Object(raw, nil); err != nil {
			return err //nolint:wrapcheck // Says what it is about.
		}
	}
	return c.St.Locale.Errorf("nothing was sent, the values are wrong:\n%s", strings.Join(step.Wrong(broken), "\n"))
}

// inputs are the texts, the inputs and the buttons of a form, those hidden
// too.
func inputs(loc i18n.Locale, s *botforms.State) ([]output.Field, error) {
	step, err := botforms.NewStep(loc, s)
	if err != nil {
		return nil, err //nolint:wrapcheck // Says to update bp.
	}
	form := step.Form()
	fields := []output.Field{{Label: loc.Get("Title"), Value: botforms.Say(loc, form.Title)}}
	if text := botforms.Say(loc, form.Description); text != "" {
		fields = append(fields, output.Field{Label: loc.Get("Description"), Value: text})
	}
	fields = append(fields, output.Field{Label: loc.Get("Time zone"), Value: step.Zone()})
	for _, g := range form.Groups {
		for _, it := range g.Items {
			if it.VisibleIf == nil {
				it.VisibleIf = g.VisibleIf
			}
			switch it.Type { //nolint:exhaustive // The others are inputs and buttons.
			case forms.TypeCancel:
			case forms.TypeInfo:
				fields = append(fields, output.Field{Label: loc.Get("Text"), Value: botforms.Say(loc, it.Text)})
			default:
				fields = append(
					fields,
					output.Field{Label: conversation.Clean(it.ID), Value: describe(loc, s, step, &it)},
				)
			}
		}
	}
	return fields, nil
}

// describe says what an input or a button is, and its value, on one line.
func describe(loc i18n.Locale, s *botforms.State, step *botforms.Step, it *forms.Item) string {
	about := []string{string(it.Type)}
	add := func(on bool, text string) {
		if on {
			about = append(about, text)
		}
	}
	add(it.Required, loc.Get("required"))
	add(it.Multiple, loc.Get("several"))
	add(it.Readonly, loc.Get("read-only"))
	add(it.PeopleOnly, loc.Get("for people only"))
	add(it.Validate != nil && !*it.Validate, loc.Get("sends without checking"))
	if it.VisibleIf != nil {
		add(true, loc.Get("depends on %s", conversation.Clean(it.VisibleIf.Input)))
	}
	parts := []string{label(loc, it) + " (" + strings.Join(about, ", ") + ")"}
	if text := botforms.Say(loc, it.Help); text != "" {
		parts = append(parts, text)
	}
	if text := botforms.Say(loc, it.Confirm); text != "" {
		parts = append(parts, loc.Get("asks: %s", text))
	}
	if len(it.Options) > 0 {
		options := make([]string, len(it.Options))
		for i, o := range it.Options {
			options[i] = conversation.Clean(o.ID) + " = " + botforms.Say(loc, o.Label)
		}
		parts = append(parts, loc.Get("one of: %s", strings.Join(options, ", ")))
	}
	if v := step.Value(it); v != nil {
		if raw, err := json.Marshal(v); err == nil {
			parts = append(parts, loc.Get("value: %s", conversation.Clean(string(raw))))
		}
	}
	if wrong, ok := s.Errors[it.ID]; ok {
		parts = append(parts, loc.Get("error: %s", botforms.Say(loc, wrong.Text)))
	}
	return strings.Join(parts, " · ")
}
