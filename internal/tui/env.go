package tui

import (
	"context"
	"errors"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"busypeople.tech/cli/internal/i18n"
)

// ErrAborted is a view or form the user left without answering (Esc,
// Ctrl+C).
var ErrAborted = errors.New("aborted")

// Env is what the components need from the terminal: its streams, its
// color profile, the theme and the locale of the help lines.
type Env struct {
	// In is where keys come from; nil reads none.
	In      io.Reader
	Out     io.Writer
	Theme   Theme
	Locale  i18n.Locale
	Profile colorprofile.Profile
	// Images is how views draw pictures; Bubble Tea asks the terminal when
	// it is ImageProtocolAuto (zero).
	Images tea.ImageProtocol
	// Width and Height are the terminal's size, before the first resize
	// message; 0 when unknown.
	Width  int
	Height int
}

// Print writes text and a line break, between two views or forms, where they
// show: what stays on the screen once they are gone.
func (e Env) Print(text string) error {
	w := &colorprofile.Writer{Forward: e.Out, Profile: e.Profile}
	if e.Profile == colorprofile.Unknown {
		w = colorprofile.NewWriter(e.Out, nil)
	}
	if _, err := fmt.Fprintln(w, text); err != nil {
		return fmt.Errorf("failed to write: %w", err)
	}
	return nil
}

// Run runs a Bubble Tea model until it quits, and returns its final state.
func (e Env) Run(ctx context.Context, m tea.Model) (tea.Model, error) {
	// Without input, the program reads no keys (tests, piped stdin).
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(e.In), tea.WithOutput(e.Out)}
	if e.Profile != colorprofile.Unknown {
		opts = append(opts, tea.WithColorProfile(e.Profile))
	}
	if e.Images != tea.ImageProtocolAuto {
		opts = append(opts, tea.WithImageProtocol(e.Images))
	}
	if e.Width > 0 && e.Height > 0 {
		opts = append(opts, tea.WithWindowSize(e.Width, e.Height))
	}
	final, err := tea.NewProgram(m, opts...).Run()
	if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, tea.ErrProgramKilled) {
		return final, ErrAborted
	}
	if err != nil {
		return final, fmt.Errorf("failed to run the view: %w", err)
	}
	return final, nil
}
