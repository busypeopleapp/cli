package richtext_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/richtext"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestBlockEditor(t *testing.T) {
	t.Parallel()
	env := map[string]string{}
	st := &app.State{Config: &config.Config{}}
	st.Getenv = func(name string) string { return env[name] }
	st.Locale = testhelpers.Locale(t, "en_US")
	assert.Nil(t, richtext.BlockEditor(st), "no editor set: bp's own text area")

	env["EDITOR"] = testhelpers.Editor(t, "b --> c")
	edit := richtext.BlockEditor(st)
	require.NotNil(t, edit)
	text, err := edit(t.Context(), "a --> b\n", "mmd")
	require.NoError(t, err)
	assert.Equal(t, "a --> b\nb --> c\n", text)

	env["EDITOR"] = ""
	st.Config.Editor = "no-such-editor-bp"
	_, err = richtext.BlockEditor(st)(t.Context(), "a", "mmd")
	require.ErrorContains(t, err, "no editor no-such-editor-bp")
}
