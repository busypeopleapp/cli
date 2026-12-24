package app_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

// created is what the command of formRun got.
type created struct {
	args             []string
	description, use string
	private          bool
}

// formRun runs a create command with args, its form answered with keys
// when terminal is true.
func formRun(t *testing.T, terminal bool, keys io.Reader, args ...string) created {
	t.Helper()
	loc := testhelpers.Locale(t, i18n.SourceLocale)
	p, err := output.New(&bytes.Buffer{}, output.Options{
		Terminal: terminal, Stdin: keys, Locale: loc, Getenv: func(string) string { return "" },
		Size: func() (int, int, bool) { return 80, 24, true },
	})
	require.NoError(t, err)
	st := &app.State{Locale: loc, Printer: p}
	var got created
	cmd := &cli.Command{
		Name: "create",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "description"},
			&cli.StringFlag{Name: "use"},
			&cli.BoolFlag{Name: "private"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			answered, errArgs := st.Args(
				ctx,
				cmd,
				app.Field{Title: "Name", Required: true},
				app.Field{Title: "Description", Flag: "description"},
				app.Field{
					Title: "Use",
					Flag:  "use",
					Complete: func(context.Context, *cli.Command) ([]complete.Value, error) {
						return []complete.Value{{Value: "notes", Description: "Notes"}}, nil
					},
				},
				app.Field{Title: "Private", Flag: "private", Choices: []tui.Option[string]{
					{Label: "No", Value: "false"}, {Label: "Yes", Value: "true"},
				}},
			)
			got = created{answered, cmd.String("description"), cmd.String("use"), cmd.Bool("private")}
			return errArgs
		},
	}
	require.NoError(t, cmd.Run(t.Context(), append([]string{"create"}, args...)))
	return got
}

func TestArgs(t *testing.T) {
	t.Parallel()
	// No argument in interactive mode: the form; the empty choice of an
	// optional field leaves its flag unset.
	got := formRun(t, true, testhelpers.Keys("Notes", "\r", "Mine", "\r", "\r", "j", "\r"))
	assert.Equal(t, created{args: []string{"Notes"}, description: "Mine", private: true}, got)
	got = formRun(t, true, testhelpers.Keys("Notes", "\r", "\r", "j", "\r", "\r"))
	assert.Equal(t, created{args: []string{"Notes"}, use: "notes"}, got)

	// Arguments given, or plain mode: no form.
	got = formRun(t, true, strings.NewReader(""), "Notes")
	assert.Equal(t, created{args: []string{"Notes"}}, got)
	got = formRun(t, false, strings.NewReader(""))
	assert.Equal(t, created{args: []string{}}, got)
}
