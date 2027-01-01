package output

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// The marks around a text to dim: control characters, that no text shows
// and that Glamour leaves where they are.
const (
	dimStart = "\x0e"
	dimEnd   = "\x0f"
)

// The marks before and after the blocks to dim, each a paragraph of its own.
const (
	blockStart = "\x1c"
	blockEnd   = "\x1d"
)

var (
	// dimmable is a text Dim made, and its note.
	dimmable = regexp.MustCompile(dimStart + "([^" + dimStart + dimEnd + "]*)" + dimEnd +
		"([^" + dimStart + dimEnd + "]*)" + dimEnd)
	// dimmed is one rendered, on one line or more.
	dimmed = regexp.MustCompile(dimStart + "([^" + dimEnd + "]*)" + dimEnd)
	// sgr is a change of color or style.
	sgr = regexp.MustCompile("\x1b\\[[0-9;:]*m")
	// unmarked removes the marks of blocks, and the blank lines they brought.
	unmarked = strings.NewReplacer(
		blockStart+"\n\n", "", "\n\n"+blockEnd, "", blockStart, "", blockEnd, "",
	)
)

// Dim is Markdown text for the methods of a Printer, dimmed where the output
// has colors. Elsewhere note, Markdown too, follows it and says the same.
func Dim(text, note string) string {
	return dimStart + text + dimEnd + note + dimEnd
}

// DimBlock is Markdown of one block or more for the methods of a Printer,
// dimmed where the output has colors, as usual elsewhere. Its links, italics
// and struck out texts stay so. What Dim dims in it has its note instead:
// it would look as the rest.
func DimBlock(markdown string) string {
	return blockStart + "\n\n" + Undim(markdown) + "\n\n" + blockEnd
}

// Undim is markdown without the marks of Dim and DimBlock: the notes of the
// first in their place.
func Undim(markdown string) string {
	return unmarked.Replace(undim(markdown))
}

// DimLine dims a line already styled, as DimBlock does, where the output has
// colors.
func (p *Printer) DimLine(line string) string {
	if !p.colors() {
		return line
	}
	return (&dimmer{p: p}).line(line)
}

// colors tells whether the output shows colors.
func (p *Printer) colors() bool {
	return p.mode == Interactive && p.Profile() > colorprofile.ASCII
}

// undim writes the notes of the texts to dim in place of their marks.
func undim(markdown string) string {
	return dimmable.ReplaceAllString(markdown, "$1$2")
}

// dim dims the texts marked in rendered: their own styles go, as each would
// end the dimming.
func (p *Printer) dim(rendered string) string {
	// Some terminals show the muted color as the one of the text.
	style := p.Theme().Faint().Faint(true)
	return dimmed.ReplaceAllStringFunc(rendered, func(marked string) string {
		lines := strings.Split(sgr.ReplaceAllString(marked[1:len(marked)-1], ""), "\n")
		for i, line := range lines {
			lines[i] = style.Render(line)
		}
		return strings.Join(lines, "\n")
	})
}

// dimBlocks dims the blocks marked in rendered, and removes their marks. One
// whose end is missing stays as it is.
func (p *Printer) dimBlocks(rendered string) string {
	if !strings.Contains(rendered, blockStart) {
		return rendered
	}
	lines := strings.Split(rendered, "\n")
	kept := make([]string, 0, len(lines))
	var d *dimmer
	for i := 0; i < len(lines); i++ {
		switch bare(lines[i]) {
		case blockStart:
			d = nil
			if ends(lines[i+1:]) {
				d = &dimmer{p: p}
			}
		case blockEnd:
			d = nil
		default:
			line := lines[i]
			if d != nil {
				line = d.line(line)
			}
			kept = append(kept, line)
			continue
		}
		// The blank line after a mark goes with it.
		if i+1 < len(lines) && bare(lines[i+1]) == "" {
			i++
		}
	}
	return strings.Join(kept, "\n")
}

// ends tells whether a block ends in lines before another starts.
func ends(lines []string) bool {
	for _, line := range lines {
		switch bare(line) {
		case blockEnd:
			return true
		case blockStart:
			return false
		}
	}
	return false
}

// bare is a rendered line without its styles, nor the spaces around it.
func bare(line string) string {
	return strings.TrimSpace(sgr.ReplaceAllString(line, ""))
}

// dimmer dims lines that follow each other. Their colors go, and their bold,
// which terminals show instead of the dim style: what is left is set again
// with it after each change, as these end it.
type dimmer struct {
	p                         *Printer
	italic, underline, struck bool
}

// line dims one line.
func (d *dimmer) line(line string) string {
	var b, text strings.Builder
	style := d.style()
	write := func() {
		if text.Len() > 0 {
			b.WriteString(style.Styled(text.String()))
			text.Reset()
		}
	}
	at := 0
	for _, found := range sgr.FindAllStringIndex(line, -1) {
		text.WriteString(line[at:found[0]])
		at = found[1]
		before := *d
		d.read(line[found[0]+len("\x1b[") : found[1]-1])
		// The spaces that fill a line end their style each: one is enough.
		if *d != before {
			write()
			style = d.style()
		}
	}
	text.WriteString(line[at:])
	write()
	return b.String()
}

// style is the dim style, with what the text keeps of its own.
func (d *dimmer) style() ansi.Style {
	// Some terminals show the muted color as the one of the text.
	style := ansi.Style{}.Faint().ForegroundColor(d.p.Theme().Muted)
	if d.italic {
		style = style.Italic(true)
	}
	if d.underline {
		style = style.Underline(true)
	}
	if d.struck {
		style = style.Strikethrough(true)
	}
	return style
}

// read reads the parameters of a change of style.
func (d *dimmer) read(params string) {
	list := strings.Split(params, ";")
	for i := 0; i < len(list); i++ {
		param, sub, colons := strings.Cut(list[i], ":")
		code, _ := strconv.Atoi(param) // None is 0.
		switch code {
		case 0:
			d.italic, d.underline, d.struck = false, false, false
		case 3, 23:
			d.italic = code == 3
		case 4, 24:
			d.underline = code == 4 && sub != "0"
		case 9, 29:
			d.struck = code == 9
		case 38, 48, 58:
			// The color follows: 5 and its number, or 2 and its three parts.
			if !colons && i+1 < len(list) {
				i += map[string]int{"5": 2, "2": 4}[list[i+1]]
			}
		}
	}
}
