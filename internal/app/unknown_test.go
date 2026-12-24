package app_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// tasksCommand is a group: tasks list, with a flag, and tasks comments add;
// tasks list prints its project.
func tasksCommand(st *app.State) *cli.Command {
	do := func(_ context.Context, cmd *cli.Command) error {
		_, err := fmt.Fprint(st.Stdout, cmd.String("project"))
		return err //nolint:wrapcheck // A test's.
	}
	return &cli.Command{Name: "tasks", Aliases: []string{"t"}, Usage: "Tasks", Commands: []*cli.Command{
		{Name: "list", Aliases: []string{"ls"}, Usage: "List", Action: do, Flags: []cli.Flag{
			&cli.StringFlag{Name: "project"},
		}},
		{Name: "comments", Commands: []*cli.Command{{Name: "add", Action: do}}},
	}}
}

func TestUnknownCommand(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"taks"}, "bp has no command taks: did you mean bp tasks?"},
		{[]string{"taks", "--foo"}, "bp has no command taks: did you mean bp tasks?"},
		{[]string{"zzz"}, "bp has no command zzz: bp --help lists them"},
		{[]string{"tasks", "lst"}, "bp tasks has no command lst: did you mean bp tasks list?"},
		{[]string{"t", "lst", "--project", "store"}, "bp tasks has no command lst: did you mean bp tasks list?"},
		{[]string{"tasks", "comments", "17"}, "bp tasks comments has no command 17: bp tasks comments --help lists them"},
		{[]string{"completion", "foo"}, "bp completion has no command foo"},
		{[]string{"help", "tasks", "foo"}, "bp tasks has no command foo"},
		{[]string{"tasks", "--foo"}, "-foo"},
		{[]string{"--lang", "fr", "tasks", "lst"}, "bp tasks n'a pas de commande lst"},
	} {
		code, stdout, stderr := testhelpers.RunSystem(t, testhelpers.System{},
			map[string]string{"BP_CONFIG_DIR": t.TempDir()}, []app.CommandFunc{tasksCommand}, tc.args...)
		assert.Equal(t, exitcode.Usage, code, tc.args)
		assert.Empty(t, stdout, tc.args)
		assert.Contains(t, stderr, tc.want, tc.args)
	}
}

func TestHelpOfGroups(t *testing.T) {
	t.Parallel()
	for want, args := range map[string][]string{
		"bp - ":             {},
		"bp tasks - ":       {"tasks"},
		"bp tasks list - ":  {"help", "t", "ls"},
		"bp tasks comments": {"tasks", "help", "comments"},
	} {
		code, stdout, stderr := testhelpers.RunSystem(t, testhelpers.System{},
			map[string]string{"BP_CONFIG_DIR": t.TempDir()}, []app.CommandFunc{tasksCommand}, args...)
		assert.Equal(t, exitcode.OK, code, args)
		assert.Contains(t, stdout, want, args)
		assert.Empty(t, stderr, args)
	}
}

func TestAliasAfterGlobalOptions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "config.toml"),
		[]byte(
			"[aliases]\nlate = \"tasks list --project store\"\nclub = \"tasks list --project club\"\nbad = '\"open'\n",
		),
		0o600,
	))
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"late"}, exitcode.OK, "store"},
		{[]string{"--lang", "en", "late"}, exitcode.OK, "store"},
		{[]string{"--lang=en", "late"}, exitcode.OK, "store"},
		{[]string{"-w", "club", "late"}, exitcode.OK, "store"},
		{[]string{"-n", "--timeout", "5s", "-q", "late"}, exitcode.OK, "store"},
		{[]string{"-n", "late", "--project", "site"}, exitcode.OK, "site"},
		// Not a value taken for an alias, nor a word after an unknown option.
		{[]string{"-w", "club", "taks"}, exitcode.Usage, ""},
		{[]string{"--foo", "late"}, exitcode.Usage, ""},
		{[]string{"-n", "bad"}, exitcode.Usage, ""},
	} {
		code, stdout, stderr := testhelpers.RunSystem(t, testhelpers.System{},
			map[string]string{"BP_CONFIG_DIR": dir}, []app.CommandFunc{tasksCommand}, tc.args...)
		assert.Equal(t, tc.code, code, "%v: %s", tc.args, stderr)
		assert.Equal(t, tc.want, stdout, tc.args)
	}
}
