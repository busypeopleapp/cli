package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

func searchPager(t *testing.T) pagerModel {
	t.Helper()
	common := commonModel{cfg: Config{GlamourEnabled: true}, styles: newStyles(true), width: 80, height: 10}
	pager := newPagerModel(&common)
	pager.setSize(80, 10)
	var lines []string
	for i := range 40 {
		line := fmt.Sprintf("line %d", i)
		if i == 5 || i == 20 || i == 30 {
			line += " \x1b[1mNeedle\x1b[0m here"
		}
		lines = append(lines, line)
	}
	pager.setContent(strings.Join(lines, "\n"))
	return pager
}

func typeKeys(t *testing.T, m pagerModel, keys ...string) pagerModel {
	t.Helper()
	for _, k := range keys {
		m, _ = m.update(key(k))
	}
	return m
}

func TestPagerSearch(t *testing.T) {
	m := searchPager(t)
	m = typeKeys(t, m, "/")
	if !m.search.typing || !m.search.wantsKey(key("q")) {
		t.Fatal("expected / to start typing a term, q and all")
	}
	if !strings.Contains(xansi.Strip(m.View()), "/") {
		t.Error("expected the term's line in place of the status bar")
	}
	m = typeKeys(t, m, "n", "e", "e", "d", "l", "e", "enter")
	if m.search.typing || m.search.term != "needle" {
		t.Fatalf("expected the term needle, got %q (typing %v)", m.search.term, m.search.typing)
	}
	if got := fmt.Sprint(m.search.matches); got != "[5 20 30]" {
		t.Fatalf("expected the lines 5, 20 and 30, got %s", got)
	}
	if m.search.current != 0 || m.viewport.YOffset() != 2 {
		t.Errorf("expected the first match a third down the screen, got match %d at offset %d",
			m.search.current, m.viewport.YOffset())
	}
	if !strings.Contains(m.statusMessage, "match 1 of 3") {
		t.Errorf("expected the match count, got %q", m.statusMessage)
	}
	if !strings.Contains(m.viewport.View(), searchHighlightOn+"Needle"+searchHighlightOff) {
		t.Error("expected the match highlighted, case ignored")
	}

	m = typeKeys(t, m, "n")
	if m.search.current != 1 || m.viewport.YOffset() != 17 {
		t.Errorf("expected n to show the next match, got match %d at offset %d", m.search.current, m.viewport.YOffset())
	}
	m = typeKeys(t, m, "N", "N")
	if m.search.current != 2 {
		t.Errorf("expected N to go back and wrap to the last match, got %d", m.search.current)
	}

	if !m.search.wantsKey(key("esc")) {
		t.Fatal("expected esc to clear the search before leaving the document")
	}
	m = typeKeys(t, m, "esc")
	if m.search.term != "" || strings.Contains(m.viewport.View(), searchHighlightOn) {
		t.Error("expected esc to clear the search and its highlights")
	}
	if m.search.wantsKey(key("esc")) {
		t.Error("expected esc to leave the document once the search is clear")
	}
}

func TestPagerSearchNoMatch(t *testing.T) {
	m := searchPager(t)
	m = typeKeys(t, m, "/", "z", "z", "enter")
	if len(m.search.matches) != 0 || !strings.Contains(m.statusMessage, `No match for "zz"`) {
		t.Errorf("expected no match, got %v and %q", m.search.matches, m.statusMessage)
	}
	m = typeKeys(t, m, "/", "x", "esc")
	if m.search.typing || m.search.term != "zz" {
		t.Error("expected esc while typing to cancel the new term")
	}
}

func TestHighlightMatchesKeepsStyles(t *testing.T) {
	got, lines := highlightMatches("\x1b[31mred Apple\x1b[0m and apple", "apple")
	if fmt.Sprint(lines) != "[0]" {
		t.Fatalf("expected line 0, got %v", lines)
	}
	if xansi.Strip(got) != "red Apple and apple" {
		t.Errorf("expected the text unchanged, got %q", xansi.Strip(got))
	}
	if strings.Count(got, searchHighlightOn) != 2 || !strings.HasPrefix(got, "\x1b[31m") {
		t.Errorf("expected both matches highlighted and the color kept, got %q", got)
	}
}
