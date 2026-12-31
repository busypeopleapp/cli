package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"busypeople.tech/cli/internal/i18n"
)

// Option is a choice of Pick: its label, and the value it stands for.
type Option[T comparable] struct {
	Label string
	Value T
}

// FormField is one field of Form: a line of text, a longer text, or a
// choice among options.
type FormField struct {
	// Title names the field: "Name", "Description (optional)".
	Title string
	// Description says more under the title: what the answer changes.
	Description string
	// Placeholder shows in a line of text while it is empty.
	Placeholder string
	// Value holds the answer; the field starts with its value.
	Value *string
	// Required refuses an empty answer.
	Required bool
	// Long asks for text of several lines (Markdown).
	Long bool
	// Lines asks for a list, one item a line: Enter starts a line, Tab goes
	// to the next field.
	Lines bool
	// Check, when not nil, refuses a wrong answer with its error, shown
	// under the field.
	Check func(string) error
	// Path asks for a file of this computer: the names that match show
	// under the form (make it the last field), Tab completes then goes
	// from one to the next, and only a file that is there is taken. A leading ~ is the home folder, replaced in Value.
	Path bool
	// Options, when set, make the field a choice among them.
	Options []Option[string]
}

// enterKey is the name Bubble Tea gives to Enter.
const enterKey = "enter"

// maxMatches is how many names show under a path field.
const maxMatches = 8

// Form asks for several values at once, one field under the other: the
// form of a command run without the arguments it needs.
func Form(ctx context.Context, env Env, fields []FormField) error {
	built := make([]huh.Field, 0, len(fields))
	paths := map[huh.Field]*pathMatches{}
	var lines []huh.Field
	for _, f := range fields {
		field := buildField(env, f)
		if f.Path {
			paths[field] = &pathMatches{}
		}
		if f.Lines {
			lines = append(lines, field)
		}
		built = append(built, field)
	}
	if err := runFields(ctx, env, paths, lines, built...); err != nil {
		return err
	}
	for _, f := range fields {
		if f.Path {
			*f.Value = ExpandHome(strings.TrimSpace(*f.Value))
		}
	}
	return nil
}

// Confirm asks a yes or no question; def is the answer Enter gives.
func Confirm(ctx context.Context, env Env, title string, def bool) (bool, error) {
	return YesNo(ctx, env, title, "", def)
}

// YesNo is Confirm with a description under the question.
func YesNo(ctx context.Context, env Env, title, description string, def bool) (bool, error) {
	answer := def
	field := huh.NewConfirm().Title(title).Description(description).Value(&answer).
		Affirmative(env.Locale.Get("Yes")).Negative(env.Locale.Get("No"))
	if err := runForm(ctx, env, field); err != nil {
		return false, err
	}
	return answer, nil
}

// Input asks for one line of text; validate, when not nil, refuses a
// wrong answer with its error, shown under the field.
func Input(ctx context.Context, env Env, title, placeholder string, validate func(string) error) (string, error) {
	var answer string
	field := huh.NewInput().Title(title).Placeholder(placeholder).Value(&answer)
	if validate != nil {
		field = field.Validate(validate)
	}
	if err := runForm(ctx, env, field); err != nil {
		return "", err
	}
	return answer, nil
}

// Password asks for a secret, without showing it.
func Password(ctx context.Context, env Env, title string) (string, error) {
	var answer string
	field := huh.NewInput().Title(title).EchoMode(huh.EchoModePassword).Value(&answer)
	if err := runForm(ctx, env, field); err != nil {
		return "", err
	}
	return answer, nil
}

// Pick asks to choose one of options, filtered as the user types after /;
// it is the picker of a missing argument.
func Pick[T comparable](ctx context.Context, env Env, title string, options []Option[T]) (T, error) {
	var none T
	return Choices[T]{Title: title, Options: options}.One(ctx, env, none)
}

// PickMany asks to choose some of options, those in selected checked at
// first; space toggles one, enter confirms.
func PickMany[T comparable](
	ctx context.Context,
	env Env,
	title string,
	options []Option[T],
	selected []T,
) ([]T, error) {
	return Choices[T]{Title: title, Options: options}.Many(ctx, env, selected)
}

// Choices is a question answered by one or some of its options.
type Choices[T comparable] struct {
	Title string
	// Description says more under the title.
	Description string
	Options     []Option[T]
	// Search starts by filtering the options as the user types.
	Search bool
}

// One asks for one option; the cursor starts on current when it is one of
// them.
func (c Choices[T]) One(ctx context.Context, env Env, current T) (T, error) {
	answer := current
	if len(c.Options) == 0 {
		return answer, errNoOptions
	}
	// The value comes after the options: it puts the cursor on its own.
	field := huh.NewSelect[T]().Title(c.Title).Description(c.Description).Options(c.options(nil)...).
		Value(&answer).Height(c.height(env))
	if c.Search {
		field = field.Filtering(true)
	}
	err := runForm(ctx, env, field)
	return answer, err
}

// Many asks for some of the options, those of current checked at first.
func (c Choices[T]) Many(ctx context.Context, env Env, current []T) ([]T, error) {
	if len(c.Options) == 0 {
		return nil, errNoOptions
	}
	var answer []T
	field := huh.NewMultiSelect[T]().Title(c.Title).Description(c.Description).Options(c.options(current)...).
		Value(&answer).Height(c.height(env))
	if c.Search {
		field = field.Filtering(true)
	}
	if err := runForm(ctx, env, field); err != nil {
		return nil, err
	}
	return answer, nil
}

// errNoOptions is a question without an answer to pick.
var errNoOptions = errors.New("nothing to pick from")

func (c Choices[T]) options(selected []T) []huh.Option[T] {
	choices := make([]huh.Option[T], len(c.Options))
	for i, o := range c.Options {
		choices[i] = huh.NewOption(o.Label, o.Value).Selected(slices.Contains(selected, o.Value))
	}
	return choices
}

// height is the rows of the question: all its options when they fit.
func (c Choices[T]) height(env Env) int {
	height := len(c.Options) + 2
	if c.Description != "" {
		height += lipgloss.Height(lipgloss.NewStyle().Width(max(env.Width-2, 20)).Render(c.Description))
	}
	if env.Height > 0 {
		height = min(height, max(env.Height-4, 5))
	}
	return height
}

// buildField is the Huh field of f.
func buildField(env Env, f FormField) huh.Field {
	validate := func(s string) error {
		empty := strings.TrimSpace(s) == ""
		switch {
		case empty && f.Required:
			return env.Locale.Errorf("required")
		case f.Path && !empty:
			return checkFile(env.Locale, s)
		case f.Check != nil:
			return f.Check(s)
		default:
			return nil
		}
	}
	switch {
	case len(f.Options) > 0:
		choices := make([]huh.Option[string], len(f.Options))
		for i, o := range f.Options {
			choices[i] = huh.NewOption(o.Label, o.Value)
		}
		return huh.NewSelect[string]().Title(f.Title).Description(f.Description).Options(choices...).Value(f.Value)
	case f.Long || f.Lines:
		return huh.NewText().Title(f.Title).Description(f.Description).Value(f.Value).Lines(5).Validate(validate)
	default:
		return huh.NewInput().Title(f.Title).Description(f.Description).Placeholder(f.Placeholder).Value(f.Value).
			Validate(validate)
	}
}

// runForm runs a form of fields. Esc leaves it, as ctrl+c does, unless a
// select is filtering, where it clears the filter; the help line, drawn
// by formModel and not by Huh, says so.
func runForm(ctx context.Context, env Env, fields ...huh.Field) error {
	return runFields(ctx, env, nil, nil, fields...)
}

// runFields is runForm with the matches of the fields that ask for a path,
// and the fields where Enter starts a line.
func runFields(
	ctx context.Context,
	env Env,
	paths map[huh.Field]*pathMatches,
	lines []huh.Field,
	fields ...huh.Field,
) error {
	form := huh.NewForm(huh.NewGroup(fields...)).
		WithTheme(huh.ThemeFunc(func(bool) *huh.Styles { return formStyles(env.Theme) })).
		WithKeyMap(formKeys(env.Locale)).
		WithShowHelp(false)
	for _, field := range lines {
		keys := formKeys(env.Locale)
		keys.Text.NewLine.SetKeys("enter")
		keys.Text.NewLine.SetHelp("enter", keys.Text.NewLine.Help().Desc)
		keys.Text.Next.SetKeys("tab")
		keys.Text.Next.SetHelp("tab", keys.Text.Next.Help().Desc)
		keys.Text.Submit.SetKeys("tab")
		keys.Text.Submit.SetHelp("tab", keys.Text.Submit.Help().Desc)
		field.WithKeyMap(keys)
	}
	form.UpdateFieldPositions() // Which keys each field has depends on it.
	form.SubmitCmd, form.CancelCmd = tea.Quit, tea.Quit
	m := &formModel{
		form: form,
		quit: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", env.Locale.Get("quit"))),
		help: help.New(),

		env:   env,
		paths: paths,
		lines: lines,
		tab:   key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab/↑/↓", env.Locale.Get("complete"))),
	}
	m.help.Styles.ShortKey = env.Theme.Heading()
	m.help.Styles.ShortDesc = env.Theme.Faint()
	m.help.Styles.ShortSeparator = env.Theme.Faint()
	_, err := env.Run(ctx, m)
	if errors.Is(err, ErrAborted) || errors.Is(err, context.Canceled) || m.aborted ||
		form.State == huh.StateAborted {
		return ErrAborted
	}
	if err != nil {
		return fmt.Errorf("failed to ask: %w", err)
	}
	return nil
}

// formModel runs a Huh form: esc leaves it unless a select is filtering,
// and its help line ends with that key. On a field that asks for a path,
// the names that match show under the form and Tab completes.
//
// Huh moves to another field with a message of its own, after the one of the
// key that asks for it: keys typed fast or pasted would reach the field the
// form leaves. They are held until it is on the next one.
type formModel struct {
	form    *huh.Form
	quit    key.Binding
	help    help.Model
	aborted bool

	env   Env
	paths map[huh.Field]*pathMatches
	lines []huh.Field
	tab   key.Binding

	// move numbers the moves asked for; moving is true during one, and held
	// is what was typed since.
	move   int
	moving bool
	held   []tea.Msg
}

// movedMsg says that all that the move of this number started is done.
type movedMsg int

// Init starts the form.
func (m *formModel) Init() tea.Cmd {
	return m.form.Init()
}

// Update leaves on esc, and hands the rest to the form.
func (m *formModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
		if m.moving {
			m.held = append(m.held, msg)
			return m, nil
		}
	case movedMsg:
		if int(msg) != m.move {
			return m, nil
		}
		return m, m.release()
	}
	if k, ok := msg.(tea.KeyPressMsg); ok && key.Matches(k, m.quit) && !filtering(m.form) {
		m.aborted = true
		return m, tea.Quit
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.help.SetWidth(size.Width)
	}
	path := m.path()
	if k, ok := msg.(tea.KeyPressMsg); ok && path != nil && m.completePath(path, k) {
		return m, nil
	}
	from := m.form.GetFocusedField()
	_, cmd := m.form.Update(msg)
	if path = m.path(); path != nil {
		typed, _ := m.form.GetFocusedField().GetValue().(string)
		path.update(typed)
	}
	switch {
	case m.form.GetFocusedField() != from:
		return m, tea.Batch(cmd, m.release())
	case m.moves(msg, from):
		return m, m.hold(cmd)
	default:
		return m, cmd
	}
}

// View draws the form, then the help line; nothing once it is done.
func (m *formModel) View() tea.View {
	if m.aborted || m.form.State != huh.StateNormal {
		return tea.NewView("")
	}
	keys := append(m.form.KeyBinds(), m.quit)
	matches := ""
	if path := m.path(); path != nil {
		keys = append([]key.Binding{m.tab}, keys...)
		matches = m.matches(path)
	}
	return tea.NewView(m.form.View() + "\n" + matches + m.help.ShortHelpView(keys))
}

// moves tells whether msg may make the form leave field: a key that asks for
// it, or Huh's own message, which ends the form on the last field.
func (m *formModel) moves(msg tea.Msg, field huh.Field) bool {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return msg == huh.NextField() || msg == huh.PrevField()
	}
	switch k.String() {
	case "tab", "shift+tab":
		return true
	case enterKey:
		return !slices.Contains(m.lines, field)
	default:
		return false
	}
}

// hold keeps what is typed from now on, until cmd is done or the form is on
// another field.
func (m *formModel) hold(cmd tea.Cmd) tea.Cmd {
	m.move++
	m.moving = true
	move := movedMsg(m.move)
	return tea.Sequence(cmd, func() tea.Msg { return move })
}

// release hands what was held to the form, up to the next move.
func (m *formModel) release() tea.Cmd {
	held := m.held
	m.moving, m.held = false, nil
	cmds := make([]tea.Cmd, 0, len(held))
	for _, msg := range held {
		_, cmd := m.Update(msg)
		cmds = append(cmds, cmd)
	}
	return tea.Batch(cmds...)
}

// path is the matches of the field the form is on; nil when it doesn't ask
// for a path.
func (m *formModel) path() *pathMatches {
	return m.paths[m.form.GetFocusedField()]
}

// completePath does what k does to the matches of the path typed: Tab and
// Shift+Tab complete it, the arrows go through them, Enter and the separator go into the folder
// selected. It tells whether k did.
func (m *formModel) completePath(path *pathMatches, k tea.KeyPressMsg) bool {
	var value string
	var ok bool
	switch k.String() {
	case "tab":
		value, ok = path.step(1)
	case "shift+tab":
		value, ok = path.step(-1)
	case "down":
		value, ok = path.cycle(1)
	case "up":
		value, ok = path.cycle(-1)
	case enterKey, separator:
		return path.enter()
	default:
		return false
	}
	if !ok {
		return false
	}
	// The field only takes keys: clear it, then paste the path. Through the
	// form, which draws its fields again when it is updated only.
	m.form.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	m.form.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m.form.Update(tea.PasteMsg{Content: value})
	return true
}

// matches are the lines of the names that match, those around the one
// selected, and how many more there are.
func (m *formModel) matches(path *pathMatches) string {
	var b strings.Builder
	first, last := path.window(maxMatches)
	for i := first; i < last; i++ {
		style := m.env.Theme.Faint()
		mark := "  "
		if path.cycling && i == path.selected {
			style, mark = m.env.Theme.Heading(), "> "
		}
		b.WriteString(style.Render(mark + ansi.Truncate(cleanName(path.names[i]), max(m.env.Width-4, 20), "…")))
		b.WriteString("\n")
	}
	if more := len(path.names) - (last - first); more > 0 {
		b.WriteString("  ")
		b.WriteString(m.env.Theme.Faint().Render(m.env.Locale.GetN("… and %d more", "… and %d more", more, more)))
		b.WriteString("\n")
	}
	return b.String()
}

// cleanName is name without its control characters, which would act on the
// terminal.
func cleanName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, name)
}

// filtering tells whether the field form is on is a select filtering its
// options, where esc clears the filter.
func filtering(form *huh.Form) bool {
	f, ok := form.GetFocusedField().(interface{ GetFiltering() bool })
	return ok && f.GetFiltering()
}

// formStyles are Huh's base styles in the theme's colors.
func formStyles(theme Theme) *huh.Styles {
	s := huh.ThemeBase(theme.Dark)
	s.Focused.Base = s.Focused.Base.BorderForeground(theme.Accent)
	s.Focused.Card = s.Focused.Base
	s.Focused.Title = s.Focused.Title.Foreground(theme.Accent).Bold(true)
	s.Focused.Description = s.Focused.Description.Foreground(theme.Muted)
	s.Focused.ErrorIndicator = s.Focused.ErrorIndicator.Foreground(theme.Danger)
	s.Focused.ErrorMessage = s.Focused.ErrorMessage.Foreground(theme.Danger)
	s.Focused.SelectSelector = s.Focused.SelectSelector.Foreground(theme.Accent)
	s.Focused.SelectedOption = s.Focused.SelectedOption.Foreground(theme.Accent)
	s.Focused.FocusedButton = s.Focused.FocusedButton.
		Foreground(lipgloss.Color("#FFFFFF")).Background(theme.Accent)
	s.Focused.BlurredButton = s.Focused.BlurredButton.Foreground(theme.Muted).Background(lipgloss.NoColor{})
	s.Focused.TextInput.Prompt = s.Focused.TextInput.Prompt.Foreground(theme.Accent)
	s.Focused.TextInput.Placeholder = s.Focused.TextInput.Placeholder.Foreground(theme.Muted)
	s.Help.ShortKey = theme.Heading()
	s.Help.ShortDesc = theme.Faint()
	s.Help.ShortSeparator = theme.Faint()
	s.Blurred = s.Focused
	s.Blurred.Base = s.Focused.Base.BorderStyle(lipgloss.HiddenBorder())
	s.Blurred.Card = s.Blurred.Base
	s.Group.Title = s.Focused.Title
	s.Group.Description = s.Focused.Description
	return s
}

// formKeys are Huh's keys, their help translated for the fields bp uses.
func formKeys(loc i18n.Locale) *huh.KeyMap {
	km := huh.NewDefaultKeyMap()
	setHelp := func(b *key.Binding, desc string) {
		b.SetHelp(b.Help().Key, desc)
	}
	setHelp(&km.Input.Submit, loc.Get("submit"))
	setHelp(&km.Input.Next, loc.Get("next"))
	setHelp(&km.Input.Prev, loc.Get("back"))
	setHelp(&km.Input.AcceptSuggestion, loc.Get("complete"))
	setHelp(&km.Text.Submit, loc.Get("submit"))
	setHelp(&km.Text.Next, loc.Get("next"))
	setHelp(&km.Text.Prev, loc.Get("back"))
	setHelp(&km.Text.NewLine, loc.Get("new line"))
	setHelp(&km.Text.Editor, loc.Get("open the editor"))
	setHelp(&km.Select.Submit, loc.Get("submit"))
	setHelp(&km.Select.Next, loc.Get("confirm"))
	setHelp(&km.Select.Prev, loc.Get("back"))
	setHelp(&km.Select.Up, loc.Get("up"))
	setHelp(&km.Select.Down, loc.Get("down"))
	setHelp(&km.Select.Filter, loc.Get("filter"))
	setHelp(&km.Select.SetFilter, loc.Get("set filter"))
	setHelp(&km.Select.ClearFilter, loc.Get("clear filter"))
	setHelp(&km.Select.HalfPageUp, loc.Get("½ page up"))
	setHelp(&km.Select.HalfPageDown, loc.Get("½ page down"))
	setHelp(&km.Select.GotoTop, loc.Get("go to start"))
	setHelp(&km.Select.GotoBottom, loc.Get("go to end"))
	setHelp(&km.Confirm.Submit, loc.Get("submit"))
	setHelp(&km.Confirm.Next, loc.Get("next"))
	setHelp(&km.Confirm.Prev, loc.Get("back"))
	setHelp(&km.Confirm.Toggle, loc.Get("toggle"))
	setHelp(&km.Confirm.Accept, loc.Get("Yes"))
	setHelp(&km.Confirm.Reject, loc.Get("No"))
	return km
}
