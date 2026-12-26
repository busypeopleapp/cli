package output

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"busypeople.tech/cli/internal/tui"
)

// ErrCells is a row whose number of cells is not the number of columns.
var ErrCells = errors.New("wrong number of cells")

// ListWriter prints a list item by item, as its pages arrive. In the JSON
// mode the items are kept and printed as one array by Close, so that every
// page of --all makes one document; JSON Lines and plain text print each
// item at once; the interactive mode draws its table at Close.
type ListWriter struct {
	p       *Printer
	columns []string
	empty   string
	items   []any
	rows    [][]string
	header  bool
	live    bool
	widths  []int
	// pictures fetches the pictures the cells of picture name.
	pictures Pictures
	picture  int
	// open is what Enter does on an item of the view.
	open func(env tui.Env, item int) tea.Cmd
}

// List starts a list with the labels of its columns, for the plain and
// interactive modes. Add its items, then Close it.
func (p *Printer) List(columns ...string) *ListWriter {
	return &ListWriter{p: p, columns: columns, items: []any{}}
}

// Empty sets the text the interactive mode shows when the list has no
// item ("No tasks."), on stderr.
func (w *ListWriter) Empty(text string) *ListWriter {
	w.empty = text
	return w
}

// Live makes the interactive mode print each item at once too, for a list
// that never ends: Close is not called. Its columns widen as items need.
func (w *ListWriter) Live() *ListWriter {
	w.live = true
	return w
}

// Pictures tells that the cells of column are the refs of small square
// pictures (emoji): the interactive mode draws them, fetched by pictures,
// at the start of the rows, when the terminal can. The other modes, and a
// terminal that can't, show the refs.
func (w *ListWriter) Pictures(column int, pictures Pictures) *ListWriter {
	w.picture, w.pictures = column, pictures
	return w
}

// Open sets what Enter does on an item, by its index in the order they were
// added, when the interactive mode opens the list in a view (see Close).
func (w *ListWriter) Open(open func(env tui.Env, item int) tea.Cmd) *ListWriter {
	w.open = open
	return w
}

// Add adds an item: raw in the JSON modes, its cells (one per column)
// otherwise. With --quiet, the plain and interactive modes print its first
// cell only, without header: the first column is the item's id.
func (w *ListWriter) Add(raw any, cells ...string) error {
	if len(cells) != len(w.columns) {
		return fmt.Errorf("%w: %d for %d columns", ErrCells, len(cells), len(w.columns))
	}
	p := w.p
	switch {
	case p.mode == JSON:
		w.items = append(w.items, raw)
		return nil
	case p.mode == JSONL:
		return p.json(raw)
	case p.quiet:
		return w.write(p.out, cleanCell(cells[0]), "\n")
	case p.mode == Plain:
		return w.plainRow(cells)
	case w.live:
		return w.liveRow(cells)
	default:
		row := make([]string, len(cells))
		for i, c := range cells {
			row[i] = cleanCell(c)
		}
		w.rows = append(w.rows, row)
		return nil
	}
}

// Close prints what the mode keeps until the end: the JSON array, or the
// interactive table, opened in a view where it can be sorted and filtered
// when it is taller than the terminal.
func (w *ListWriter) Close(ctx context.Context) error {
	p := w.p
	switch {
	case p.mode == JSON:
		return p.json(w.items)
	case p.mode != Interactive || p.quiet:
		return nil
	case len(w.rows) == 0:
		if w.empty == "" {
			return nil
		}
		return w.write(p.styledErr(), p.Theme().Faint().Render(w.empty), "\n")
	case w.pictures != nil:
		if support, ok := p.imageSupport(); ok {
			return w.drawn(ctx, support)
		}
	default:
	}
	if env, ok := p.Views(); ok && len(w.rows)+1 >= env.Height {
		view := tui.NewTable(env, w.columns, w.rows)
		if w.open != nil {
			view.OnOpen(func(row int) tea.Cmd { return w.open(env, row) })
		}
		_, err := env.Run(ctx, view)
		return err
	}
	return w.write(p.styled(), w.table(), "\n")
}

func (w *ListWriter) plainRow(cells []string) error {
	if !w.header {
		w.header = true
		if err := w.write(w.p.out, joinCells(w.columns), "\n"); err != nil {
			return err
		}
	}
	return w.write(w.p.out, joinCells(cells), "\n")
}

// liveRow prints a row under the ones already printed.
func (w *ListWriter) liveRow(cells []string) error {
	if w.widths == nil {
		w.widths = make([]int, len(w.columns))
	}
	last := len(cells) - 1
	clean := make([]string, len(cells))
	for i, c := range cells {
		clean[i] = cleanCell(c)
		w.widths[i] = max(w.widths[i], lipgloss.Width(clean[i]), lipgloss.Width(w.columns[i]))
	}
	line := func(cells []string) string {
		padded := make([]string, len(cells))
		for i, c := range cells {
			padded[i] = c
			if i < last {
				padded[i] = lipgloss.NewStyle().Width(w.widths[i]).Render(c)
			}
		}
		return strings.Join(padded, "  ")
	}
	to := w.p.styled()
	if !w.header {
		w.header = true
		if err := w.write(to, w.p.Theme().Heading().Render(line(w.columns)), "\n"); err != nil {
			return err
		}
	}
	return w.write(to, line(clean), "\n")
}

// table draws the rows, as wide as the terminal at most.
func (w *ListWriter) table() string {
	theme := w.p.Theme()
	last := len(w.columns) - 1
	t := table.New().
		Headers(w.columns...).
		Rows(w.rows...).
		Border(lipgloss.HiddenBorder()).
		BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		BorderColumn(false).BorderHeader(false).
		StyleFunc(func(row, col int) lipgloss.Style {
			style := lipgloss.NewStyle()
			if col < last {
				style = style.PaddingRight(2)
			}
			if row == table.HeaderRow {
				return style.Inherit(theme.Heading())
			}
			return style
		})
	out := t.String()
	if width, _, ok := w.p.Size(); ok && lipgloss.Width(out) > width {
		out = t.Width(width).String()
	}
	// The last column is padded to its widest cell: no trailing spaces.
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

func (w *ListWriter) write(to io.Writer, parts ...string) error {
	for _, part := range parts {
		if _, err := io.WriteString(to, part); err != nil {
			return fmt.Errorf("failed to write the list: %w", err)
		}
	}
	return nil
}

func joinCells(cells []string) string {
	clean := make([]string, len(cells))
	for i, c := range cells {
		clean[i] = cleanCell(c)
	}
	return strings.Join(clean, "\t")
}

// cleanCell keeps a cell on one line, and in its column.
func cleanCell(c string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\t', '\n', '\r':
			return ' '
		default:
			return r
		}
	}, c)
}
