package output

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/colorprofile"
)

// The marks around a text to dim: control characters, that no text shows
// and that Glamour leaves where they are.
const (
	dimStart = "\x0e"
	dimEnd   = "\x0f"
)

var (
	// dimmable is a text Dim made, and its note.
	dimmable = regexp.MustCompile(dimStart + "([^" + dimStart + dimEnd + "]*)" + dimEnd +
		"([^" + dimStart + dimEnd + "]*)" + dimEnd)
	// dimmed is one rendered, on one line or more.
	dimmed = regexp.MustCompile(dimStart + "([^" + dimEnd + "]*)" + dimEnd)
	// sgr is a change of color or style.
	sgr = regexp.MustCompile("\x1b\\[[0-9;:]*m")
)

// Dim is Markdown text for the methods of a Printer, dimmed where the output
// has colors. Elsewhere note, Markdown too, follows it and says the same.
func Dim(text, note string) string {
	return dimStart + text + dimEnd + note + dimEnd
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
