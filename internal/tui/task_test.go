package tui_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

func TestRunTask(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	env := testhelpers.TUIEnv(t)
	env.Out = &out
	err := tui.RunTask(t.Context(), env, "Uploading", func(_ context.Context, report func(int64, int64)) error {
		report(50, 100)
		return nil
	})
	require.NoError(t, err)

	errBoom := errors.New("boom")
	err = tui.RunTask(t.Context(), env, "Uploading", func(context.Context, func(int64, int64)) error {
		return errBoom
	})
	require.ErrorIs(t, err, errBoom)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = tui.RunTask(ctx, env, "Waiting", func(ctx context.Context, _ func(int64, int64)) error {
		<-ctx.Done()
		return ctx.Err()
	})
	assert.Error(t, err)
}
