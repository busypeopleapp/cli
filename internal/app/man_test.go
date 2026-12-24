package app_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
)

func paint(*app.State) *cli.Command {
	return &cli.Command{
		Name: "paint", Aliases: []string{"pt"}, Usage: "Paint a wall",
		Description: "Twice:\n\n.dry in `two` hours, it's \\o/",
		Commands: []*cli.Command{{
			Name: "wall", Usage: "One <wall>", ArgsUsage: "<wall>",
			Flags: []cli.Flag{&cli.StringFlag{Name: "color", Usage: "the `color`: red|blue"}},
		}},
	}
}

func page(t *testing.T, pages []app.Page, name string) string {
	t.Helper()
	for _, p := range pages {
		if p.Name == name {
			return p.Text
		}
	}
	require.Fail(t, "no page "+name)
	return ""
}

func TestManPages(t *testing.T) {
	t.Parallel()
	pages, err := app.ManPages("v1.2.3", "2026-12-24", paint)
	require.NoError(t, err)
	root := page(t, pages, "bp.1")
	assert.Contains(t, root, `.TH "BP" "1" "2026-12-24" "bp v1.2.3" "BusyPeople"`)
	assert.Contains(t, root, ".BR bp\\-paint (1)\nPaint a wall\n")
	assert.Contains(t, root, ".SH GLOBAL OPTIONS\n")
	assert.Contains(t, root, ".SH SEE ALSO\nGuides and examples: https://docs.busypeople.app/en/cli/what\\-is\\-bp\n")
	assert.Equal(t, `.TH "BP\-PAINT" "1" "2026-12-24" "bp v1.2.3" "BusyPeople"
.nh
.ad l
.SH NAME
bp\-paint \- Paint a wall
.SH SYNOPSIS
.B bp paint [command [command options]]
.PP
Short: bp pt
.SH DESCRIPTION
Twice:
.PP
\&.dry in \(gatwo\(ga hours, it\(aqs \eo/
.SH COMMANDS
.SS "bp paint wall"
One <wall>
.PP
.B bp paint wall [options] <wall>
.TP
.B \-\-color <color>
the color: red|blue
.SH SEE ALSO
.BR bp (1),
for the global options, which every command takes.
`, page(t, pages, "bp-paint.1"))
}

func TestReferencePages(t *testing.T) {
	t.Parallel()
	pages, err := app.ReferencePages(paint)
	require.NoError(t, err)
	assert.Contains(t, page(t, pages, "README.md"), "| [`bp paint`](bp-paint.md) | `pt` | Paint a wall |\n")
	text := page(t, pages, "bp-paint.md")
	assert.Contains(t, text, "# bp paint (pt)\n\nPaint a wall\n")
	assert.Contains(t, text, "\n## bp paint wall\n\nOne \\<wall>\n")
	assert.Contains(t, text, "| `--color <color>` | the color: red\\|blue |\n")
}
