package ui

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

// writeImageDoc writes a document with a small image between its lines, one
// a row tall in a sentence, and one too large to be transmitted by path.
func writeImageDoc(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, size := range map[string]image.Point{"small.png": {30, 8}, "tiny.png": {5, 2}, "large.png": {1600, 400}} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewNRGBA(image.Rectangle{Max: size})); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	md := "Before\n\n![one](small.png)\n\nIn ![two](tiny.png) text\n\n![three](large.png)\n\n" +
		strings.Repeat("After\n\n", 30)
	path := filepath.Join(dir, "test.md")
	if err := os.WriteFile(path, []byte(md), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func imageConfig(path, protocol string) Config {
	return Config{
		GlamourEnabled: true, GlamourStyle: "dark", GlamourMaxWidth: 60,
		Images: true, ImageProtocol: protocol, ImageMaxRows: 24, Path: path,
	}
}

func TestPagerViewImages(t *testing.T) {
	var m tea.Model = newModel(imageConfig(writeImageDoc(t), "iterm2"), "")
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	pager := m.(model).pager
	m, _ = m.Update(renderWithGlamour(pager, pager.currentDocument.Body)())

	view := m.View()
	if strings.ContainsRune(view.Content, 0x10EEEE) {
		t.Error("expected blank cells instead of placeholders")
	}
	if len(view.Images) != 3 {
		t.Fatalf("expected 3 images, got %d", len(view.Images))
	}
	one, two, three := view.Images[0], view.Images[1], view.Images[2]
	if one.X != 2 || one.Width != 30 || one.Height != 4 {
		t.Errorf("expected 30x4 cells at the margin, got %dx%d at %d", one.Width, one.Height, one.X)
	}
	lines := strings.Split(xansi.Strip(view.Content), "\n")
	for y := one.Y; y < one.Y+one.Height; y++ {
		if strings.TrimSpace(lines[y]) != "" {
			t.Errorf("expected line %d blank under the image, got %q", y, lines[y])
		}
	}
	if !strings.Contains(lines[one.Y-2], "one") {
		t.Errorf("expected the caption above the image, got %q", lines[one.Y-2])
	}
	if two.X <= one.X || two.Height != 1 {
		t.Errorf("expected the second image in its sentence, got %d rows at %d", two.Height, two.X)
	}
	if one.Key == two.Key || one.Key == three.Key {
		t.Error("expected a key for each picture")
	}
	again, _ := m.Update(renderWithGlamour(m.(model).pager, pager.currentDocument.Body)())
	if again.View().Images[0].Key != one.Key {
		t.Error("expected the same key once rendered again")
	}

	// Scrolled, the images move up, cut to the viewport, then leave it.
	m, _ = m.Update(key("j"))
	if got := m.View().Images[0]; got.Y != one.Y-1 || *got.Clip != image.Rect(0, 0, 80, 23) {
		t.Errorf("expected the image one row up, got %d in %v", got.Y, got.Clip)
	}
	m, _ = m.Update(key("G"))
	if got := m.View().Images; len(got) != 0 {
		t.Errorf("expected no image at the end, got %d", len(got))
	}
}

func TestProgramViewImages(t *testing.T) {
	for protocol, sequence := range map[string]string{"iterm2": "\x1b]1337;File=", "sixel": "\x1bP"} {
		cfg := imageConfig(writeImageDoc(t), protocol)
		teaProtocol, ok := viewProtocol(cfg)
		if !ok {
			t.Fatalf("expected %s drawn by Bubble Tea", protocol)
		}
		var out bytes.Buffer
		p := tea.NewProgram(newModel(cfg, ""), tea.WithOutput(&out), tea.WithInput(nil),
			tea.WithWindowSize(80, 24), tea.WithImageProtocol(teaProtocol))
		go func() {
			time.Sleep(500 * time.Millisecond)
			p.Send(tea.Quit())
		}()
		if _, err := p.Run(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), sequence) {
			t.Errorf("expected a %s image in the output", protocol)
		}
		if strings.Contains(out.String(), "\x1b_G") {
			t.Errorf("expected no kitty graphics with %s", protocol)
		}
	}
}
