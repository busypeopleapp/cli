package output

import "strings"

// FieldsMarkdown is fields as a Markdown list, for the reader
// (OpenMarkdown): the details of an object opened from a view. A value of
// several lines is a list under its label.
func FieldsMarkdown(fields []Field) string {
	var b strings.Builder
	for _, f := range fields {
		if f.Value == "" {
			continue
		}
		b.WriteString("- **")
		b.WriteString(f.Label)
		b.WriteString(":**")
		lines := strings.Split(f.Value, "\n")
		for _, line := range lines {
			if len(lines) > 1 {
				b.WriteString("\n  -")
			}
			// Code, so that nothing of the value reads as Markdown.
			if line != "" {
				b.WriteString(" `")
				b.WriteString(strings.ReplaceAll(line, "`", "'"))
				b.WriteString("`")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}
