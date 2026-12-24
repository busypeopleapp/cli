package app

import (
	"bufio"
	"context"
	"io"
	"strings"

	"busypeople.tech/cli/internal/tui"
)

// Ask asks for a short text the command can't go on without, such as the
// code a page shows: in a form in the interactive mode, else as a line of
// stdin. missing is the error of an empty one.
func (st *State) Ask(ctx context.Context, title, placeholder string, missing error) (string, error) {
	if env, ok := st.Printer.Views(); ok {
		return tui.Input(ctx, env, title, placeholder, func(s string) error {
			if strings.TrimSpace(s) == "" {
				return missing
			}
			return nil
		})
	}
	// A last line without newline is read too (err is io.EOF then).
	line, _ := bufio.NewReader(st.Stdin).ReadString('\n')
	if text := strings.TrimSpace(line); text != "" {
		return text, nil
	}
	return "", missing
}

// Secret gets a secret: all of stdin when stdin says so (--stdin), else
// asked for as title, without showing it.
func (st *State) Secret(ctx context.Context, stdin bool, title string) (string, error) {
	if stdin {
		text, err := io.ReadAll(st.Stdin)
		if err != nil {
			return "", st.Locale.Errorf("can't read the standard input: %v", err)
		}
		return strings.TrimRight(string(text), "\r\n"), nil
	}
	env, ok := st.Printer.Views()
	if !ok {
		return "", st.NeedStdin()
	}
	return tui.Password(ctx, env, title)
}

// NeedStdin is the error of a secret that can't be asked for.
func (st *State) NeedStdin() error {
	return UsageError{
		Err: st.Locale.Errorf("nothing can be asked here: give the secret on the standard input, with --stdin"),
	}
}
