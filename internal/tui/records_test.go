package tui_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

// typist is a terminal whose user types each key once the text before it
// shows.
type typist struct {
	mu    sync.Mutex
	shown bytes.Buffer
	steps []step
	keys  *os.File
}

type step struct{ text, key string }

func (y *typist) Write(b []byte) (int, error) {
	y.mu.Lock()
	defer y.mu.Unlock()
	n, err := y.shown.Write(b)
	if len(y.steps) > 0 && strings.Contains(ansi.Strip(y.shown.String()), y.steps[0].text) {
		key := y.steps[0].key
		y.steps = y.steps[1:]
		y.shown.Reset()
		_, _ = io.WriteString(y.keys, key)
	}
	return n, err
}

// show opens r on items for a user who types steps, and returns the steps
// left.
func show(t *testing.T, r tui.Records[string], items []string, steps ...step) []step {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("reading a pipe can't be stopped on Windows")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// A pipe of the system: a view that hands the terminal over stops
	// reading it, which an io.Pipe can't.
	in, keys, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _, _ = in.Close(), keys.Close() }()
	terminal := &typist{steps: steps, keys: keys}
	env := testhelpers.TUIEnv(t)
	env.In, env.Out = in, terminal
	require.NoError(t, r.Show(ctx, env, items))
	terminal.mu.Lock()
	defer terminal.mu.Unlock()
	return terminal.steps
}

func TestRecords(t *testing.T) {
	t.Parallel()
	items := []string{"apple", "banana"}
	var done []string
	r := tui.Records[string]{
		Title: "Fruits", Columns: []string{"NAME"},
		Row:  func(item string) []string { return []string{item} },
		List: func(context.Context) ([]string, error) { return items, nil },
		Actions: []tui.RecordAction[string]{
			{Key: "enter", Help: "eat", Run: func(_ context.Context, _ tui.Env, item string) (string, error) {
				done = append(done, item)
				items = nil
				return "ate it", nil
			}},
			{Key: "x", Help: "explode", Run: func(context.Context, tui.Env, string) (string, error) {
				return "", errors.New("it broke")
			}},
			{Key: "l", Help: "leave", Run: func(_ context.Context, _ tui.Env, item string) (string, error) {
				done = append(done, "left "+item)
				return "never said", tui.ErrAborted
			}},
			{Key: "b", Help: "bananas only", Enabled: func(item string) bool { return item == "banana" }},
			{Key: "n", Help: "new", Always: true, Run: func(_ context.Context, _ tui.Env, item string) (string, error) {
				assert.Empty(t, item, "no item is shown")
				items = []string{"cherry"}
				return "grew one", nil
			}},
		},
	}
	left := show(t, r, items,
		step{"apple", "x"}, step{"it broke", "l"}, step{"Fruits", "\r"}, step{"ate it", "n"}, step{"cherry", "q"})
	assert.Empty(t, left)
	assert.Equal(t, []string{"left apple", "apple"}, done)
}

func TestRecordsOpen(t *testing.T) {
	t.Parallel()
	var opened []string
	r := tui.Records[string]{
		Columns: []string{"NAME"}, Row: func(item string) []string { return []string{item} },
		Open: func(item string) tea.Cmd {
			opened = append(opened, item)
			return tea.Quit
		},
	}
	assert.Empty(t, show(t, r, []string{"apple", "banana"}, step{"banana", "\r"}))
	assert.Equal(t, []string{"apple"}, opened)
}
