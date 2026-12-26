package licences_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	command "busypeople.tech/cli/internal/commands/licences"
	"busypeople.tech/cli/internal/licences"
	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

func licence(name, id string) licences.Licence {
	return licences.Licence{Name: name, Version: "v1.0.0", Licence: id, Text: "The *text* of " + id}
}

// browser is the view of three packages of bp, before the server's list,
// which load gives.
func browser(t *testing.T, server []licences.Licence, err error) (*command.Browser, func()) {
	t.Helper()
	b := command.NewBrowser(t.Context(), testhelpers.TUIEnv(t),
		licences.List{Origin: licences.CLI, Licences: []licences.Licence{
			licence("cobra", "MIT AND ISC"), licence("React", "MIT"), licence("squid", "Apache-2.0"),
		}},
		func(context.Context) (licences.List, error) {
			return licences.List{Origin: licences.Server, Licences: server}, err
		})
	return b, func() { b.View.Update(b.View.Init()()) }
}

func keys(b *command.Browser, list ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range list {
		msg := tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		switch {
		case strings.HasPrefix(k, "ctrl+"):
			msg = tea.KeyPressMsg{Code: rune(k[5]), Mod: tea.ModCtrl}
		case k == "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case k == "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case k == "backspace":
			msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
		}
		_, cmd = b.View.Update(msg)
	}
	return cmd
}

func titles(b *command.Browser) string {
	var out []string
	for _, item := range b.View.Items() {
		name, _, _ := strings.Cut(item.Title, " ")
		out = append(out, name)
	}
	return strings.Join(out, " ")
}

func screen(b *command.Browser) string { return ansi.Strip(b.View.View().Content) }

func TestViewSearch(t *testing.T) {
	t.Parallel()
	b, load := browser(t, []licences.Licence{licence("React", "MIT"), licence("pgx", "MIT")}, nil)
	assert.Equal(t, "cobra React squid", titles(b), "bp's own before the server answers")
	assert.Contains(t, screen(b), "Reading the server's packages…")
	keys(b, "down")
	load()
	assert.Equal(t, "cobra pgx React squid", titles(b))
	at, _ := b.View.Selected()
	assert.Equal(t, 2, at, "the cursor stays on React")
	assert.NotContains(t, screen(b), "Reading")
	assert.Contains(t, screen(b), "React v1.0.0  MIT · bp, server")
	assert.Contains(t, screen(b), "4 packages")

	keys(b, "q")
	assert.Equal(t, "squid", titles(b), "letters are searched, at once")
	keys(b, "x")
	assert.Empty(t, titles(b))
	assert.Contains(t, screen(b), "No package matches")
	assert.Contains(t, screen(b), "0 packages")
	keys(b, "backspace", "backspace", "I", "s", "c")
	assert.Equal(t, "cobra", titles(b), "in the license too, whatever the case")
	assert.Contains(t, screen(b), "1 package ")
}

func TestViewToggles(t *testing.T) {
	t.Parallel()
	b, load := browser(t, []licences.Licence{licence("React", "MIT"), licence("pgx", "MIT")}, nil)
	load()
	assert.Contains(t, screen(b), "[x] bp ctrl+x   [x] server ctrl+s   All licenses ctrl+l")
	keys(b, "ctrl+x")
	assert.Equal(t, "pgx React", titles(b))
	assert.Contains(t, screen(b), "[ ] bp")
	keys(b, "ctrl+s")
	assert.Empty(t, titles(b))
	assert.Contains(t, screen(b), "Nothing to show: turn on bp (ctrl+x) or the server (ctrl+s).")
	keys(b, "ctrl+x")
	assert.Equal(t, "cobra React squid", titles(b))
}

func TestViewLicences(t *testing.T) {
	t.Parallel()
	b, load := browser(t, []licences.Licence{licence("pgx", "MIT")}, nil)
	load()
	assert.NotNil(t, keys(b, "ctrl+l"), "asks which")
	b.View.Update(b.Show("ISC", "Apache-2.0"))
	assert.Equal(t, "cobra squid", titles(b), "one is enough")
	assert.Contains(t, screen(b), "ISC, Apache-2.0 ctrl+l")
	keys(b, "ctrl+x")
	assert.Empty(t, titles(b))
	keys(b, "ctrl+x")
	b.View.Update(b.Show("ISC", "Apache-2.0", "MIT"))
	assert.Contains(t, screen(b), "3 licenses ctrl+l")
	b.View.Update(b.Show())
	assert.Equal(t, "cobra pgx React squid", titles(b))
}

func TestViewServerFails(t *testing.T) {
	t.Parallel()
	b, load := browser(t, nil, errors.New("failed to reach a server whose reason is much longer than one line of "+
		"the terminal, up to the end"))
	load()
	assert.Contains(t, screen(b), "The server's packages are missing: failed to reach")
	assert.Contains(t, screen(b), "up to the end", "on several lines")
	assert.Equal(t, "cobra React squid", titles(b))
	assert.LessOrEqual(t, strings.Count(screen(b), "\n"), 23)
}

func TestViewOpens(t *testing.T) {
	t.Parallel()
	b, load := browser(t, nil, nil)
	load()
	keys(b, "a", "down")
	b.View.Update(b.Show("MIT", "Apache-2.0"))
	before := screen(b)
	assert.NotNil(t, keys(b, "enter"), "hands the terminal to the pager")
	assert.Equal(t, before, screen(b), "and finds the search, the filters and the cursor again")
	at, _ := b.View.Selected()
	assert.Equal(t, 1, at)

	l := licences.Listed{Licence: licence("React", "MIT"), Origins: []licences.Origin{licences.CLI, licences.Server}}
	l.Source, l.Modification = "https://example.com/react", "Smaller."
	l.Text = "# Not *Markdown*\n\n  1. kept\n\n" + strings.Repeat("long ", 30) + "last\n"
	env := testhelpers.TUIEnv(t)
	page := ansi.Strip(command.Page(env, l))
	assert.True(t, strings.HasSuffix(page, "\n\n"+l.Text), page)
	for _, want := range []string{"React", "v1.0.0", "MIT", "bp, server", "Smaller.", "https://example.com/react"} {
		assert.Contains(t, page, want)
	}
	assert.Contains(t, ansi.Strip(tui.NewPager(env, "React", page).Wrap().View().Content), "last", "long lines wrap")
	l.Source = "javascript:alert(1)"
	assert.NotContains(t, command.Page(env, l), "javascript")
}

// The view as a program: it loads the server's list by itself, and esc quits.
func TestViewRuns(t *testing.T) {
	t.Parallel()
	b, _ := browser(t, []licences.Licence{licence("pgx", "MIT")}, nil)
	tm := teatest.NewTestModel(t, b.View, teatest.WithInitialTermSize(80, 24))
	teatest.WaitFor(t, tm.Output(), func(out []byte) bool { return strings.Contains(string(out), "pgx") })
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	final, ok := tm.FinalModel(t).(*tui.Finder)
	require.True(t, ok)
	assert.Len(t, final.Items(), 4)
}
