// Package output prints the results of the commands in one of four modes:
// interactive (styled, may page), plain text, JSON and JSON Lines.
package output

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/itchyny/gojq"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/tui"
)

// Mode is how results are printed.
type Mode int

// The output modes.
const (
	// Interactive styles the output and may open Bubble Tea views; only
	// when stdin and stdout are terminals.
	Interactive Mode = iota
	// Plain prints tab-separated columns and key: value lines, no prompt.
	Plain
	// JSON prints one JSON document.
	JSON
	// JSONL prints one JSON value per line, as soon as it arrives.
	JSONL
)

// The values of the output preference (config key output).
const (
	// PreferInteractive is the default: interactive on a terminal.
	PreferInteractive = "interactive"
	// PreferPlain is plain text even on a terminal, like -n.
	PreferPlain = "plain"
	// PreferJSON is JSON, like --json.
	PreferJSON = "json"
	// PreferJSONL is JSON Lines, like --jsonl.
	PreferJSONL = "jsonl"
)

// ErrInvalidPreference is an output preference that is not one of the
// Prefer* values.
var ErrInvalidPreference = errors.New("invalid output preference")

// Options are the global flags and environment that choose the mode, and
// what the interactive mode needs to know about the terminal.
type Options struct {
	JSON           bool
	JSONL          bool
	JQ             string
	NonInteractive bool
	Quiet          bool
	NoColor        bool
	// Preference is the output preference of config.toml (Prefer*); the
	// flags win over it.
	Preference string
	// Terminal is true when stdin and stdout are both terminals.
	Terminal bool
	// ErrTerminal is true when stderr is a terminal: progress shows there.
	ErrTerminal bool
	// Getenv reads BP_NON_INTERACTIVE, CI, NO_COLOR and the terminal's
	// variables (TERM, COLORTERM...).
	Getenv func(string) string
	// Stderr receives messages and progress; io.Discard when nil.
	Stderr io.Writer
	// Dark tells whether the terminal's background is dark; called once,
	// only when something is styled. Dark when nil.
	Dark func() bool
	// Size returns the terminal's width and height in cells; ok is false
	// when it is unknown.
	Size func() (width, height int, ok bool)
	// Pager is the command that pages long text, like "less -R"; bp's own
	// pager when empty, no paging when it is "cat".
	Pager string
	// Profile forces the color profile of the interactive mode; detected
	// from the output and the environment when Unknown.
	Profile colorprofile.Profile
	// Stdin is where the interactive views read keys.
	Stdin io.Reader
	// Locale translates the help lines of the interactive views; without
	// it, lists and text are printed, never opened in a view.
	Locale i18n.Locale
	// Images tells how the terminal draws pictures; called once, the first
	// time Markdown holds one. Pictures are shown as text when nil.
	Images func() (images.Support, error)
	// NoImages shows pictures as text (--no-images).
	NoImages bool
	// Reader shows long Markdown full screen (see Glow): the pages views
	// open (OpenMarkdown), and Markdown taller than the terminal in place
	// of the pager. Pictures the terminal draws in another way than the
	// kitty protocol are printed by bp instead. bp's own pager, or the
	// Pager command, when nil.
	Reader Reader
}

// Field is one labeled value of an object, in the plain and interactive
// modes.
type Field = tui.Field

// Printer prints results in its mode.
type Printer struct {
	mode        Mode
	out         io.Writer
	errOut      io.Writer
	jq          *gojq.Code
	quiet       bool
	noColor     bool
	errTerminal bool
	getenv      func(string) string
	dark        func() bool
	size        func() (int, int, bool)
	pager       string
	profile     colorprofile.Profile
	stdin       io.Reader
	locale      i18n.Locale
	themeOnce   sync.Once
	theme       tui.Theme
	images      func() (images.Support, error)
	imagesOnce  sync.Once
	support     *images.Support
	reader      Reader
	// rewrite turns the rich Markdown of BusyPeople into Markdown the
	// terminal shows (see Rewrite).
	rewrite func(ctx context.Context, markdown string) string
	// breaks keeps the line breaks of Markdown (see KeepBreaks).
	breaks bool
	// inside is that a full-screen view takes the screen back (see Inside).
	inside bool
}

// ResolveMode returns the mode the options ask for: --jq and --json give
// JSON, --jsonl JSON Lines; --non-interactive, BP_NON_INTERACTIVE, CI and
// no terminal give plain text; then the output preference; interactive
// otherwise.
func ResolveMode(opts Options) Mode {
	switch {
	case opts.JSONL:
		return JSONL
	case opts.JSON || opts.JQ != "":
		return JSON
	case opts.NonInteractive || isSet(opts.Getenv, "BP_NON_INTERACTIVE") || isSet(opts.Getenv, "CI"):
		return Plain
	}
	switch opts.Preference {
	case PreferJSON:
		return JSON
	case PreferJSONL:
		return JSONL
	case PreferPlain:
		return Plain
	}
	if !opts.Terminal {
		return Plain
	}
	return Interactive
}

// New returns a printer writing to out in the mode the options ask for.
// An invalid --jq expression or output preference is an error.
func New(out io.Writer, opts Options) (*Printer, error) {
	switch opts.Preference {
	case "", PreferInteractive, PreferPlain, PreferJSON, PreferJSONL:
	default:
		return nil, fmt.Errorf("%w %q: interactive, plain, json or jsonl", ErrInvalidPreference, opts.Preference)
	}
	p := &Printer{
		mode:        ResolveMode(opts),
		out:         out,
		errOut:      opts.Stderr,
		quiet:       opts.Quiet,
		noColor:     opts.NoColor || isSet(opts.Getenv, "NO_COLOR"),
		errTerminal: opts.ErrTerminal,
		getenv:      opts.Getenv,
		dark:        opts.Dark,
		size:        opts.Size,
		pager:       opts.Pager,
		profile:     opts.Profile,
		stdin:       opts.Stdin,
		locale:      opts.Locale,
		reader:      opts.Reader,
	}
	if !opts.NoImages {
		p.images = opts.Images
	}
	if p.errOut == nil {
		p.errOut = io.Discard
	}
	if p.getenv == nil {
		p.getenv = func(string) string { return "" }
	}
	if opts.JQ != "" {
		query, err := gojq.Parse(opts.JQ)
		if err != nil {
			return nil, fmt.Errorf("invalid --jq expression: %w", err)
		}
		if p.jq, err = gojq.Compile(query); err != nil {
			return nil, fmt.Errorf("invalid --jq expression: %w", err)
		}
	}
	return p, nil
}

// Mode returns the printer's mode.
func (p *Printer) Mode() Mode {
	return p.mode
}

// Theme returns the theme of the interactive mode, the terminal's
// background asked once.
func (p *Printer) Theme() tui.Theme {
	p.themeOnce.Do(func() {
		dark := true
		if p.dark != nil {
			dark = p.dark()
		}
		p.theme = tui.NewTheme(dark)
	})
	return p.theme
}

// Size returns the terminal's width and height in cells; ok is false when
// it is unknown or the mode is not interactive.
func (p *Printer) Size() (int, int, bool) {
	if p.mode != Interactive || p.size == nil {
		return 0, 0, false
	}
	return p.size()
}

// Object prints one object: raw in the JSON modes, the fields otherwise
// (their values only with --quiet).
func (p *Printer) Object(raw any, fields []Field) error {
	switch p.mode {
	case JSON, JSONL:
		return p.json(raw)
	case Plain:
		return p.plainFields(fields)
	case Interactive:
		return p.styledFields(fields)
	default:
		return fmt.Errorf("unknown output mode %d", p.mode)
	}
}

// Titled is Object for one with a title: its value heads the fields, alone
// on its line, in the interactive mode; it is the first field otherwise.
func (p *Printer) Titled(raw any, title Field, fields []Field) error {
	if p.mode == Interactive && !p.quiet {
		return p.card(title.Value, fields)
	}
	return p.Object(raw, append([]Field{title}, fields...))
}

// Message tells the user what a command did ("Signed in to
// team.example.com"): raw on stdout in the JSON modes (nothing when it is
// nil), the text on stderr otherwise, marked as a success in the
// interactive mode, and nothing with --quiet.
func (p *Printer) Message(raw any, text string) error {
	switch p.mode {
	case JSON, JSONL:
		if raw == nil {
			return nil
		}
		return p.json(raw)
	case Plain, Interactive:
	}
	if p.quiet {
		return nil
	}
	var err error
	if p.mode == Interactive {
		_, err = lipgloss.Fprintln(p.styledErr(), p.Theme().Good().Render("✓")+" "+text)
	} else {
		_, err = fmt.Fprintln(p.errOut, text)
	}
	if err != nil {
		return fmt.Errorf("failed to write the message: %w", err)
	}
	return nil
}

// Value prints one bare value for scripts (a token, a path): raw in the
// JSON modes, text alone on its line otherwise, even with --quiet.
func (p *Printer) Value(raw any, text string) error {
	if p.mode == JSON || p.mode == JSONL {
		return p.json(raw)
	}
	if _, err := fmt.Fprintln(p.out, text); err != nil {
		return fmt.Errorf("failed to write the result: %w", err)
	}
	return nil
}

// Notice tells the user something they need to act on while a command
// runs (a link to open), on stderr in every mode, --quiet included, since
// the command can't go on without it.
func (p *Printer) Notice(text string) error {
	if _, err := fmt.Fprintln(p.errOut, text); err != nil {
		return fmt.Errorf("failed to write the notice: %w", err)
	}
	return nil
}

// Profile returns the colors of the output: the forced profile, or the one
// detected from stdout and the environment, ASCII with --no-color.
func (p *Printer) Profile() colorprofile.Profile {
	return p.profileOf(p.out)
}

// Views returns what the interactive views and forms need (tui.Env), and
// whether they may open: interactive mode, keys to read, a known terminal
// size and a locale. A command that would prompt for a missing argument
// fails with a usage error when ok is false.
func (p *Printer) Views() (tui.Env, bool) {
	width, height, ok := p.Size()
	if !ok || p.stdin == nil || p.locale == nil {
		return tui.Env{}, false
	}
	return tui.Env{
		In:      p.stdin,
		Out:     p.out,
		Theme:   p.Theme(),
		Locale:  p.locale,
		Profile: p.profileOf(p.out),
		Width:   width,
		Height:  height,
	}, true
}

// styled returns stdout through the color profile of the terminal: colors
// are dropped where the terminal can't show them, or with --no-color.
func (p *Printer) styled() io.Writer {
	return p.withProfile(p.out)
}

func (p *Printer) styledErr() io.Writer {
	return p.withProfile(p.errOut)
}

func (p *Printer) withProfile(w io.Writer) io.Writer {
	return &colorprofile.Writer{Forward: w, Profile: p.profileOf(w)}
}

// profileOf returns the color profile of w: the forced one, or the one
// detected from w and the environment, without colors with --no-color.
func (p *Printer) profileOf(w io.Writer) colorprofile.Profile {
	profile := p.profile
	if profile == colorprofile.Unknown {
		profile = colorprofile.Detect(w, p.environ())
	}
	if p.noColor && profile > colorprofile.ASCII {
		profile = colorprofile.ASCII
	}
	return profile
}

// environ returns the variables colorprofile reads, from getenv.
func (p *Printer) environ() []string {
	var env []string
	for _, name := range []string{
		"TERM", "COLORTERM", "TERM_PROGRAM", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE",
		"TTY_FORCE", "TMUX", "WT_SESSION", "ConEmuANSI", "ANSICON",
	} {
		if v := p.getenv(name); v != "" {
			env = append(env, name+"="+v)
		}
	}
	return env
}

func (p *Printer) json(raw any) error {
	if p.jq == nil {
		return p.encode(raw)
	}
	// gojq works on plain JSON values: maps, slices, strings, numbers.
	data, err := json.Marshal(raw)
	if err != nil {
		return fmt.Errorf("failed to encode the result: %w", err)
	}
	var value any
	if err = json.Unmarshal(data, &value); err != nil {
		return fmt.Errorf("failed to decode the result: %w", err)
	}
	iter := p.jq.Run(value)
	for {
		v, ok := iter.Next()
		if !ok {
			return nil
		}
		if errJQ, isErr := v.(error); isErr {
			var halt *gojq.HaltError
			if errors.As(errJQ, &halt) && halt.Value() == nil {
				return nil
			}
			return fmt.Errorf("--jq: %w", errJQ)
		}
		if err = p.encode(v); err != nil {
			return err
		}
	}
}

func (p *Printer) encode(v any) error {
	enc := json.NewEncoder(p.out)
	if p.mode == JSON {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("failed to write the result: %w", err)
	}
	return nil
}

func (p *Printer) plainFields(fields []Field) error {
	for _, f := range fields {
		if f == (Field{}) {
			continue // Only sets fields apart in a card.
		}
		var err error
		if p.quiet {
			_, err = fmt.Fprintln(p.out, f.Value)
		} else {
			_, err = fmt.Fprintf(p.out, "%s: %s\n", f.Label, f.Value)
		}
		if err != nil {
			return fmt.Errorf("failed to write the result: %w", err)
		}
	}
	return nil
}

func (p *Printer) styledFields(fields []Field) error {
	if p.quiet {
		return p.plainFields(fields)
	}
	return p.card("", fields)
}

// card prints fields under a title, or without one, for the interactive mode.
func (p *Printer) card(title string, fields []Field) error {
	card := tui.Card(p.Theme(), title, fields, "")
	if p.inside {
		return p.Page(context.Background(), card)
	}
	if _, err := io.WriteString(p.styled(), card); err != nil {
		return fmt.Errorf("failed to write the result: %w", err)
	}
	return nil
}

func isSet(getenv func(string) string, name string) bool {
	if getenv == nil {
		return false
	}
	v := strings.ToLower(strings.TrimSpace(getenv(name)))
	return v != "" && v != "0" && v != "false"
}
