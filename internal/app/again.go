package app

import (
	"context"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// RunCommand runs another command of bp, args being its command line without
// bp nor the global flags, which are those of the command running.
func (st *State) RunCommand(ctx context.Context, args ...string) error {
	again := *st
	again.Printer = st.Printer.Again()
	return again.run(ctx, args)
}

// RunInside is RunCommand from a full-screen view that handed the terminal
// over (tui.Exec): what the command shows stays until the user leaves it
// (output.Printer.Inside). It returns the messages of the command, on one
// line, for the view to show.
func (st *State) RunInside(ctx context.Context, args ...string) (string, error) {
	var said strings.Builder
	inside := *st
	inside.Printer, inside.Stderr = st.Printer.Inside(&said), &said
	err := inside.run(ctx, args)
	return strings.Join(strings.Fields(ansi.Strip(said.String())), " "), err
}

// run runs the command of args with st as it is.
func (st *State) run(ctx context.Context, args []string) error {
	root := New(st, st.commands...)
	root.Before = nil // The global flags are read already.
	return root.Run(ctx, append([]string{Name}, args...))
}
