// Package complete gives bp's shell completion its values: the values of
// flags and positional arguments, each with a description, printed in the
// "value:description" lines urfave/cli's completion scripts read (bash,
// zsh, fish, pwsh). Values from the API go through a Cache, and completion
// stays silent when they can't be fetched.
//
// The scripts bp prints (see app) pass the word being typed in WordEnv, and
// bp keeps the values that match it (Match): those starting with it, else
// those whose value or description contains it, so a page or a member
// completes from its name to its id.
package complete

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
)

// DefaultTimeout bounds the time a completion Func may take: a shell waits
// for it.
const DefaultTimeout = 2 * time.Second

// WordEnv is the environment variable in which the completion scripts pass
// the word being typed. Unset, every value is printed and the shell filters
// them (fish, or a script printed by an older bp).
const WordEnv = "BP_COMPLETION_WORD"

// Value is one completion: the word the shell inserts and a description
// the shell shows beside it (zsh, fish, pwsh, and bash on a second Tab).
type Value struct {
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
}

// Func returns the values of a flag or an argument. cmd is the command
// being completed, its flags parsed as far as the command line goes. An
// error is never shown: the shell gets no values.
type Func func(ctx context.Context, cmd *cli.Command) ([]Value, error)

// Spec says how the flags and positional arguments of a command complete.
type Spec struct {
	// Flags completes the values of flags, by flag name (any of its names).
	// The flags of a command are inherited by its subcommands, and so are
	// their completions.
	Flags map[string]Func
	// Args completes the positional arguments, by position.
	Args []Func
	// Rest completes the positional arguments past Args.
	Rest Func
}

// Words returns a Func completing words, without descriptions.
func Words(words ...string) Func {
	values := make([]Value, len(words))
	for i, word := range words {
		values[i] = Value{Value: word}
	}
	return Static(values...)
}

// Static returns a Func completing values.
func Static(values ...Value) Func {
	return func(context.Context, *cli.Command) ([]Value, error) {
		return values, nil
	}
}

// Union returns a Func completing the values of each of funcs, in order.
// A Func that fails adds nothing; the others still complete.
func Union(funcs ...Func) Func {
	return func(ctx context.Context, cmd *cli.Command) ([]Value, error) {
		var values []Value
		for _, f := range funcs {
			if more, err := f(ctx, cmd); err == nil {
				values = append(values, more...)
			}
		}
		return values, nil
	}
}

// Set attaches spec to cmd and returns cmd, so it can wrap the literal of
// a command.
func Set(cmd *cli.Command, spec Spec) *cli.Command {
	if cmd.Metadata == nil {
		cmd.Metadata = map[string]any{}
	}
	cmd.Metadata[metaSpec] = spec
	return cmd
}

// Install sets the completion of every command of the tree that has none
// of its own: values of the flag before the cursor, else values of the
// next positional argument, subcommands and flags, those that Match the
// word getenv gives in WordEnv. A Func gets timeout (DefaultTimeout when
// zero) to answer. A nil getenv matches every value.
func Install(root *cli.Command, timeout time.Duration, getenv func(string) string) {
	handler := Handler(timeout, getenv)
	var walk func(cmd *cli.Command)
	walk = func(cmd *cli.Command) {
		if cmd.ShellComplete == nil {
			cmd.ShellComplete = handler
		}
		for _, sub := range cmd.Commands {
			walk(sub)
		}
	}
	walk(root)
}

// Handler returns the completion Install sets, for a command added to the
// tree after it ran (urfave/cli's completion command).
func Handler(timeout time.Duration, getenv func(string) string) cli.ShellCompleteFunc {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return func(ctx context.Context, cmd *cli.Command) {
		word := ""
		if getenv != nil {
			word = getenv(WordEnv)
		}
		if word == "" {
			completeCommand(ctx, cmd, timeout)
			return
		}
		root := cmd.Root()
		w := root.Writer
		var all bytes.Buffer
		root.Writer = &all
		completeCommand(ctx, cmd, timeout)
		root.Writer = w
		Print(w, Match(Parse(&all), word))
	}
}

// Match returns the values that start with word, as the shells keep them;
// when none does, those whose value or description contains it, case
// ignored: a name or a path typed completes to the id of what it names.
func Match(values []Value, word string) []Value {
	if word == "" {
		return values
	}
	var prefixed, containing []Value
	lower := strings.ToLower(word)
	for _, value := range values {
		switch {
		case strings.HasPrefix(value.Value, word):
			prefixed = append(prefixed, value)
		case strings.Contains(strings.ToLower(value.Value), lower),
			strings.Contains(strings.ToLower(value.Description), lower):
			containing = append(containing, value)
		}
	}
	if len(prefixed) > 0 {
		return prefixed
	}
	return containing
}

// Parse reads the lines Print writes back into values.
func Parse(r io.Reader) []Value {
	data, _ := io.ReadAll(r)
	var values []Value
	for line := range strings.Lines(string(data)) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		value := Value{Value: line}
		for i := 0; i < len(line); i++ {
			if line[i] == '\\' {
				i++
				continue
			}
			if line[i] == ':' {
				value = Value{Value: line[:i], Description: line[i+1:]}
				break
			}
		}
		value.Value = strings.ReplaceAll(value.Value, `\:`, ":")
		values = append(values, value)
	}
	return values
}

// Print writes values in the format of the completion scripts: one per
// line, "value:description", colons in the value escaped, the description
// on one line.
func Print(w io.Writer, values []Value) {
	for _, value := range values {
		word := strings.ReplaceAll(value.Value, ":", `\:`)
		description := strings.Join(strings.Fields(value.Description), " ")
		if description == "" {
			_, _ = fmt.Fprintln(w, word)
			continue
		}
		_, _ = fmt.Fprintf(w, "%s:%s\n", word, description)
	}
}

const metaSpec = "busypeople.complete"

// completeCommand prints the completions of cmd. The shells pass the words
// before the cursor (and the word being typed only when it is a flag), so
// a value-taking flag last means its value is being typed.
func completeCommand(ctx context.Context, cmd *cli.Command, timeout time.Duration) {
	w := cmd.Root().Writer
	args := cmd.Args().Slice()
	if n := len(args); n > 0 && strings.HasPrefix(args[n-1], "-") {
		if flag := lookupFlag(cmd, args[n-1]); flag != nil {
			if f := flagFunc(cmd, flag); f != nil {
				run(ctx, cmd, f, timeout, w)
			}
			// Nothing to suggest: bash and zsh fall back to files.
			return
		}
		completeDefault(ctx, cmd)
		return
	}
	if f := argFunc(cmd, len(args)); f != nil {
		run(ctx, cmd, f, timeout, w)
	}
	completeDefault(ctx, cmd)
}

// completeDefault prints the subcommands and flags with urfave/cli's
// completion, minus the backquotes that mark placeholders in flag usages.
func completeDefault(ctx context.Context, cmd *cli.Command) {
	root := cmd.Root()
	w := root.Writer
	root.Writer = unquoteWriter{w: w}
	defer func() { root.Writer = w }()
	cli.DefaultCompleteWithFlags(ctx, cmd)
}

type unquoteWriter struct {
	w io.Writer
}

func (u unquoteWriter) Write(p []byte) (int, error) {
	if _, err := u.w.Write(bytes.ReplaceAll(p, []byte("`"), nil)); err != nil {
		return 0, fmt.Errorf("failed to write completions: %w", err)
	}
	return len(p), nil
}

func run(ctx context.Context, cmd *cli.Command, f Func, timeout time.Duration, w io.Writer) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	values, err := f(ctx, cmd)
	if err != nil {
		return
	}
	Print(w, values)
}

// lookupFlag returns the value-taking flag arg names, on cmd or one of
// its parents.
func lookupFlag(cmd *cli.Command, arg string) cli.Flag {
	name := strings.TrimLeft(arg, "-")
	if name == "" || strings.Contains(name, "=") {
		return nil
	}
	for _, c := range cmd.Lineage() {
		for _, flag := range c.Flags {
			if !slices.Contains(flag.Names(), name) {
				continue
			}
			if doc, ok := flag.(cli.DocGenerationFlag); ok && doc.TakesValue() {
				return flag
			}
			return nil
		}
	}
	return nil
}

// flagFunc returns the completion of flag, from the nearest command that
// has one.
func flagFunc(cmd *cli.Command, flag cli.Flag) Func {
	for _, c := range cmd.Lineage() {
		spec, ok := c.Metadata[metaSpec].(Spec)
		if !ok {
			continue
		}
		for _, name := range flag.Names() {
			if f, found := spec.Flags[name]; found {
				return f
			}
		}
	}
	return nil
}

// argFunc returns the completion of the positional argument at index.
func argFunc(cmd *cli.Command, index int) Func {
	spec, ok := cmd.Metadata[metaSpec].(Spec)
	if !ok {
		return nil
	}
	if index < len(spec.Args) {
		return spec.Args[index]
	}
	return spec.Rest
}
