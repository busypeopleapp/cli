package tui

import (
	"strings"

	"rsc.io/qr"
)

// QR draws text as a QR code, two modules a character, black on white
// whatever the theme since cameras need it so; empty when it is wider than
// width.
func QR(text string, width int) string {
	code, err := qr.Encode(text, qr.M)
	const margin = 4 // Asked for by the standard.
	if err != nil || code.Size+2*margin > width {
		return ""
	}
	var b strings.Builder
	for y := -margin; y < code.Size+margin; y += 2 {
		b.WriteString("\x1b[30;107m")
		for x := -margin; x < code.Size+margin; x++ {
			switch top, bottom := code.Black(x, y), code.Black(x, y+1); {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteByte(' ')
			}
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String()
}
