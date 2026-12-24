package images_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/images"
)

func TestDecode(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 4, 2))))
	img, err := images.Decode(buf.Bytes())
	require.NoError(t, err)
	assert.Equal(t, 4, img.Bounds().Dx())
	_, err = images.Decode([]byte("not a picture"))
	require.Error(t, err)
}

func TestBox(t *testing.T) {
	t.Parallel()
	s := images.Support{Protocol: images.Kitty, CellWidth: 10, CellHeight: 20}
	wide := image.NewNRGBA(image.Rect(0, 0, 1000, 500))
	cols, rows := s.Box(wide, 60)
	assert.Equal(t, [2]int{60, 15}, [2]int{cols, rows}, "60 cells of 10 px: 600×300 px, 15 rows of 20")
	cols, rows = s.Box(image.NewNRGBA(image.Rect(0, 0, 40, 40)), 60)
	assert.Equal(t, [2]int{4, 2}, [2]int{cols, rows}, "a small picture is not enlarged")
	cols, rows = images.Support{}.Box(wide, 60)
	assert.Equal(t, [2]int{60, 15}, [2]int{cols, rows}, "the default cell size")
}

func TestEncode(t *testing.T) {
	t.Parallel()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		img.Set(i%4, i/4, color.NRGBA{R: 255, A: 255})
	}
	for _, tt := range []struct {
		protocol images.Protocol
		prefix   string
	}{
		{images.Kitty, "\x1b_G"},
		{images.ITerm, "\x1b]1337;File="},
		{images.Sixel, "\x1bP"},
		{images.Blocks, "\x1b[38;2;255;0;0;48;2;"},
	} {
		t.Run(string(tt.protocol), func(t *testing.T) {
			t.Parallel()
			s := images.Support{Protocol: tt.protocol, CellWidth: 2, CellHeight: 4}
			out, err := s.Encode(img, 2, 1)
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(out, tt.prefix), "%q", out)
			assert.True(t, strings.HasSuffix(out, "\n"))
		})
	}
}

func TestEncodeTransparent(t *testing.T) {
	t.Parallel()
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	img.Set(1, 1, color.NRGBA{G: 255, A: 255})
	out, err := images.Support{Protocol: images.Blocks}.Encode(img, 3, 1)
	require.NoError(t, err)
	assert.Equal(t, "\x1b[0;38;2;255;0;0m▀\x1b[0;38;2;0;255;0m▄\x1b[0m \x1b[0m\n", out)
}
