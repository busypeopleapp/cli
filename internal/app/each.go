package app

import (
	"context"
	"errors"
	"strings"

	"busypeople.tech/cli/internal/tui"
)

// Each makes a change to each item of list, in order, stopping at the
// first that fails: do returns what the JSON modes print of the change,
// and what it did. What was done is said even when one fails.
func Each[T any](
	ctx context.Context, st *State, list []T, do func(ctx context.Context, item T) (any, string, error),
) error {
	var raws []any
	var lines []string
	var failed error
	for _, item := range list {
		raw, line, err := do(ctx, item)
		if err != nil {
			failed = err
			break
		}
		raws, lines = append(raws, raw), append(lines, line)
	}
	if len(lines) > 0 {
		if err := st.Printer.Message(raws, strings.Join(lines, "\n")); err != nil {
			return errors.Join(failed, err)
		}
	}
	return failed
}

// ConfirmIn is Confirm for the action of a view, on its env: a no is
// tui.ErrAborted, and --yes says yes.
func (st *State) ConfirmIn(ctx context.Context, env tui.Env, question string) error {
	if st.Yes {
		return nil
	}
	yes, err := tui.Confirm(ctx, env, question, false)
	if err != nil {
		return err //nolint:wrapcheck // An aborted form, as is.
	}
	if !yes {
		return tui.ErrAborted
	}
	return nil
}
