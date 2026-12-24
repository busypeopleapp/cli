package output

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/tui"
)

const (
	// pictureRows is how many lines a row with a picture takes, and
	// blockRows with half-blocks, which need more to be recognized.
	pictureRows = 2
	blockRows   = 4
	// fetchedAtOnce is how many pictures of a list are fetched at a time.
	fetchedAtOnce = 8
	columnGap     = 2
)

// drawn prints the rows with their pictures before them, in a pager that
// draws them when they are taller than the terminal.
func (w *ListWriter) drawn(ctx context.Context, support images.Support) error {
	p := w.p
	rows := pictureRows
	if support.Protocol == images.Blocks {
		rows = blockRows
	}
	cw, ch := support.Cells()
	cols := max(1, (rows*ch+cw/2)/cw)
	pics := w.fetch(ctx, cols*cw)
	left := max(cols, lipgloss.Width(w.columns[w.picture])) + columnGap
	header, lines := w.beside(left)
	// The text is beside the middle of its picture.
	at := (rows - 1) / 2

	if env, ok := p.Views(); ok && len(lines)*rows+1 >= env.Height {
		env.Images = support.Protocol.Tea()
		return w.page(ctx, env, header, lines, pics, tui.Picture{Row: at, Col: left, Cols: cols, Rows: rows})
	}
	if err := w.write(p.styled(), p.Theme().Heading().Render(header), "\n"); err != nil {
		return err
	}
	for i, line := range lines {
		picture := strings.Repeat("\n", rows)
		if pics[i] != nil {
			if encoded, err := support.Encode(pics[i], cols, rows); err == nil {
				picture = encoded
			}
		}
		// Back up from under the picture, to write beside it.
		err := w.write(p.out, picture, ansi.CursorUp(rows-at), ansi.CursorForward(left), line,
			strings.Repeat("\n", rows-at))
		if err != nil {
			return err
		}
	}
	return nil
}

// page shows the rows in a pager; box is the size of the pictures, and
// where the text goes beside them.
func (w *ListWriter) page(
	ctx context.Context, env tui.Env, header string, lines []string, pics []image.Image, box tui.Picture,
) error {
	var text strings.Builder
	var drawn []tui.Picture
	for i, line := range lines {
		for row := range box.Rows {
			if row == box.Row {
				text.WriteString(strings.Repeat(" ", box.Col))
				text.WriteString(line)
			}
			// Not empty: the pager trims the empty lines at the end.
			text.WriteString(" \n")
		}
		if pics[i] != nil {
			drawn = append(drawn, tui.Picture{Image: pics[i], Row: i * box.Rows, Cols: box.Cols, Rows: box.Rows})
		}
	}
	_, err := env.Run(ctx, tui.NewPager(env, header, text.String()).Pictures(drawn...))
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// fetch fetches the picture of each row, nil when it can't be.
func (w *ListWriter) fetch(ctx context.Context, width int) []image.Image {
	progress := w.p.Progress(w.p.locale.Get("Loading the pictures"), 0)
	defer progress.Done()
	pics := make([]image.Image, len(w.rows))
	slots := make(chan struct{}, fetchedAtOnce)
	var wg sync.WaitGroup
	for i, row := range w.rows {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			if img, err := w.pictures(ctx, row[w.picture], width); err == nil {
				pics[i] = img
			}
		})
	}
	wg.Wait()
	return pics
}

// beside are the header, and the text of each row beside its picture,
// which starts at column left: the cells of the other columns, aligned and
// cut to the terminal.
func (w *ListWriter) beside(left int) (string, []string) {
	columns := slices.Delete(slices.Clone(w.columns), w.picture, w.picture+1)
	table := [][]string{columns}
	for _, row := range w.rows {
		table = append(table, slices.Delete(slices.Clone(row), w.picture, w.picture+1))
	}
	widths := make([]int, len(columns))
	for _, row := range table {
		for i, c := range row {
			widths[i] = max(widths[i], lipgloss.Width(c))
		}
	}
	width, _, known := w.p.Size()
	lines := make([]string, len(table))
	for i, row := range table {
		var b strings.Builder
		for j, c := range row {
			b.WriteString(c)
			b.WriteString(strings.Repeat(" ", widths[j]-lipgloss.Width(c)+columnGap))
		}
		lines[i] = strings.TrimRight(b.String(), " ")
		if known {
			lines[i] = ansi.Truncate(lines[i], max(width-left, 0), "…")
		}
	}
	label := w.columns[w.picture]
	return label + strings.Repeat(" ", left-lipgloss.Width(label)) + lines[0], lines[1:]
}
