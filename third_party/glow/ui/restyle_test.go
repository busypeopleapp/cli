package ui

import (
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

func TestGlamourRenderRestyle(t *testing.T) {
	m := editPager(t, Config{GlamourStyle: "dark", Restyle: func(rendered string) string {
		return strings.ReplaceAll(rendered, "before", "after")
	}})
	m.currentDocument.Note = "page.md"
	out, _, err := glamourRender(m, "Shown before", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(xansi.Strip(out)); got != "Shown after" {
		t.Errorf("expected the text Restyle gives, got %q", got)
	}
}
