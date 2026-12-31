package tui_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

func formEnv(t *testing.T, keys string) tui.Env {
	t.Helper()
	env := testhelpers.TUIEnv(t)
	env.In = strings.NewReader(keys)
	env.Out = &bytes.Buffer{}
	return env
}

func TestConfirm(t *testing.T) {
	t.Parallel()
	ok, err := tui.Confirm(t.Context(), formEnv(t, "y\r"), "Delete the task?", false)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = tui.Confirm(t.Context(), formEnv(t, "\r"), "Delete the task?", false)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestInput(t *testing.T) {
	t.Parallel()
	got, err := tui.Input(t.Context(), formEnv(t, "Write the notes\r"), "Title", "", nil)
	require.NoError(t, err)
	assert.Equal(t, "Write the notes", got)
}

func TestPick(t *testing.T) {
	t.Parallel()
	options := []tui.Option[string]{{Label: "Store", Value: "store"}, {Label: "Server", Value: "server"}}
	got, err := tui.Pick(t.Context(), formEnv(t, "j\r"), "Project", options)
	require.NoError(t, err)
	assert.Equal(t, "server", got)
	_, err = tui.Pick(t.Context(), formEnv(t, "\x1b"), "Project", []tui.Option[string]{})
	require.Error(t, err)
}

// The cursor starts on the current choice, the choices of several checked.
func TestChoices(t *testing.T) {
	t.Parallel()
	c := tui.Choices[string]{Title: "Project", Description: "Where", Options: []tui.Option[string]{
		{Label: "Store", Value: "store"}, {Label: "Server", Value: "server"}, {Label: "Site", Value: "site"},
	}}
	got, err := c.One(t.Context(), formEnv(t, "\r"), "server")
	require.NoError(t, err)
	assert.Equal(t, "server", got)
	many, err := c.Many(t.Context(), formEnv(t, "\r"), []string{"store", "site"})
	require.NoError(t, err)
	assert.Equal(t, []string{"store", "site"}, many)

	c.Search = true
	env := formEnv(t, "")
	env.In = testhelpers.Keys("ser", "\r", "\r")
	got, err = c.One(t.Context(), env, "store")
	require.NoError(t, err)
	assert.Equal(t, "server", got)
}

func TestPrint(t *testing.T) {
	t.Parallel()
	env := testhelpers.TUIEnv(t)
	var out bytes.Buffer
	env.Out = &out
	require.NoError(t, env.Print(env.Theme.Heading().Render("Name:")+" Ada"))
	assert.Equal(t, "\x1b[1mName:\x1b[m Ada\n", out.String(), "no color where there is none")
}

func TestForm(t *testing.T) {
	t.Parallel()
	var name, description, status string
	options := []tui.Option[string]{{Label: "To do", Value: ""}, {Label: "Doing", Value: "doing"}}
	env := formEnv(t, "")
	env.In = testhelpers.Keys("Write the notes", "\r", "Some text", "\r", "j", "\r")
	err := tui.Form(t.Context(), env, []tui.FormField{
		{Title: "Name", Value: &name, Required: true},
		{Title: "Description", Value: &description, Long: true},
		{Title: "Status", Value: &status, Options: options},
	})
	require.NoError(t, err)
	assert.Equal(t, "Write the notes", name)
	assert.Equal(t, "Some text", description)
	assert.Equal(t, "doing", status)
}

// Keys typed faster than the form moves reach the field they are for: here
// they all come at once, as pasted.
func TestFormFastKeys(t *testing.T) {
	t.Parallel()
	options := []tui.Option[string]{{Label: "To do", Value: ""}, {Label: "Doing", Value: "doing"}}
	for range 5 {
		var name, description, status string
		// Enter on the empty name is refused: what follows is still for it.
		err := tui.Form(t.Context(), formEnv(t, "\rNotes\rSome\x1b[Z!\r text\rj\rlate"), []tui.FormField{
			{Title: "Name", Value: &name, Required: true},
			{Title: "Description", Value: &description, Long: true},
			{Title: "Status", Value: &status, Options: options},
		})
		require.NoError(t, err)
		require.Equal(t, []string{"Notes!", "Some text", "doing"}, []string{name, description, status})
	}
}

// In a field of lines, Enter starts a line and Tab goes on, once the answer
// is right.
func TestFormLines(t *testing.T) {
	t.Parallel()
	var question, options string
	env := formEnv(t, "")
	env.In = testhelpers.Keys("Lunch?", "\r", "Pizza", "\t", "\r", "Soup", "\t")
	err := tui.Form(t.Context(), env, []tui.FormField{
		{Title: "Question", Value: &question, Required: true},
		{Title: "Options", Value: &options, Lines: true, Check: func(s string) error {
			if !strings.Contains(s, "\n") {
				return errors.New("two options")
			}
			return nil
		}},
	})
	require.NoError(t, err)
	assert.Equal(t, "Lunch?", question)
	assert.Equal(t, "Pizza\nSoup", options)
}

func TestFormEscQuits(t *testing.T) {
	t.Parallel()
	env := formEnv(t, "")
	env.In = testhelpers.Keys("Write", "\x1b")
	_, err := tui.Input(t.Context(), env, "Title", "", nil)
	require.ErrorIs(t, err, tui.ErrAborted)
}

func TestFormEscClearsFilter(t *testing.T) {
	t.Parallel()
	options := []tui.Option[string]{{Label: "Store", Value: "store"}, {Label: "Server", Value: "server"}}
	env := formEnv(t, "")
	env.In = testhelpers.Keys("/", "Se", "\x1b", "\r")
	got, err := tui.Pick(t.Context(), env, "Project", options)
	require.NoError(t, err, "esc clears the filter and leaves the form open")
	assert.Equal(t, "server", got, "the cursor stays on the option filtered")
}

func TestFormPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "reports"), 0o700))
	for _, name := range []string{"reports/q3-draft.pdf", "reports/q3-final.pdf", "reports/.q3-hidden", "notes.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), nil, 0o600))
	}
	ask := func(keys ...string) (string, string, error) {
		var out bytes.Buffer
		var path string
		env := testhelpers.TUIEnv(t)
		env.In, env.Out = testhelpers.Keys(keys...), &out
		err := tui.Form(t.Context(), env, []tui.FormField{{Title: "Path", Value: &path, Required: true, Path: true}})
		return path, out.String(), err
	}
	root := dir + string(filepath.Separator)

	reports := filepath.Join(dir, "reports")
	const back, up, down = "\x1b[Z", "\x1b[A", "\x1b[B"
	for _, c := range []struct {
		name string
		keys []string
		want string
	}{
		{"typed on", []string{root + "r", "\t", "\t", "f", "\t", "\r"}, "q3-final.pdf"},
		{"first match", []string{root + "r", "\t", "\t", "\t", "\r"}, "q3-draft.pdf"},
		{"next match", []string{root + "r", "\t", "\t", "\t", "\t", "\r"}, "q3-final.pdf"},
		{"back to the first", []string{root + "r", "\t", "\t", "\t", "\t", "\t", "\r"}, "q3-draft.pdf"},
		{"backwards", []string{root + "r", "\t", "\t", back, "\r"}, "q3-final.pdf"},
		{"down", []string{root + "reports/", down, down, "\r"}, "q3-final.pdf"},
		{"down then up", []string{root + "reports/", down, down, up, "\r"}, "q3-draft.pdf"},
		{"up from the last", []string{root + "reports/", up, "\r"}, "q3-final.pdf"},
		{"enter goes into a folder", []string{root, "\t", "\t", "\r", "\t", "\t", "\r"}, "q3-draft.pdf"},
		{"so does the separator", []string{root, "\t", "\t", "/", "q3-f", "\t", "\r"}, "q3-final.pdf"},
	} {
		path, out, err := ask(c.keys...)
		require.NoError(t, err, c.name)
		// Windows takes both separators, and keeps the one typed.
		assert.Equal(t, filepath.Join(reports, c.want), filepath.Clean(path), c.name)
		assert.NotContains(t, out, ".q3-hidden")
	}

	// A folder and a missing file are refused: the form stays open.
	_, out, err := ask(root, "\r", "\x1b")
	require.ErrorIs(t, err, tui.ErrAborted)
	assert.Contains(t, out, "folder")
	_, _, err = ask(root+"nothing", "\r", "\x1b")
	require.ErrorIs(t, err, tui.ErrAborted)
}

func TestExpandHome(t *testing.T) {
	t.Parallel()
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	assert.Equal(t, home, tui.ExpandHome("~"))
	assert.Equal(t, home+"/a.txt", tui.ExpandHome("~/a.txt"))
	for _, path := range []string{"", "/a", "~bob/a", "a~/b"} {
		assert.Equal(t, path, tui.ExpandHome(path))
	}
}
