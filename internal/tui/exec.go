package tui

import (
	"context"
	"io"

	tea "charm.land/bubbletea/v2"
)

// ExecView returns a command that hands the terminal to another view,
// the one view builds when it runs, and takes it back when that view
// quits: a table opening a row in a pager, for instance.
func ExecView(ctx context.Context, env Env, view func() tea.Model) tea.Cmd {
	return Exec(ctx, env, func(ctx context.Context, env Env) error {
		_, err := env.Run(ctx, view())
		return err
	}, nil)
}

// Exec returns a command that hands the terminal to run, which runs
// forms or views on the env it is given, and takes it back when run
// returns; done, when not nil, makes the message that follows from run's
// error (ErrAborted when the user quit a form).
func Exec(
	ctx context.Context,
	env Env,
	run func(ctx context.Context, env Env) error,
	done func(err error) tea.Msg,
) tea.Cmd {
	return tea.Exec(&execCommand{ctx: ctx, env: env, run: run}, func(err error) tea.Msg {
		if done == nil {
			return nil
		}
		return done(err)
	})
}

// execCommand runs a function as tea.Exec runs a process.
type execCommand struct {
	ctx context.Context //nolint:containedctx // tea.ExecCommand's Run takes none.
	env Env
	run func(ctx context.Context, env Env) error
}

func (c *execCommand) Run() error {
	return c.run(c.ctx, c.env)
}

func (c *execCommand) SetStdin(in io.Reader) { c.env.In = in }

func (c *execCommand) SetStdout(out io.Writer) { c.env.Out = out }

func (*execCommand) SetStderr(io.Writer) {}
