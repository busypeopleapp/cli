package output_test

import (
	"bytes"
	"context"
	"image"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/images"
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

// A block is dimmed to its end, whatever styles it holds, and nothing after.
func TestDimBlock(t *testing.T) {
	t.Parallel()
	block := "**Ana** · 7\n\n# Title\n\n~~Asked~~ *by* **Ana**, `code` [site](https://example.com) end\n\n" +
		"- one\n- two\n\n> quote\n\n```go\nx := 1\n```\n\n" + output.Dim("Done", " (disabled)")
	text := "Before\n\n" + output.DimBlock(block) + "\n\nBetween\n\n" + output.DimBlock("Alone") + "\n\n**After**"
	plain := strings.ReplaceAll("Before\n\n"+block+"\n\nBetween\n\nAlone\n\n**After**",
		output.Dim("Done", " (disabled)"), "Done (disabled)")
	render := func(opts output.Options, markdown string) string {
		var out bytes.Buffer
		opts.Profile = colorprofile.TrueColor
		p, err := output.New(&out, opts)
		require.NoError(t, err)
		require.NoError(t, p.Markdown(t.Context(), nil, markdown))
		return out.String()
	}
	assert.Equal(t, plain+"\n", render(output.Options{}, text), "plain text")
	assert.Equal(t, plain, output.Undim(text))
	noColor := output.Options{Terminal: true, NoColor: true}
	assert.Equal(t, render(noColor, plain), render(noColor, text), "no colors")

	out := render(output.Options{Terminal: true}, text)
	assert.Equal(t, ansi.Strip(render(output.Options{Terminal: true}, plain)), ansi.Strip(out), "the same text")
	assert.False(t, strings.ContainsAny(out, "\x0e\x0f\x1c\x1d"), "no mark is left")
	inside := false
	for line := range strings.Lines(out) {
		shown := strings.TrimSpace(ansi.Strip(line))
		switch shown {
		case "":
			continue
		case "Before", "Between", "After":
			inside = false
			assert.NotContains(t, line, "\x1b[2;", shown)
			continue
		}
		inside = true
		assertDim(t, line)
	}
	assert.False(t, inside)
	assert.Regexp(t, "\x1b\\[2;[0-9;]*;9mAsked", out, "struck out")
	assert.Regexp(t, "\x1b\\[2;[0-9;]*;3mby", out, "italic")
	assert.Regexp(t, "\x1b\\[2;[0-9;]*;4m\x1b]8;[^\a]*\ahttps://example.com", out, "underlined")

	assert.NotContains(t, render(output.Options{Terminal: true}, "\x1c\n\nNo end"), "\x1b[2;")
}

// assertDim checks that all the text of a line is dim, and none is bold.
func assertDim(t *testing.T, line string) {
	t.Helper()
	dim := false
	for rest := strings.TrimSuffix(line, "\n"); rest != ""; {
		if !strings.HasPrefix(rest, "\x1b[") {
			text, next, _ := strings.Cut(rest, "\x1b[")
			assert.True(t, dim || text == "", "%q is not dim in %q", text, line)
			if rest = ""; next != "" {
				rest = "\x1b[" + next
			}
			continue
		}
		params, next, _ := strings.Cut(rest[len("\x1b["):], "m")
		dim, rest = strings.HasPrefix(params, "2;"), next
	}
}

// A picture doesn't end the block around it, and its text is dimmed too.
func TestDimBlockPictures(t *testing.T) {
	t.Parallel()
	const picture = "![shot.png](x-busypeople:file:h:w:1)"
	text := output.DimBlock("One\n\n"+picture+"\n\nTwo\n\n"+picture) + "\n\nThree\n"
	blocks := func() (images.Support, error) {
		return images.Support{Protocol: images.Blocks, CellWidth: 10, CellHeight: 20}, nil
	}
	for name, drawn := range map[string]bool{"drawn": true, "as text": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, err := output.New(&bytes.Buffer{}, output.Options{
				Terminal: true, Images: blocks, Profile: colorprofile.TrueColor,
			})
			require.NoError(t, err)
			var pictures output.Pictures
			if drawn {
				pictures = func(context.Context, string, int) (image.Image, error) {
					return image.NewGray(image.Rect(0, 0, 40, 20)), nil
				}
			}
			lines, pics, err := p.Piece(t.Context(), text, 40, []string{"x-busypeople:file:"}, pictures)
			require.NoError(t, err)
			assert.Equal(t, drawn, len(pics) == 2)
			dimmed := 0
			for _, line := range lines {
				assert.False(t, strings.ContainsAny(line, "\x1c\x1d"))
				switch shown := strings.TrimSpace(ansi.Strip(line)); shown {
				case "":
				case "Three":
					assert.NotContains(t, line, "\x1b[2;")
				default:
					dimmed++
					assertDim(t, line)
				}
			}
			assert.Equal(t, map[bool]int{true: 2, false: 4}[drawn], dimmed)
		})
	}
}

func TestDimLine(t *testing.T) {
	t.Parallel()
	const line = " \x1b[1;38;2;4;9;3mAcme\x1b[m  \x1b[4:3mnow\x1b[24m · \x1b[48;5;9m7\x1b[0m"
	for noColor, want := range map[bool]string{true: line, false: ""} {
		p, err := output.New(&bytes.Buffer{}, output.Options{
			Terminal: true, Profile: colorprofile.TrueColor, NoColor: noColor,
		})
		require.NoError(t, err)
		got := p.DimLine(line)
		if noColor {
			assert.Equal(t, want, got)
			continue
		}
		assertDim(t, got)
		assert.Equal(t, ansi.Strip(line), ansi.Strip(got))
		assert.Equal(t, 1, strings.Count(got, ";4m"), "only what was underlined: %q", got)
		assert.NotContains(t, got, ";9m", "a part of a color is no style: %q", got)
	}
}

// The reader renders the text itself: it dims the blocks once it did.
func TestDimBlockReader(t *testing.T) {
	t.Parallel()
	p, err := output.New(&bytes.Buffer{}, output.Options{
		Terminal: true,
		Profile:  colorprofile.TrueColor,
		Stdin:    strings.NewReader(""),
		Locale:   testhelpers.Locale(t, "en_US"),
		Size:     func() (int, int, bool) { return 80, 3, true },
		Reader: func(_ context.Context, r output.Reading) error {
			raw, err := os.ReadFile(r.Path)
			require.NoError(t, err)
			shown := r.Restyle(string(raw))
			assert.False(t, strings.ContainsAny(shown, "\x1c\x1d"))
			lines := strings.Split(strings.TrimSpace(shown), "\n")
			require.Len(t, lines, 5)
			assert.Equal(t, "a", lines[0])
			assertDim(t, lines[2])
			assert.Equal(t, "c", lines[4])
			return nil
		},
	})
	require.NoError(t, err)
	require.NoError(t, p.Markdown(t.Context(), nil, "a\n\n"+output.DimBlock("b")+"\n\nc"))
}
