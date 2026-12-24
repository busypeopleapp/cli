package output

import (
	"context"
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The status of a Check, the same words in every mode.
const (
	CheckOK      = "ok"
	CheckWarning = "warning"
	CheckError   = "error"
	CheckSkipped = "skipped"
)

// Check is the result of one check of a report (bp doctor).
type Check struct {
	// ID names the check for scripts: "config.file".
	ID string `json:"id"`
	// Status is CheckOK, CheckWarning, CheckError or CheckSkipped.
	Status string `json:"status"`
	// Label names the check for people, translated.
	Label string `json:"-"`
	// Detail is what was found.
	Detail string `json:"detail"`
	// Hint says how to fix a warning or an error.
	Hint string `json:"hint,omitempty"`
}

// CheckGroup is a section of a report: its title and its checks.
type CheckGroup struct {
	Title  string
	Checks []Check
}

// Checks prints a report. The interactive mode shows a section per group,
// a mark per check (✓ ok, ! warning, ✗ error, – skipped) and the hints;
// the other modes print the checks as a list whose columns are the id, the
// status, the detail and the hint, or as JSON objects.
func (p *Printer) Checks(ctx context.Context, columns [4]string, groups []CheckGroup) error {
	if p.mode != Interactive || p.quiet {
		w := p.List(columns[:]...)
		for _, g := range groups {
			for _, c := range g.Checks {
				if err := w.Add(c, c.ID, c.Status, c.Detail, c.Hint); err != nil {
					return err
				}
			}
		}
		return w.Close(ctx)
	}
	if _, err := io.WriteString(p.styled(), p.checksReport(groups)); err != nil {
		return fmt.Errorf("failed to write the report: %w", err)
	}
	return nil
}

var checkMarks = map[string]string{CheckOK: "✓", CheckWarning: "!", CheckError: "✗", CheckSkipped: "–"}

// checksReport is the interactive report of Checks.
func (p *Printer) checksReport(groups []CheckGroup) string {
	theme := p.Theme()
	marks := map[string]lipgloss.Style{
		CheckOK:      theme.Good(),
		CheckWarning: lipgloss.NewStyle().Foreground(theme.Warning).Bold(true),
		CheckError:   theme.Bad(),
		CheckSkipped: theme.Faint(),
	}
	width := 0
	for _, g := range groups {
		for _, c := range g.Checks {
			width = max(width, ansi.StringWidth(c.Label))
		}
	}
	var b strings.Builder
	for i, g := range groups {
		if i > 0 {
			b.WriteString("\n")
		}
		writeAll(&b, theme.Heading().Render(g.Title), "\n")
		for _, c := range g.Checks {
			mark := marks[c.Status].Render(checkMarks[c.Status])
			label := c.Label + strings.Repeat(" ", width-ansi.StringWidth(c.Label))
			writeAll(&b, "  ", mark, " ", label, "  ", c.Detail, "\n")
			if c.Hint != "" {
				writeAll(&b, "    ", strings.Repeat(" ", width), "  ", theme.Faint().Render(c.Hint), "\n")
			}
		}
	}
	return b.String()
}

// writeAll writes parts to b, without concatenating them first.
func writeAll(b *strings.Builder, parts ...string) {
	for _, part := range parts {
		b.WriteString(part)
	}
}
