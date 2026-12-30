package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Field is one labeled value of an object. An empty one is a blank line of a
// Card, which sets the next fields apart.
type Field struct {
	Label string
	Value string
}

// Card draws an object: an optional title, its fields as aligned label
// and value lines, and an optional body (rendered Markdown) under them.
// A value on several lines keeps them under the value's column.
func Card(theme Theme, title string, fields []Field, body string) string {
	var sb strings.Builder
	if title != "" {
		sb.WriteString(theme.Heading().Render(title))
		sb.WriteString("\n\n")
	}
	width := 0
	for _, f := range fields {
		width = max(width, lipgloss.Width(f.Label))
	}
	label := theme.Label().Width(width + 2)
	indent := strings.Repeat(" ", width+2)
	for _, f := range fields {
		if f == (Field{}) {
			sb.WriteString("\n")
			continue
		}
		sb.WriteString(label.Render(f.Label))
		for i, line := range strings.Split(f.Value, "\n") {
			if i > 0 {
				sb.WriteString("\n")
				sb.WriteString(indent)
			}
			sb.WriteString(line)
		}
		sb.WriteString("\n")
	}
	if body != "" {
		if len(fields) > 0 || title != "" {
			sb.WriteString("\n")
		}
		sb.WriteString(strings.TrimRight(body, "\n"))
		sb.WriteString("\n")
	}
	return sb.String()
}
