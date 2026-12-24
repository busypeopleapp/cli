package output_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

// opener is a view that opens a page, then quits.
type opener struct{ open tea.Cmd }

func (o opener) Init() tea.Cmd                       { return tea.Sequence(o.open, tea.Quit) }
func (o opener) Update(tea.Msg) (tea.Model, tea.Cmd) { return o, nil }
func (o opener) View() tea.View                      { return tea.NewView("") }

// closer is a terminal that calls done once it shows every one of texts.
type closer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	texts []string
	done  func()
}

func (c *closer) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err := c.buf.Write(b)
	shown := ansi.Strip(c.buf.String())
	if !slices.ContainsFunc(c.texts, func(s string) bool { return !strings.Contains(shown, s) }) {
		c.done()
	}
	return n, err
}

func (c *closer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return ansi.Strip(c.buf.String())
}

func TestOpenMarkdownPictures(t *testing.T) {
	t.Parallel()
	// run opens the page until it shows texts, and returns what it shows.
	run := func(pictures output.Pictures, texts ...string) string {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		out := &closer{texts: texts, done: cancel}
		p, err := output.New(out, output.Options{
			Terminal: true,
			Size:     func() (int, int, bool) { return 80, 24, true },
			Locale:   testhelpers.Locale(t, "en_US"),
			Profile:  colorprofile.TrueColor,
			Images: func() (images.Support, error) {
				return images.Support{Protocol: images.Blocks, CellWidth: 10, CellHeight: 20}, nil
			},
		})
		require.NoError(t, err)
		env := testhelpers.TUIEnv(t)
		env.Profile = colorprofile.TrueColor
		markdown := func(context.Context) (string, error) { return withPicture, nil }
		cmd := p.OpenMarkdown(ctx, env, "Page", markdown, []string{"x-busypeople:file:"}, pictures)
		_, err = tui.Env{Out: out, Profile: colorprofile.TrueColor, Width: 80, Height: 24}.Run(t.Context(), opener{cmd})
		require.NoError(t, err)
		return out.String()
	}

	var width int
	out := run(func(_ context.Context, _ string, w int) (image.Image, error) {
		width = w
		img := image.NewGray(image.Rect(0, 0, 40, 20)) // opaque
		return img, nil
	}, "After.", "▀")
	assert.Equal(t, 40, width, "{width=40}")
	assert.Contains(t, out, "After.")
	assert.Contains(t, out, "▀▀▀▀")
	assert.NotContains(t, out, "[image: shot.png]", "drawn in the pager")

	out = run(func(context.Context, string, int) (image.Image, error) { return nil, errors.New("gone") },
		"After.", "[image: shot.png]")
	assert.Contains(t, out, "[image: shot.png]", "a picture that can't be fetched")
}
