package output_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestDim(t *testing.T) {
	t.Parallel()
	text := "Before " + output.Dim(`Done \*well\*, thanks`, " (disabled)") + " after"
	const noted, faint = "Before Done *well*, thanks (disabled) after", "\x1b[2;"
	for name, c := range map[string]struct {
		opts   output.Options
		width  int
		dimmed bool
	}{
		"plain":     {},
		"no colors": {opts: output.Options{Terminal: true, Profile: colorprofile.TrueColor, NoColor: true}},
		"ascii":     {opts: output.Options{Terminal: true, Profile: colorprofile.ASCII}},
		"colors":    {opts: output.Options{Terminal: true, Profile: colorprofile.TrueColor}, dimmed: true},
		"wrapped":   {opts: output.Options{Terminal: true, Profile: colorprofile.TrueColor}, width: 16, dimmed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if c.width > 0 {
				c.opts.Size = func() (int, int, bool) { return c.width, 40, true }
			}
			var out bytes.Buffer
			p, err := output.New(&out, c.opts)
			require.NoError(t, err)
			require.NoError(t, p.Markdown(t.Context(), nil, text))
			assert.False(t, strings.ContainsAny(out.String(), "\x0e\x0f"), "no mark is left")
			shown := strings.ReplaceAll(strings.Join(strings.Fields(ansi.Strip(out.String())), " "), `\*`, "*")
			if !c.dimmed {
				assert.Equal(t, noted, shown)
				return
			}
			assert.Equal(t, "Before Done *well*, thanks after", shown)
			before, dimmed, found := strings.Cut(out.String(), faint)
			require.True(t, found, "%q", out.String())
			assert.Contains(t, before, "Before")
			assert.Contains(t, dimmed, "Done")
			if c.width > 0 {
				for line := range strings.Lines(ansi.Strip(out.String())) {
					assert.LessOrEqual(t, ansi.StringWidth(line), c.width)
				}
			}
		})
	}
}

// The reader dims nothing: it gets the note.
func TestDimReader(t *testing.T) {
	t.Parallel()
	read := ""
	p, err := output.New(&bytes.Buffer{}, output.Options{
		Terminal: true,
		Profile:  colorprofile.TrueColor,
		Stdin:    strings.NewReader(""),
		Locale:   testhelpers.Locale(t, "en_US"),
		Size:     func() (int, int, bool) { return 80, 3, true },
		Reader: func(_ context.Context, r output.Reading) error {
			raw, err := os.ReadFile(r.Path)
			read = string(raw)
			return err
		},
	})
	require.NoError(t, err)
	require.NoError(t, p.Markdown(t.Context(), nil, "a\n\nb\n\n"+output.Dim("Done", " (disabled)")))
	assert.Contains(t, read, "Done (disabled)")
	assert.NotContains(t, read, "\x0e")
}
