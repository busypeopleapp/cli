package app

import (
	"context"
	"errors"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/tui"
)

// Confirm asks before a destructive action: --yes says yes; in a
// terminal, question is asked, no by default; otherwise it is a usage
// error asking for --yes, since plain and JSON modes never prompt. A no
// stops the command with exit code 1 and nothing done.
func (st *State) Confirm(ctx context.Context, question string) error {
	loc := st.Locale
	if st.Yes {
		return nil
	}
	env, ok := st.Printer.Views()
	if !ok {
		return UsageError{Err: loc.Errorf("this can't be undone: add --yes to go ahead")}
	}
	yes, err := tui.Confirm(ctx, env, question, false)
	if err != nil && !errors.Is(err, tui.ErrAborted) {
		return err
	}
	if !yes {
		return exitcode.New(exitcode.Failure, loc.Errorf("nothing done"))
	}
	return nil
}
