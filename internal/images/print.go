package images

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/iterm2"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/charmbracelet/x/ansi/sixel"
	"golang.org/x/image/draw"

	_ "golang.org/x/image/webp" // WebP pictures, decoded by image.Decode.
	_ "image/gif"               // GIF pictures, decoded by image.Decode.
	_ "image/jpeg"              // JPEG pictures, decoded by image.Decode.
)

// The cell size assumed when the terminal didn't give its own.
const (
	DefaultCellWidth  = 10
	DefaultCellHeight = 20
)

// opaque is the least alpha of a pixel drawn with half-blocks, which
// can't be half transparent.
const opaque = 128

// ErrEmpty is a picture without pixels.
var ErrEmpty = errors.New("the picture is empty")

// Decode reads a PNG, JPEG, GIF (its first frame) or WebP picture.
func Decode(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to read the picture: %w", err)
	}
	if img.Bounds().Empty() {
		return nil, ErrEmpty
	}
	return img, nil
}

// Box is the size in cells s draws img in, at most maxCols wide (and
// never wider than the picture, so that small pictures are not enlarged),
// keeping its proportions.
func (s Support) Box(img image.Image, maxCols int) (int, int) {
	cw, ch := s.Cells()
	b := img.Bounds()
	cols := max(1, min(maxCols, (b.Dx()+cw-1)/cw))
	rows := max(1, (cols*cw*b.Dy()+b.Dx()*ch/2)/(b.Dx()*ch))
	return cols, rows
}

// Cells is the cell size in pixels, width then height: the terminal's, or
// the default one when it didn't give it.
func (s Support) Cells() (int, int) {
	if s.CellWidth <= 0 || s.CellHeight <= 0 {
		return DefaultCellWidth, DefaultCellHeight
	}
	return s.CellWidth, s.CellHeight
}

// Encode returns what draws img at the cursor in a box of cols×rows cells
// with s's protocol, leaving the cursor at the start of the line below it.
// Blocks draws it with half-blocks in 24-bit color.
func (s Support) Encode(img image.Image, cols, rows int) (string, error) {
	cw, ch := s.Cells()
	switch s.Protocol {
	case Kitty:
		return kittyImage(img, cols, rows)
	case ITerm:
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return "", fmt.Errorf("failed to encode the picture: %w", err)
		}
		return ansi.ITerm2(iterm2.File{
			Size: int64(buf.Len()), Inline: true,
			Width: iterm2.Cells(cols), Height: iterm2.Cells(rows),
			Content: []byte(base64.StdEncoding.EncodeToString(buf.Bytes())),
		}) + "\n", nil
	case Sixel:
		var buf bytes.Buffer
		if err := (&sixel.Encoder{}).Encode(&buf, scale(img, cols*cw, rows*ch)); err != nil {
			return "", fmt.Errorf("failed to encode the picture: %w", err)
		}
		return ansi.SixelGraphics(0, 1, 0, buf.Bytes()) + "\n", nil
	case Auto, Blocks:
	}
	return halfBlocks(scale(img, cols, rows*2)), nil
}

// kittyImage sends img as PNG in chunks, and shows it in cols×rows cells.
func kittyImage(img image.Image, cols, rows int) (string, error) {
	var buf bytes.Buffer
	if err := (&kitty.Encoder{Format: kitty.PNG}).Encode(&buf, img); err != nil {
		return "", fmt.Errorf("failed to encode the picture: %w", err)
	}
	data := base64.StdEncoding.EncodeToString(buf.Bytes())
	var b strings.Builder
	for i := 0; i < len(data); i += kitty.MaxChunkSize {
		end := min(i+kitty.MaxChunkSize, len(data))
		more := 0
		if end < len(data) {
			more = 1
		}
		var opts []string
		if i == 0 {
			opts = []string{"a=T", "f=100", "q=2", fmt.Sprintf("c=%d", cols), fmt.Sprintf("r=%d", rows)}
		}
		opts = append(opts, fmt.Sprintf("m=%d", more))
		b.WriteString(ansi.KittyGraphics([]byte(data[i:end]), opts...))
	}
	b.WriteString("\n")
	return b.String(), nil
}

// scale resizes img to w×h pixels.
func scale(img image.Image, w, h int) image.Image {
	dst := image.NewNRGBA(image.Rect(0, 0, max(1, w), max(1, h)))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	return dst
}

// nrgba is c in non-premultiplied 8-bit RGBA.
func nrgba(c color.Color) color.NRGBA {
	n, _ := color.NRGBAModel.Convert(c).(color.NRGBA)
	return n
}

// halfBlocks draws img with ▀, each cell two pixels: the top one in the
// foreground, the bottom one in the background. Transparent pixels show
// the terminal's background.
func halfBlocks(img image.Image) string {
	var b strings.Builder
	bo := img.Bounds()
	for y := bo.Min.Y; y < bo.Max.Y; y += 2 {
		for x := bo.Min.X; x < bo.Max.X; x++ {
			t, u := nrgba(img.At(x, y)), nrgba(img.At(x, y+1))
			switch top, bottom := t.A >= opaque, u.A >= opaque; {
			case top && bottom:
				fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", t.R, t.G, t.B, u.R, u.G, u.B)
			case top:
				fmt.Fprintf(&b, "\x1b[0;38;2;%d;%d;%dm▀", t.R, t.G, t.B)
			case bottom:
				fmt.Fprintf(&b, "\x1b[0;38;2;%d;%d;%dm▄", u.R, u.G, u.B)
			default:
				b.WriteString("\x1b[0m ")
			}
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String()
}
