package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

const testMark = "\u2063\u2063"

// blocksPager is a pager 9 lines high on 40 lines, with buttons on the
// lines 3, 20 and 30; edited gets the blocks edited.
func blocksPager(t *testing.T, edited *[]int) pagerModel {
	t.Helper()
	m := editPager(t, Config{
		Edit: func(string) tea.ExecCommand {
			*edited = append(*edited, -1)
			return fakeExec{}
		},
		EditBlock: func(n int) tea.ExecCommand {
			*edited = append(*edited, n)
			return fakeExec{}
		},
		BlockMark: testMark,
	})
	var lines []string
	for i := range 40 {
		line := fmt.Sprintf("line %d", i)
		if i == 3 || i == 20 || i == 30 {
			line = "  \x1b[38;5;252m" + testMark + "[ Edit ]\x1b[0m   "
		}
		lines = append(lines, line)
	}
	m.setContent(strings.Join(lines, "\n"))
	return m
}

func TestPagerBlocks(t *testing.T) {
	var edited []int
	m := blocksPager(t, &edited)
	if strings.Contains(m.viewport.View(), testMark) ||
		!strings.Contains(xansi.Strip(m.viewport.View()), "  [ Edit ]") {
		t.Fatal("expected the button without its mark")
	}
	tab, back := tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}

	m, _ = m.update(key("e"))
	m, _ = m.update(key("enter"))
	m, _ = m.update(tab)
	if m.selectedBlock() != 1 || !strings.Contains(m.viewport.View(), blockButtonSelectedOn) {
		t.Fatalf("expected tab to select the first block, got %d", m.selectedBlock())
	}
	m, _ = m.update(key("e"))
	m, _ = m.update(tab)
	if m.selectedBlock() != 2 || m.viewport.YOffset() != 13 {
		t.Errorf("expected tab to scroll to the next block, got %d at %d", m.selectedBlock(), m.viewport.YOffset())
	}
	m, _ = m.update(key("enter"))
	m, _ = m.update(back)
	m, _ = m.update(back)
	if m.selectedBlock() != 3 {
		t.Errorf("expected shift+tab to wrap to the last block, got %d", m.selectedBlock())
	}
	m, _ = m.update(key("g"))
	if m.selectedBlock() != 0 {
		t.Error("expected no block selected once off the screen")
	}
	m, _ = m.update(key("e"))
	if got := fmt.Sprint(edited); got != "[-1 0 1 -1]" {
		t.Errorf("expected the document (e alone), the blocks 0 (e) and 1 (enter), then the document, got %s", got)
	}

	m, _ = m.update(tab)
	if !m.wantsKey(key("esc")) {
		t.Fatal("expected esc to leave the block before the document")
	}
	m, _ = m.update(key("esc"))
	if m.selectedBlock() != 0 || m.wantsKey(key("esc")) {
		t.Error("expected esc to leave the block")
	}
}

func TestPagerBlockClick(t *testing.T) {
	var edited []int
	m := blocksPager(t, &edited)
	click := func(x, y int) {
		m, _ = m.update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	click(0, 3)
	click(4, 4)
	if len(edited) != 0 {
		t.Fatalf("expected clicks off the button to do nothing, got %v", edited)
	}
	click(4, 3)
	if fmt.Sprint(edited) != "[0]" {
		t.Errorf("expected a click to edit the block, got %v", edited)
	}
	if got := m.withoutButtons("a\n" + testMark + "[ Edit ]\nb\n"); got != "a\nb\n" {
		t.Errorf("expected the text without its buttons, got %q", got)
	}
	if !strings.Contains(m.helpView(), "tab next block") {
		t.Error("expected tab in the help")
	}
	if strings.Contains(editPager(t, Config{}).helpView(), "tab next block") {
		t.Error("expected no tab in the help without blocks")
	}
}
