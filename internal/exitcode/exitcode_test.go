package exitcode_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
)

func TestForStatus(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]int{
		http.StatusOK:                  exitcode.OK,
		http.StatusNoContent:           exitcode.OK,
		http.StatusBadRequest:          exitcode.Failure,
		http.StatusUnauthorized:        exitcode.Unauthenticated,
		http.StatusForbidden:           exitcode.Forbidden,
		http.StatusNotFound:            exitcode.NotFound,
		http.StatusGone:                exitcode.NotFound,
		http.StatusConflict:            exitcode.Conflict,
		http.StatusPreconditionFailed:  exitcode.Conflict,
		http.StatusUnprocessableEntity: exitcode.Failure,
		http.StatusUpgradeRequired:     exitcode.ServerTooOld,
		http.StatusInternalServerError: exitcode.Failure,
	} {
		assert.Equal(t, want, exitcode.ForStatus(status), status)
	}
}

func TestNew(t *testing.T) {
	t.Parallel()
	require.NoError(t, exitcode.New(exitcode.NotFound, nil))
	errBase := errors.New("no such task")
	err := exitcode.New(exitcode.NotFound, errBase)
	require.ErrorIs(t, err, errBase)
	assert.Equal(t, "no such task", err.Error())
	coded, ok := errors.AsType[*exitcode.Error](err)
	require.True(t, ok)
	assert.Equal(t, exitcode.NotFound, coded.ExitCode())
}
