package app

import "busypeople.tech/cli/internal/output"

// Endless refuses the JSON mode for what (a command or a flag), which
// prints until it is stopped: a JSON document needs an end.
func (st *State) Endless(what string) error {
	if st.Printer.Mode() != output.JSON {
		return nil
	}
	return UsageError{Err: st.Locale.Errorf("%s never ends, and --json prints one document: use --jsonl", what)}
}

// Waiting tells the user of the interactive mode that a command which
// prints nothing at first is waiting.
func (st *State) Waiting(text string) error {
	if st.Printer.Mode() != output.Interactive {
		return nil
	}
	return st.Printer.Notice(text)
}
