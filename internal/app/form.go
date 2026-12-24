package app

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/tui"
)

// Field is a field of the form of a command run without arguments: the
// next positional argument, or the value of a flag.
type Field struct {
	// Title names it: "Name", "Description (optional)".
	Title string
	// Flag is the flag it sets; empty for the next positional argument.
	// A flag already given is not asked.
	Flag string
	// Required refuses an empty answer; an optional one left empty sets
	// nothing.
	Required bool
	// Long asks for text of several lines.
	Long bool
	// Lines asks for a list, one item a line: Enter starts a line, Tab goes
	// to the next field.
	Lines bool
	// Check, when not nil, refuses a wrong answer with its error.
	Check func(string) error
	// Path asks for a file of this computer, completed with Tab. The
	// fields after it are asked next, so that its matches show under it.
	Path bool
	// Choices make it a choice among them.
	Choices []tui.Option[string]
	// Complete makes it a choice among the values the argument or flag
	// completes with, when there are some; a line of text otherwise.
	Complete complete.Func
	// None names the empty choice of an optional field with Complete:
	// "(none)" by default.
	None string
	// NewPage asks it, and the fields after it, once the fields before
	// it are answered and set: for choices that depend on them (the
	// statuses of the project chosen).
	NewPage bool
	// Skip, when it says so, leaves the field out (a project already
	// known).
	Skip func(cmd *cli.Command) bool
}

// Args returns the positional arguments of cmd. When it got none and
// views may open (interactive mode), they come from a form of fields,
// which also sets the flags of the flag fields answered. Otherwise they
// are cmd's own, and the command reports what is missing: plain and JSON
// modes never ask.
func (st *State) Args(ctx context.Context, cmd *cli.Command, fields ...Field) ([]string, error) {
	if cmd.Args().Len() > 0 || len(fields) == 0 {
		return cmd.Args().Slice(), nil
	}
	env, ok := st.Printer.Views()
	if !ok {
		return cmd.Args().Slice(), nil
	}
	var args []string
	for len(fields) > 0 {
		end := 1
		for end < len(fields) && !fields[end].NewPage && !fields[end-1].Path {
			end++
		}
		page, err := st.askPage(ctx, env, cmd, fields[:end])
		if err != nil {
			return nil, err
		}
		args = append(args, page...)
		fields = fields[end:]
	}
	return args, nil
}

// askPage asks for fields in one form, sets the flags answered, and
// returns the arguments.
func (st *State) askPage(ctx context.Context, env tui.Env, cmd *cli.Command, fields []Field) ([]string, error) {
	answers := make([]string, len(fields))
	asked := make([]tui.FormField, 0, len(fields))
	for i, f := range fields {
		if (f.Flag != "" && cmd.IsSet(f.Flag)) || (f.Skip != nil && f.Skip(cmd)) {
			continue
		}
		field := tui.FormField{
			Title: f.Title, Value: &answers[i], Required: f.Required, Long: f.Long, Path: f.Path, Options: f.Choices,
			Lines: f.Lines, Check: f.Check,
		}
		if f.Complete != nil && field.Options == nil {
			field.Options = st.choices(ctx, cmd, f)
		}
		asked = append(asked, field)
	}
	if len(asked) > 0 {
		if err := tui.Form(ctx, env, asked); err != nil {
			return nil, err
		}
	}
	var args []string
	for i, f := range fields {
		answer := answers[i]
		switch {
		case f.Flag == "":
			args = append(args, strings.TrimSpace(answer))
		case answer != "":
			if err := cmd.Set(f.Flag, answer); err != nil {
				return nil, UsageError{Err: st.Locale.Errorf("--%s: %v", f.Flag, err)}
			}
		}
	}
	return args, nil
}

// choices are the values a field completes with, after an empty choice
// for an optional field; none when it completes with nothing.
func (st *State) choices(ctx context.Context, cmd *cli.Command, f Field) []tui.Option[string] {
	values, err := f.Complete(ctx, cmd)
	if err != nil || len(values) == 0 {
		return nil
	}
	var options []tui.Option[string]
	if !f.Required {
		label := f.None
		if label == "" {
			label = st.Locale.Get("(none)")
		}
		options = append(options, tui.Option[string]{Label: label, Value: ""})
	}
	for _, v := range values {
		label := v.Value
		switch _, errID := uuid.Parse(v.Value); {
		case v.Description == "":
		case errID == nil:
			label = v.Description
		default:
			label = v.Description + " (" + v.Value + ")"
		}
		options = append(options, tui.Option[string]{Label: label, Value: v.Value})
	}
	return options
}
