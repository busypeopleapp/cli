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
	"busypeople.tech/cli/internal/testhelpers"
)

func TestListPictures(t *testing.T) {
	t.Parallel()
	run := func(opts output.Options) string {
		var out bytes.Buffer
		opts.Profile = colorprofile.TrueColor
		opts.Size = func() (int, int, bool) { return 24, 40, true }
		opts.Locale = testhelpers.Locale(t, "en_US")
		if opts.Images == nil {
			opts.Images = func() (images.Support, error) {
				return images.Support{Protocol: images.Blocks, CellWidth: 10, CellHeight: 20}, nil
			}
		}
		p, err := output.New(&out, opts)
		require.NoError(t, err)
		w := p.List("CODE", "BY", "PICTURE").Pictures(2,
			func(_ context.Context, ref string, width int) (image.Image, error) {
				assert.Equal(t, 80, width, "8 cells of 10 pixels")
				if ref == "gone" {
					return nil, errors.New("gone")
				}
				return image.NewGray(image.Rect(0, 0, 128, 128)), nil
			})
		require.NoError(t, w.Add(nil, "party", "Ada", "file-1"))
		require.NoError(t, w.Add(nil, "a-longer-shortcode", "Grace", "gone"))
		require.NoError(t, w.Close(t.Context()))
		return out.String()
	}

	out := run(output.Options{Terminal: true})
	assert.Equal(t, 8*4, strings.Count(out, "▀"), "one picture of 8 cells by 4")
	lines := strings.Split(ansi.Strip(out), "\n")
	assert.Equal(t, "PICTURE   CODE", strings.TrimRight(lines[0], " …"))
	assert.Contains(t, out, "\x1b[3A\x1b[10Cparty", "beside the picture")
	assert.Contains(t, out, "a-longer-shor…", "cut to the terminal")
	assert.NotContains(t, out, "file-1")

	for name, opts := range map[string]output.Options{
		"--no-images": {Terminal: true, NoImages: true},
		"no answer":   {Terminal: true, Images: func() (images.Support, error) { return images.Support{}, images.ErrNoAnswer }},
		"plain":       {NonInteractive: true},
	} {
		out = run(opts)
		assert.NotContains(t, out, "▀", name)
		assert.Contains(t, out, "file-1", name)
	}
}
