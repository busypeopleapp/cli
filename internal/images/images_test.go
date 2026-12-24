package images_test

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestParseProtocol(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"", "kitty", "iterm", "sixel", "blocks"} {
		p, err := images.ParseProtocol(name)
		require.NoError(t, err)
		assert.Equal(t, images.Protocol(name), p)
	}
	_, err := images.ParseProtocol("iterm2")
	require.ErrorIs(t, err, images.ErrInvalidProtocol)
	assert.Equal(t, tea.ImageProtocolITerm2, images.ITerm.Tea())
	assert.Equal(t, tea.ImageProtocolAuto, images.Auto.Tea())
}

func TestEnviron(t *testing.T) {
	t.Parallel()
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }

	// iTerm2 itself, and ssh from it: LC_TERMINAL stays.
	assert.Contains(t, images.Environ(env(map[string]string{
		"TERM_PROGRAM": "iTerm.app", "LC_TERMINAL": "iTerm2",
	})), "LC_TERMINAL=iTerm2")
	assert.Contains(t, images.Environ(env(map[string]string{"LC_TERMINAL": "iTerm2"})), "LC_TERMINAL=iTerm2")

	// VS Code started from iTerm2: stale.
	got := images.Environ(env(map[string]string{
		"TERM": "xterm-256color", "TERM_PROGRAM": "vscode", "LC_TERMINAL": "iTerm2", "LC_TERMINAL_VERSION": "3.7.9",
		"HOME": "/home/me",
	}))
	assert.Equal(t, []string{"TERM=xterm-256color", "TERM_PROGRAM=vscode"}, got)
	assert.NotNil(t, images.Environ(env(nil)), "an empty environment, not the process's")
}

func TestDetect(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		env    map[string]string
		term   testhelpers.Terminal
		forced images.Protocol
		want   images.Support
	}{
		{
			name: "kitty", env: map[string]string{"TERM": "xterm-kitty"},
			term: testhelpers.Terminal{Kitty: true, Name: "kitty(0.40.1)", Attributes: "62;22", CellWidth: 9, CellHeight: 18},
			want: images.Support{Protocol: images.Kitty, CellWidth: 9, CellHeight: 18},
		},
		{
			name: "iTerm2", env: map[string]string{"TERM_PROGRAM": "iTerm.app", "LC_TERMINAL": "iTerm2"},
			term: testhelpers.Terminal{Name: "iTerm2 3.7.9", Attributes: "62;4", CellWidth: 7, CellHeight: 14},
			want: images.Support{Protocol: images.ITerm, CellWidth: 7, CellHeight: 14},
		},
		{
			name: "foot", env: map[string]string{"TERM": "foot"},
			term: testhelpers.Terminal{Name: "foot(1.20.2)", Attributes: "62;4;22", CellWidth: 9, CellHeight: 18},
			want: images.Support{Protocol: images.Sixel, CellWidth: 9, CellHeight: 18},
		},
		{
			name: "VS Code with images", env: map[string]string{"TERM_PROGRAM": "vscode"},
			term: testhelpers.Terminal{Name: "xterm.js(5.6.0)", Attributes: "1;2;4", CellWidth: 7, CellHeight: 14},
			want: images.Support{Protocol: images.ITerm, CellWidth: 7, CellHeight: 14},
		},
		{
			name: "VS Code without images, started from iTerm2",
			env:  map[string]string{"TERM_PROGRAM": "vscode", "LC_TERMINAL": "iTerm2"},
			term: testhelpers.Terminal{Name: "xterm.js(5.6.0)", Attributes: "1;2", CellWidth: 7, CellHeight: 14},
			want: images.Support{Protocol: images.Blocks, CellWidth: 7, CellHeight: 14},
		},
		{
			name: "forced", env: map[string]string{"TERM_PROGRAM": "vscode"}, forced: images.Sixel,
			term: testhelpers.Terminal{Attributes: "1;2", CellWidth: 7, CellHeight: 14},
			want: images.Support{Protocol: images.Sixel, CellWidth: 7, CellHeight: 14, Forced: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			term := testhelpers.NewFakeTerminal(t, tc.term)
			got, err := images.Detect(t.Context(), images.Terminal{
				In: term.In, Out: term.Out, Getenv: func(k string) string { return tc.env[k] },
				Profile: colorprofile.TrueColor, Forced: tc.forced,
			})
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestDetectSilent(t *testing.T) {
	t.Parallel()
	term := testhelpers.NewFakeTerminal(t, testhelpers.Terminal{})
	start := time.Now()
	got, err := images.Detect(t.Context(), images.Terminal{
		In: term.In, Out: term.Out, Getenv: func(string) string { return "" }, Profile: colorprofile.TrueColor,
	})
	require.NoError(t, err)
	assert.Equal(t, images.Blocks, got.Protocol)
	assert.Less(t, time.Since(start), 3*time.Second)
}
