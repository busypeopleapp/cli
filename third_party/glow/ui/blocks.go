package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"
)

// Faint and reverse video on and off, around the button of a block and of
// the selected one.
const (
	blockButtonOn          = "\x1b[2m"
	blockButtonOff         = "\x1b[22m"
	blockButtonSelectedOn  = "\x1b[7m"
	blockButtonSelectedOff = "\x1b[27m"
)

// blockButton is the button of a block that can be edited on its own: its
// line in the rendered document, its first column and its width.
type blockButton struct {
	line, x, width int
}

// pagerBlocks are the blocks of the document that can be edited on their
// own (see [Config.EditBlock]).
type pagerBlocks struct {
	buttons []blockButton
	// selected is the block e edits, counted from 1; 0 for none.
	selected int
}

// blockLabel is the label of the button a rendered line holds; ok is false
// for any other line.
func (m *pagerModel) blockLabel(line string) (label string, ok bool) {
	cfg := m.common.cfg
	if cfg.EditBlock == nil || cfg.BlockMark == "" || !strings.Contains(line, cfg.BlockMark) {
		return "", false
	}
	return strings.TrimSpace(strings.ReplaceAll(xansi.Strip(line), cfg.BlockMark, "")), true
}

// markBlocks finds the buttons of content and draws them, the selected one
// in reverse video.
func (m *pagerModel) markBlocks(content string) string {
	m.blocks.buttons = nil
	if m.common.cfg.EditBlock == nil {
		return content
	}
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		label, ok := m.blockLabel(line)
		if !ok {
			continue
		}
		plain := strings.ReplaceAll(xansi.Strip(line), m.common.cfg.BlockMark, "")
		x := len(plain) - len(strings.TrimLeft(plain, " "))
		m.blocks.buttons = append(m.blocks.buttons, blockButton{line: i, x: x, width: xansi.StringWidth(label)})
		on, off := blockButtonOn, blockButtonOff
		if m.blocks.selected == len(m.blocks.buttons) {
			on, off = blockButtonSelectedOn, blockButtonSelectedOff
		}
		lines[i] = strings.Repeat(" ", x) + on + label + off
	}
	if m.blocks.selected > len(m.blocks.buttons) {
		m.blocks.selected = 0
	}
	return strings.Join(lines, "\n")
}

// selectedBlock is the selected block, counted from 1, 0 when there is none
// or its button is off the screen: keys act on what is in view.
func (m pagerModel) selectedBlock() int {
	n := m.blocks.selected
	if n == 0 || n > len(m.blocks.buttons) {
		return 0
	}
	line := m.blocks.buttons[n-1].line - m.viewport.YOffset()
	if line < 0 || line >= m.viewport.Height() {
		return 0
	}
	return n
}

// selectBlock selects block n, 0 for none, and draws the buttons again.
func (m *pagerModel) selectBlock(n int) {
	m.blocks.selected = n
	m.showSearch()
}

// nextBlock selects the block after the selected one (dir 1) or before it
// (dir -1), wrapping around the document, from the screen when none is; a
// button off the screen is scrolled to its bottom, its block above it.
func (m *pagerModel) nextBlock(dir int) {
	count := len(m.blocks.buttons)
	if count == 0 {
		return
	}
	top, height := m.viewport.YOffset(), m.viewport.Height()
	n := m.selectedBlock()
	switch {
	case n > 0:
		n = (n-1+dir+count)%count + 1
	case dir > 0:
		n = 1
		for i, b := range m.blocks.buttons {
			if b.line >= top {
				n = i + 1
				break
			}
		}
	default:
		n = count
		for i := count - 1; i >= 0; i-- {
			if m.blocks.buttons[i].line < top+height {
				n = i + 1
				break
			}
		}
	}
	m.selectBlock(n)
	if line := m.blocks.buttons[n-1].line; line < top || line >= top+height {
		m.viewport.SetYOffset(max(0, line-height+2))
	}
}

// editBlock runs the edit of block n, counted from 1.
func (m *pagerModel) editBlock(n int) tea.Cmd {
	return tea.Exec(m.common.cfg.EditBlock(n-1), func(err error) tea.Msg { return editorFinishedMsg{err} })
}

// clickBlock edits the block whose button is at x, y on the screen, if any.
func (m *pagerModel) clickBlock(x, y int) tea.Cmd {
	if y >= m.viewport.Height() {
		return nil
	}
	x, y = x+m.viewport.XOffset(), y+m.viewport.YOffset()
	for i, b := range m.blocks.buttons {
		if b.line == y && x >= b.x && x < b.x+b.width {
			m.selectBlock(i + 1)
			return m.editBlock(i + 1)
		}
	}
	return nil
}

// withoutButtons is the document's text without the lines of its buttons.
func (m *pagerModel) withoutButtons(body string) string {
	var b strings.Builder
	for line := range strings.Lines(body) {
		if _, ok := m.blockLabel(line); !ok {
			b.WriteString(line)
		}
	}
	return b.String()
}
