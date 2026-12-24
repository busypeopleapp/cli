package ui

import (
	"bytes"
	"encoding/base64"
	"hash/fnv"
	"image"
	"image/png"
	"os"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/glow/v3/utils"
	"github.com/charmbracelet/log"
	xansi "github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// viewImage is an image of the document drawn by Bubble Tea ([tea.Image]),
// for the terminals without kitty's Unicode placeholders: its box in cells,
// in the lines of the rendered document.
type viewImage struct {
	img        image.Image
	key        string
	x, y       int
	cols, rows int
}

// viewProtocol is the protocol Bubble Tea draws the document's images with,
// and whether it does, rather than glamour with kitty's placeholders.
func viewProtocol(cfg Config) (tea.ImageProtocol, bool) {
	if !cfg.Images {
		return tea.ImageProtocolAuto, false
	}
	switch cfg.ImageProtocol {
	case utils.ImageProtocolITerm2:
		return tea.ImageProtocolITerm2, true
	case utils.ImageProtocolSixel:
		return tea.ImageProtocolSixel, true
	}
	return tea.ImageProtocolAuto, false
}

// placeholderRow matches a row of glamour's grid of kitty placeholders: the
// image's id in the color, the row in the first cell's diacritic.
var placeholderRow = regexp.MustCompile(
	`\x1b\[38;2;(\d+);(\d+);(\d+)m` + string(kitty.Placeholder) + `(\p{M})` + string(kitty.Placeholder) + `*`)

// placeImages turns the grids of placeholders of a rendered document into
// blank cells, and returns the images that go there, read from the graphics
// commands glamour made for the terminal.
func placeImages(content string, graphics []string) (string, []viewImage) {
	sources := graphicsImages(graphics)
	var images []viewImage
	lines := strings.Split(content, "\n")
	for y, line := range lines {
		matches := placeholderRow.FindAllStringSubmatchIndex(line, -1)
		if len(matches) == 0 {
			continue
		}
		var b strings.Builder
		prev := 0
		for _, m := range matches {
			b.WriteString(line[prev:m[0]])
			prev = m[1]
			b.WriteString(strings.Repeat(" ", strings.Count(line[m[0]:m[1]], string(kitty.Placeholder))))
			if line[m[8]:m[9]] != string(kitty.Diacritic(0)) {
				continue
			}
			id := 0
			for i := 2; i < 8; i += 2 {
				n, _ := strconv.Atoi(line[m[i]:m[i+1]])
				id = id<<8 | n
			}
			if im, ok := sources[id]; ok && im.img != nil {
				im.x, im.y = xansi.StringWidth(line[:m[0]]), y
				images = append(images, im)
			}
		}
		b.WriteString(line[prev:])
		lines[y] = b.String()
	}
	return strings.Join(lines, "\n"), images
}

// graphicsImages reads the images of kitty graphics commands, by id: the
// picture from the command that transmits it, the size of its box from the
// one that places it.
func graphicsImages(graphics []string) map[int]viewImage {
	images := make(map[int]viewImage)
	for _, g := range graphics {
		options, payload := parseGraphics(g)
		id, _ := strconv.Atoi(options["i"])
		im := images[id]
		if options["a"] == "p" {
			im.cols, _ = strconv.Atoi(options["c"])
			im.rows, _ = strconv.Atoi(options["r"])
		} else if im.img == nil {
			img, err := decodeGraphics(options, payload)
			if err != nil {
				log.Error("error reading image", "error", err)
				continue
			}
			im.img = img
			// The same picture keeps its key from a render to the next, so
			// Bubble Tea doesn't send it again.
			h := fnv.New128a()
			_, _ = h.Write([]byte(g))
			im.key = string(h.Sum(nil))
		}
		images[id] = im
	}
	return images
}

// parseGraphics returns the options of a kitty graphics command, those of
// its first chunk, and the payload of all its chunks.
func parseGraphics(g string) (map[string]string, string) {
	options := make(map[string]string)
	var payload strings.Builder
	for i, chunk := range strings.Split(g, "\x1b_G")[1:] {
		head, data, _ := strings.Cut(strings.TrimSuffix(chunk, "\x1b\\"), ";")
		payload.WriteString(data)
		if i > 0 {
			continue
		}
		for _, option := range strings.Split(head, ",") {
			key, value, _ := strings.Cut(option, "=")
			options[key] = value
		}
	}
	return options, payload.String()
}

// decodeGraphics reads the PNG a kitty graphics command transmits, in its
// payload or in the file it names.
func decodeGraphics(options map[string]string, payload string) (image.Image, error) {
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, err //nolint:wrapcheck
	}
	if options["t"] == string(kitty.File) {
		if data, err = os.ReadFile(string(data)); err != nil {
			return nil, err //nolint:wrapcheck
		}
	}
	return png.Decode(bytes.NewReader(data)) //nolint:wrapcheck
}

// viewImages returns the images of the document at their place on the
// screen, cut to the viewport.
func (m pagerModel) viewImages() []tea.Image {
	if len(m.images) == 0 {
		return nil
	}
	clip := image.Rect(0, 0, m.viewport.Width(), m.viewport.Height())
	images := make([]tea.Image, 0, len(m.images))
	for _, im := range m.images {
		box := image.Rect(0, 0, im.cols, im.rows).
			Add(image.Pt(im.x-m.viewport.XOffset(), im.y-m.viewport.YOffset()))
		if !box.Overlaps(clip) {
			continue
		}
		images = append(images, tea.Image{
			Image: im.img, Key: im.key, X: box.Min.X, Y: box.Min.Y, Width: im.cols, Height: im.rows, Clip: &clip,
		})
	}
	return images
}
