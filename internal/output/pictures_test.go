package output_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/output"
)

const withPicture = "Before.\n\n![shot.png](x-busypeople:file:h:w:1){width=40}\n\n" +
	"```\n![in code](x-busypeople:file:h:w:2)\n```\n\n![away](https://example.com/a.png)\n\nAfter.\n"

func TestMarkdownPictures(t *testing.T) {
	t.Parallel()
	blocks := func() (images.Support, error) {
		return images.Support{Protocol: images.Blocks, CellWidth: 10, CellHeight: 20}, nil
	}
	var asked []string
	pictures := func(_ context.Context, ref string, width int) (image.Image, error) {
		asked = append(asked, ref)
		assert.Equal(t, 40, width, "{width=40}: 4 cells of 10 pixels")
		return image.NewGray(image.Rect(0, 0, 400, 200)), nil
	}
	prefixes := []string{"x-busypeople:file:"}
	run := func(opts output.Options, pictures output.Pictures) string {
		var out bytes.Buffer
		opts.Profile = colorprofile.TrueColor
		opts.Size = func() (int, int, bool) { return 80, 24, true }
		p, err := output.New(&out, opts)
		require.NoError(t, err)
		require.NoError(t, p.MarkdownPictures(context.Background(), nil, withPicture, prefixes, pictures))
		return out.String()
	}

	out := run(output.Options{Terminal: true, Images: blocks}, pictures)
	assert.Equal(t, []string{"x-busypeople:file:h:w:1"}, asked, "neither in code, nor of another site")
	before, after, found := strings.Cut(out, "▀")
	require.True(t, found, out)
	assert.Contains(t, before, "Before.")
	assert.Contains(t, after, "After.")
	assert.Equal(t, 1, strings.Count(out, "\x1b[0m\n"), "4 cells of 10×20 px: 40×20 px, one row for a 2:1 picture")

	out = run(output.Options{Terminal: true, Images: blocks, NoImages: true}, pictures)
	assert.Contains(t, ansi.Strip(out), "[image: shot.png]")
	assert.NotContains(t, out, "▀")

	out = run(output.Options{Terminal: true, Images: blocks},
		func(context.Context, string, int) (image.Image, error) { return nil, errors.New("gone") })
	assert.Contains(t, ansi.Strip(out), "[image: shot.png]", "a picture that can't be fetched")

	out = run(output.Options{NonInteractive: true, Images: blocks}, pictures)
	assert.Equal(t, withPicture, out, "plain text prints the Markdown")
}

func TestMarkdownDiagrams(t *testing.T) {
	t.Parallel()
	blocks := func() (images.Support, error) {
		return images.Support{Protocol: images.Blocks, CellWidth: 10, CellHeight: 20}, nil
	}
	md := "Before.\n\n```mermaid\nflowchart LR\n  a --> b\n```\n\n$$\nx^2\n$$\n\n```go\nx := 1\n```\n\nAfter.\n"
	prefixes := []string{output.DiagramPrefix, output.MathPrefix}
	run := func(pictures output.Pictures) string {
		var out bytes.Buffer
		p, err := output.New(&out, output.Options{
			Terminal: true, Images: blocks, Profile: colorprofile.TrueColor,
			Size: func() (int, int, bool) { return 80, 24, true },
		})
		require.NoError(t, err)
		require.NoError(t, p.MarkdownPictures(context.Background(), nil, md, prefixes, pictures))
		return out.String()
	}

	var asked []string
	out := run(func(_ context.Context, ref string, _ int) (image.Image, error) {
		asked = append(asked, ref)
		return image.NewGray(image.Rect(0, 0, 40, 20)), nil
	})
	assert.Equal(t, []string{output.DiagramPrefix + "flowchart LR\n  a --> b", output.MathPrefix + "x^2"}, asked,
		"a Mermaid block and a math block, drawn from their source; other code stays code")
	assert.Equal(t, 8, strings.Count(out, "▀"), "both drawn, 4 cells of 10 px each")
	assert.NotContains(t, ansi.Strip(out), "flowchart")
	assert.Contains(t, ansi.Strip(out), "x := 1")

	out = run(func(context.Context, string, int) (image.Image, error) { return nil, errors.New("no renderer") })
	assert.Contains(t, ansi.Strip(out), "flowchart LR", "a diagram that can't be drawn shows its source")
	assert.Contains(t, ansi.Strip(out), "x^2")
}

func TestPiece(t *testing.T) {
	t.Parallel()
	blocks := func() (images.Support, error) {
		return images.Support{Protocol: images.Blocks, CellWidth: 10, CellHeight: 20}, nil
	}
	pictures := func(context.Context, string, int) (image.Image, error) {
		return image.NewGray(image.Rect(0, 0, 400, 200)), nil
	}
	p, err := output.New(&bytes.Buffer{}, output.Options{
		Terminal: true, Images: blocks, Profile: colorprofile.TrueColor,
		Size: func() (int, int, bool) { return 80, 24, true },
	})
	require.NoError(t, err)
	p.KeepBreaks()
	md := "One\ntwo\n\n![shot.png](x-busypeople:file:h:w:1){width=40}\n"
	prefixes := []string{"x-busypeople:file:"}

	lines, pics, err := p.Piece(context.Background(), md, 30, prefixes, pictures)
	require.NoError(t, err)
	require.Greater(t, len(lines), 2)
	assert.Equal(t, "One", strings.TrimSpace(ansi.Strip(lines[0])), "no blank line first")
	assert.Equal(t, "two", strings.TrimSpace(ansi.Strip(lines[1])), "line breaks are kept")
	require.Len(t, pics, 1)
	assert.Equal(t, len(lines), pics[0].Row+pics[0].Rows, "the picture ends the piece")
	for _, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 30)
	}

	lines, pics, err = p.Piece(context.Background(), md, 30, prefixes, nil)
	require.NoError(t, err)
	assert.Empty(t, pics)
	assert.Contains(t, ansi.Strip(strings.Join(lines, "\n")), "[image: shot.png]")
}
