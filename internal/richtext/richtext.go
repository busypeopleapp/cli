// Package richtext reads the rich text a command sends (a task's
// description, later pages, comments and messages), in Markdown, from the
// flags every such command shares: --body (-b), --body-file (-F, - for
// stdin) and --editor (-e).
package richtext

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/editor"
)

// The flags of rich text.
const (
	FlagBody     = "body"
	FlagBodyFile = "body-file"
	FlagEditor   = "editor"
)

// Stdin is the --body-file that reads stdin.
const Stdin = "-"

// Flags returns --body (-b), --body-file (-F) and --editor (-e).
func Flags(st *app.State) []cli.Flag {
	loc := st.Locale
	return []cli.Flag{
		&cli.StringFlag{
			Name: FlagBody, Aliases: []string{"b"},
			Usage: loc.Get("the text, in `Markdown`"),
		},
		&cli.StringFlag{
			Name: FlagBodyFile, Aliases: []string{"F"}, TakesFile: true,
			Usage: loc.Get("reads the text, in Markdown, from this `file`; - reads stdin"),
		},
		&cli.BoolFlag{
			Name: FlagEditor, Aliases: []string{"e"},
			Usage: loc.Get("writes the text in the editor ($VISUAL, $EDITOR or the editor preference)"),
		},
	}
}

// Given tells whether cmd got one of the flags of Flags.
func Given(cmd *cli.Command) bool {
	return cmd.IsSet(FlagBody) || cmd.IsSet(FlagBodyFile) || cmd.Bool(FlagEditor)
}

// Read returns the text the flags of cmd give: --body, else the file of
// --body-file, else what the user writes in the editor, opened on current.
// given is false when none of them is set; more than one is a usage error.
func Read(ctx context.Context, st *app.State, cmd *cli.Command, current string) (string, bool, error) {
	count := 0
	for _, set := range []bool{cmd.IsSet(FlagBody), cmd.IsSet(FlagBodyFile), cmd.Bool(FlagEditor)} {
		if set {
			count++
		}
	}
	switch {
	case count == 0:
		return "", false, nil
	case count > 1:
		return "", false, app.UsageError{Err: st.Locale.Errorf("give only one of --body, --body-file and --editor")}
	case cmd.IsSet(FlagBody):
		return cmd.String(FlagBody), true, nil
	case cmd.IsSet(FlagBodyFile):
		text, err := readFile(st, cmd.String(FlagBodyFile))
		return text, err == nil, err
	}
	text, err := Edit(ctx, st, current)
	return text, err == nil, err
}

// Edit opens current in the user's editor, in a Markdown file, and
// returns what it holds when the editor quits: for the commands that
// open the editor without --editor, in interactive mode.
func Edit(ctx context.Context, st *app.State, current string) (string, error) {
	return edit(ctx, st, current, "md")
}

// BlockEditor opens the source of a diagram or formula in the user's
// editor, in a file of the given extension; nil when the user set none
// (the editor preference, $VISUAL, $EDITOR).
func BlockEditor(st *app.State) func(ctx context.Context, source, extension string) (string, error) {
	if _, from := editor.Find(st.Config.Editor, st.Getenv); from == "" {
		return nil
	}
	return func(ctx context.Context, source, extension string) (string, error) {
		return edit(ctx, st, source, extension)
	}
}

// Piped tells whether stdin gives data (a pipe, a file), rather than being
// a terminal or /dev/null.
func Piped(stdin io.Reader) bool {
	f, ok := stdin.(*os.File)
	if !ok {
		return stdin != nil
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice == 0
}

// ReadStdin returns the text piped to bp.
func ReadStdin(st *app.State) (string, error) {
	return readFile(st, Stdin)
}

// edit opens current in the user's editor, in a file of the given
// extension, and returns what it holds when the editor quits.
func edit(ctx context.Context, st *app.State, current, extension string) (string, error) {
	f, err := os.CreateTemp("", "bp-text-*."+extension)
	if err != nil {
		return "", fmt.Errorf("failed to create the text's file: %w", err)
	}
	path := f.Name()
	defer func() { _ = os.Remove(path) }()
	_, err = f.WriteString(current)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("failed to write the text's file: %w", err)
	}
	line, _ := editor.Find(st.Config.Editor, st.Getenv)
	err = editor.Run(ctx, line, path, st.Stdin, st.Stdout, st.Stderr)
	if errors.Is(err, editor.ErrNoEditor) {
		return "", st.Locale.Errorf("no editor %s: set $EDITOR, or the editor preference", line)
	}
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read the text's file: %w", err)
	}
	return string(data), nil
}

// readFile reads path, stdin for -.
func readFile(st *app.State, path string) (string, error) {
	var data []byte
	var err error
	if path == Stdin {
		data, err = io.ReadAll(st.Stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", st.Locale.Errorf("can't read %s: %v", path, err)
	}
	return string(data), nil
}
