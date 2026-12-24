package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/locales"
)

func listOptions(t *testing.T, args ...string) (app.ListOptions, error) {
	t.Helper()
	loc, err := i18n.Load(locales.Data, i18n.SourceLocale)
	require.NoError(t, err)
	sortable := []string{"name", "due"}
	var opts app.ListOptions
	var optsErr error
	cmd := &cli.Command{
		Name:  "ls",
		Flags: app.ListFlags(loc, sortable...),
		Action: func(_ context.Context, cmd *cli.Command) error {
			opts, optsErr = app.ListOptionsOf(loc, cmd, sortable...)
			return nil
		},
	}
	require.NoError(t, cmd.Run(t.Context(), append([]string{"ls"}, args...)))
	return opts, optsErr
}

func TestListOptions(t *testing.T) {
	t.Parallel()
	opts, err := listOptions(t)
	require.NoError(t, err)
	assert.Equal(t, app.ListOptions{Limit: app.DefaultLimit}, opts)

	opts, err = listOptions(t, "-L", "5", "--sort", "due", "--desc")
	require.NoError(t, err)
	assert.Equal(t, app.ListOptions{Limit: 5, Sort: "due", Desc: true}, opts)

	opts, err = listOptions(t, "--all", "--limit", "0")
	require.NoError(t, err)
	assert.True(t, opts.All)

	for _, args := range [][]string{{"--limit", "0"}, {"--sort", "size"}, {"--desc"}} {
		_, err = listOptions(t, args...)
		_, isUsage := errors.AsType[app.UsageError](err)
		assert.True(t, isUsage, args)
	}
}

func TestListCompletions(t *testing.T) {
	t.Parallel()
	assert.Nil(t, app.ListCompletions())
	f := app.ListCompletions("due", "title")["sort"]
	require.NotNil(t, f)
	values, err := f(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, []complete.Value{{Value: "due"}, {Value: "title"}}, values)
}
