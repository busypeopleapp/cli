package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestRunCommand(t *testing.T) {
	t.Parallel()
	show := func(st *app.State) *cli.Command {
		return &cli.Command{Name: "show", Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() == 0 {
				return exitcode.New(exitcode.NotFound, st.Locale.Errorf("no such page"))
			}
			if err := st.Printer.Message(nil, "Seen in "+st.Workspace); err != nil {
				return err
			}
			return st.Printer.Value(cmd.Args().First(), cmd.Args().First())
		}}
	}
	var inside string
	outer := func(st *app.State) *cli.Command {
		return &cli.Command{Name: "outer", Action: func(ctx context.Context, _ *cli.Command) error {
			var err error
			if inside, err = st.RunInside(ctx, "show", "1"); err != nil {
				return err
			}
			if err = st.RunCommand(ctx, "show", "2"); err != nil {
				return err
			}
			return st.RunCommand(ctx, "show")
		}}
	}
	code, stdout, stderr := testhelpers.Run(t, nil, []app.CommandFunc{show, outer},
		"--workspace", "team.example.com", "--json", "outer")
	assert.Equal(t, exitcode.NotFound, code, "the error of the command, returned")
	assert.Equal(t, "\"1\"\n\"2\"\n", stdout, "in the mode asked")
	assert.Contains(t, stderr, "no such page")

	code, stdout, stderr = testhelpers.Run(t, nil, []app.CommandFunc{show, outer},
		"--workspace", "team.example.com", "outer")
	require.Equal(t, exitcode.NotFound, code)
	assert.Equal(t, "1\n2\n", stdout)
	assert.Equal(t, "Seen in team.example.com", inside, "with the global flags")
	assert.Contains(t, stderr, "Seen in team.example.com\n")
}
