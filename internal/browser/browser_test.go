package browser_test

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/browser"
)

func TestOpener(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("true and false are Unix commands")
	}
	env := map[string]string{"BROWSER": "true --new-window:firefox"}
	open := browser.Opener(func(name string) string { return env[name] })
	require.NoError(t, open("https://team.example.com"), "BROWSER's first command runs")

	env["BROWSER"] = "no-such-browser-for-bp"
	assert.ErrorIs(t, open("https://team.example.com"), browser.ErrNoBrowser)
}
