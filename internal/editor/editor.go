// Package editor runs the user's text editor on a file: for bp config
// edit, and the bodies bp opens in the editor (-e).
package editor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
)

// ErrNoEditor is an editor command that is empty, or not found.
var ErrNoEditor = errors.New("no editor")

// Find returns the editor's command line, and where it comes from: the
// editor preference of config.toml (configured), else $VISUAL, else
// $EDITOR, else vi (notepad on Windows).
func Find(configured string, getenv func(string) string) (string, string) {
	if configured != "" {
		return configured, "config.toml"
	}
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if line := getenv(name); line != "" {
			return line, "$" + name
		}
	}
	if runtime.GOOS == "windows" {
		return "notepad", ""
	}
	return "vi", ""
}

// Run opens path in the editor of line (a command and its arguments,
// split on spaces: "code --wait") and waits for it to quit. The editor
// gets the terminal: in, out and errOut are the process's own streams.
func Run(ctx context.Context, line, path string, in io.Reader, out, errOut io.Writer) error {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ErrNoEditor
	}
	program, err := exec.LookPath(fields[0])
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoEditor, err)
	}
	cmd := exec.CommandContext(ctx, program, append(fields[1:], path)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, errOut
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("the editor %s failed: %w", fields[0], err)
	}
	return nil
}
