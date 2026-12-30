package workspace

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/refs"
)

// noArgs refuses arguments a command doesn't take.
func noArgs(st *app.State, cmd *cli.Command) error {
	if cmd.Args().Present() {
		return app.UsageError{Err: st.Locale.Errorf("unexpected argument: %s", cmd.Args().First())}
	}
	return nil
}

// exactly refuses other than n arguments, or empty ones.
func exactly(st *app.State, cmd *cli.Command, args []string, n int) error {
	wrong := len(args) != n
	for _, a := range args {
		wrong = wrong || a == ""
	}
	if wrong {
		return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
	}
	return nil
}

// switched reads the on or off of a flag.
func switched(st *app.State, cmd *cli.Command, flag string) (bool, error) {
	switch cmd.String(flag) {
	case on:
		return true, nil
	case off:
		return false, nil
	default:
		return false, app.UsageError{Err: st.Locale.Errorf("--%s takes one of: %s", flag, "on, off")}
	}
}

// moment is when something was, never when nil.
func moment(st *app.State, t *time.Time) string {
	if t == nil {
		return st.Locale.Get("never")
	}
	return conversation.Moment(st.Locale, *t)
}

// openItem opens the session, and finds the item the only argument names,
// among those of list; missing is the error of none.
func openItem[T any](
	ctx context.Context, st *app.State, cmd *cli.Command, field app.Field,
	list func(o *opened, ctx context.Context) ([]T, error),
	names func(T) (uuid.UUID, []string),
	missing func(ref string) error,
) (*opened, *T, error) {
	args, err := st.Args(ctx, cmd, field)
	if err != nil {
		return nil, nil, err
	}
	if err = exactly(st, cmd, args, 1); err != nil {
		return nil, nil, err
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, err
	}
	all, err := list(o, ctx)
	if err != nil {
		return nil, nil, err
	}
	item, err := refs.Pick(st.Locale, args[0], all, names, missing(args[0]))
	return o, item, err
}

// remove removes item once question is confirmed, then says done.
func (o *opened) remove(ctx context.Context, item any, question, done string, remove func() error) error {
	if err := o.st.Confirm(ctx, question); err != nil {
		return err
	}
	if err := remove(); err != nil {
		return o.r.APIError(err)
	}
	return o.st.Printer.Message(item, done)
}

func number(n int64) string { return strconv.FormatInt(n, 10) }

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}
