package session_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestSignInAsksAgain(t *testing.T) {
	t.Parallel()
	in := testhelpers.NewInstance(t)
	c, err := session.NewClient(t.Context(), &http.Client{Transport: in.Transport()},
		"http://api.example.com", testhelpers.TeamID, "", nil)
	require.NoError(t, err)
	typed := []string{"WRONG", "OLD", in.Grant("team.example.com", "")}
	shown, wrong := 0, 0
	res, err := session.SignIn{
		Origin: "https://team.example.com", API: c, NoBrowser: true,
		Show: func(string, bool) error { shown++; return nil },
		ReadCode: func(context.Context) (string, error) {
			code := typed[0]
			typed = typed[1:]
			return code, nil
		},
		WrongCode: func() error { wrong++; return nil },
	}.Run(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{res.Token}, in.Sessions())
	assert.Equal(t, 2, wrong)
	assert.Equal(t, 1, shown, "the same link")
}
