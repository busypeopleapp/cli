package ui

import (
	"fmt"
	"regexp"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

// Reverse video on and off around a match. The match's own styles are
// dropped, so that a reset inside it cannot end the reverse video; the
// colors in force before it stay.
const (
	searchHighlightOn  = "\x1b[7m"
	searchHighlightOff = "\x1b[27m"
)

// pagerSearch is a search in the pager's document, as in less: / types a
// term, enter finds it, n and N go to the next and previous match, esc
// clears it. The case is ignored; every match is highlighted.
type pagerSearch struct {
	input  textinput.Model
	typing bool
	term   string

	// matches are the lines holding the term, in order; current is the
	// one shown last.
	matches []int
	current int

	// content is the rendered document, without highlights.
	content string
}

func newPagerSearch() pagerSearch {
	input := textinput.New()
	input.Prompt = "/"
	return pagerSearch{input: input}
}

// wantsKey reports whether the search takes msg before the rest of the
// program: while the term is typed, and esc while a term is set.
func (s pagerSearch) wantsKey(msg tea.KeyPressMsg) bool {
	return s.typing || (s.term != "" && msg.String() == keyEsc)
}

// wantsKey reports whether the pager takes msg before the rest of the
// program: the search's keys, and esc while a block is selected.
func (m pagerModel) wantsKey(msg tea.KeyPressMsg) bool {
	return m.search.wantsKey(msg) || (msg.String() == keyEsc && m.selectedBlock() > 0)
}

// searchKey handles msg when it is a key of the search.
func (m *pagerModel) searchKey(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	s := &m.search
	if s.typing {
		switch msg.String() {
		case "enter":
			s.typing = false
			s.input.Blur()
			return true, m.find(s.input.Value())
		case keyEsc:
			s.typing = false
			s.input.Blur()
			return true, nil
		}
		var cmd tea.Cmd
		s.input, cmd = s.input.Update(msg)
		return true, cmd
	}
	switch msg.String() {
	case "/":
		s.typing = true
		s.input.SetValue("")
		return true, s.input.Focus()
	case "n":
		if s.term != "" {
			return true, m.nextMatch(1)
		}
	case "N":
		if s.term != "" {
			return true, m.nextMatch(-1)
		}
	case keyEsc:
		if s.term != "" {
			m.find("")
			return true, nil
		}
	}
	return false, nil
}

// find searches term, highlights its matches and shows the first one from
// the top of the screen; an empty term clears the search.
func (m *pagerModel) find(term string) tea.Cmd {
	s := &m.search
	s.term = term
	m.showSearch()
	if term == "" {
		return nil
	}
	if len(s.matches) == 0 {
		return m.showStatusMessage(pagerStatusMessage{fmt.Sprintf("No match for %q", term), true})
	}
	s.current = 0
	for i, line := range s.matches {
		if line >= m.viewport.YOffset() {
			s.current = i
			break
		}
	}
	return m.showMatch()
}

// nextMatch shows the match after the current one (dir 1), or before it
// (dir -1), wrapping around the document.
func (m *pagerModel) nextMatch(dir int) tea.Cmd {
	s := &m.search
	if len(s.matches) == 0 {
		return m.showStatusMessage(pagerStatusMessage{fmt.Sprintf("No match for %q", s.term), true})
	}
	s.current = (s.current + dir + len(s.matches)) % len(s.matches)
	return m.showMatch()
}

// showMatch scrolls to the current match, a third down the screen.
func (m *pagerModel) showMatch() tea.Cmd {
	s := &m.search
	m.viewport.SetYOffset(max(0, s.matches[s.current]-m.viewport.Height()/3))
	return m.showStatusMessage(pagerStatusMessage{
		fmt.Sprintf("%q: match %d of %d", s.term, s.current+1, len(s.matches)), false,
	})
}

// showSearch sets the viewport's content: the document with the term's
// matches highlighted.
func (m *pagerModel) showSearch() {
	s := &m.search
	content, matches := highlightMatches(m.markBlocks(s.content), s.term)
	s.matches = matches
	if s.current >= len(matches) {
		s.current = 0
	}
	m.viewport.SetContent(content)
}

// searchBarView is the line where the term is typed, in place of the
// status bar.
func (m pagerModel) searchBarView(b *strings.Builder) {
	line := m.search.input.View()
	if pad := m.common.width - xansi.StringWidth(line); pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	fmt.Fprint(b, line)
}

// highlightMatches highlights the matches of term in content, case
// ignored, and returns the lines holding one.
func highlightMatches(content, term string) (string, []int) {
	if term == "" {
		return content, nil
	}
	re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(term))
	lines := strings.Split(content, "\n")
	var matches []int
	for i, line := range lines {
		plain := xansi.Strip(line)
		locs := re.FindAllStringIndex(plain, -1)
		if len(locs) == 0 {
			continue
		}
		matches = append(matches, i)
		var b strings.Builder
		prev := 0
		for _, loc := range locs {
			start, end := xansi.StringWidth(plain[:loc[0]]), xansi.StringWidth(plain[:loc[1]])
			b.WriteString(xansi.Cut(line, prev, start))
			b.WriteString(searchHighlightOn)
			b.WriteString(xansi.Strip(xansi.Cut(line, start, end)))
			b.WriteString(searchHighlightOff)
			prev = end
		}
		b.WriteString(xansi.Cut(line, prev, xansi.StringWidth(line)))
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n"), matches
}
