package output

import (
	"context"
	"fmt"
	"image"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/tui"
)

// Pictures fetches the picture ref names (the URL of a Markdown image), at
// least width pixels wide when it can.
type Pictures func(ctx context.Context, ref string, width int) (image.Image, error)

// MarkdownPictures prints Markdown like Markdown, drawing its pictures in
// the interactive mode: those alone in their paragraph whose URL starts
// with one of prefixes, fetched by pictures (Mermaid and math blocks too,
// with DiagramPrefix and MathPrefix). Text taller than the terminal goes
// to the reader (Options.Reader), which draws pictures with the kitty,
// iTerm2 and sixel protocols and shows them as text otherwise. Shorter text is rendered in
// pieces around its pictures, printed without the pager, which can't hold
// them. A picture that can't be fetched or drawn, and every picture with
// --no-images or in a terminal that doesn't tell how it draws them, shows
// as text ([image: name], or a diagram's source).
func (p *Printer) MarkdownPictures(
	ctx context.Context,
	raw any,
	markdown string,
	prefixes []string,
	pictures Pictures,
) error {
	return p.EditableMarkdown(ctx, raw, markdown, prefixes, pictures, nil)
}

// EditableMarkdown prints Markdown like MarkdownPictures, and the reader's
// e key edits its source with edit: all of it, or the diagram or formula
// selected with tab, which has an Edit button under it. Without edit, e does
// nothing in the reader: it would only change bp's copy of the text.
func (p *Printer) EditableMarkdown(
	ctx context.Context,
	raw any,
	markdown string,
	prefixes []string,
	pictures Pictures,
	edit *Edit,
) error {
	if p.mode != Interactive {
		return p.Markdown(ctx, raw, markdown)
	}
	markdown = p.rewritten(ctx, markdown)
	parts := splitPictures(markdown, prefixes)
	if len(parts) == 1 && parts[0].ref == "" {
		return p.markdown(ctx, markdown, edit)
	}
	if _, views := p.Views(); views && p.reader != nil {
		if rendered, err := p.RenderMarkdown(
			joinParts(parts, p.placeholder),
		); err == nil &&
			(p.inside || p.tall(rendered)) {
			return p.read(ctx, "", markdown, prefixes, pictures, edit)
		}
	}
	support, ok := p.imageSupport()
	if !ok || pictures == nil || p.inside {
		return p.markdown(ctx, joinParts(parts, p.placeholder), edit)
	}
	maxCols := maxTextWidth
	if w, _, known := p.Size(); known {
		maxCols = min(w, maxTextWidth)
	}
	return p.printParts(ctx, support, pictures, parts, maxCols-2*markdownMargin)
}

// Append prints Markdown under what is already printed, its pictures drawn
// as MarkdownPictures does, never in the reader or the pager: for what
// comes as time goes (messages followed). It is for the interactive mode;
// List prints the others.
func (p *Printer) Append(ctx context.Context, markdown string, prefixes []string, pictures Pictures) error {
	parts := splitPictures(p.rewritten(ctx, markdown), prefixes)
	support, ok := p.imageSupport()
	if !ok || pictures == nil {
		return p.printMarkdown(joinParts(parts, p.placeholder))
	}
	maxCols := maxTextWidth
	if w, _, known := p.Size(); known {
		maxCols = min(w, maxTextWidth)
	}
	return p.printParts(ctx, support, pictures, parts, maxCols-2*markdownMargin)
}

// Piece renders markdown for a part of a view, cols wide: its lines, the
// blank ones around it left out, and its pictures, placed over blank lines
// (Row counts from the first). Its pictures show as text ([image: name])
// when pictures is nil, or when the terminal draws none (ViewImages).
func (p *Printer) Piece(
	ctx context.Context,
	markdown string,
	cols int,
	prefixes []string,
	pictures Pictures,
) ([]string, []tui.Picture, error) {
	parts := splitPictures(p.rewritten(ctx, markdown), prefixes)
	var text string
	var pics []tui.Picture
	var err error
	support, ok := images.Support{}, false
	if pictures != nil && holdsPictures(parts) {
		support, ok = p.imageSupport()
	}
	if ok {
		text, pics, err = p.pageParts(ctx, support, pictures, parts, max(cols-2*markdownMargin, 1), cols)
	} else {
		text, err = p.renderMarkdown(joinParts(parts, p.placeholder), cols)
	}
	if err != nil {
		return nil, nil, err
	}
	lines := strings.Split(text, "\n")
	blank := func(row int) bool {
		return strings.TrimSpace(ansi.Strip(lines[row])) == "" &&
			!slices.ContainsFunc(pics, func(pic tui.Picture) bool {
				return row >= pic.Row && row < pic.Row+pic.Rows
			})
	}
	first, end := 0, len(lines)
	for first < end && blank(first) {
		first++
	}
	for end > first && blank(end-1) {
		end--
	}
	for i := range pics {
		pics[i].Row -= first
	}
	return lines[first:end], pics, nil
}

// ViewImages is how the views draw pictures (tui.Env.Images), automatic
// when the terminal draws none. It asks the terminal: call it before a view
// opens.
func (p *Printer) ViewImages() tea.ImageProtocol {
	support, ok := p.imageSupport()
	if !ok {
		return tea.ImageProtocolAuto
	}
	return support.Protocol.Tea()
}

// printParts prints parts, pictures at most maxCols wide.
func (p *Printer) printParts(
	ctx context.Context,
	support images.Support,
	pictures Pictures,
	parts []part,
	maxCols int,
) error {
	for _, part := range parts {
		if part.ref == "" {
			if err := p.printMarkdown(part.text); err != nil {
				return err
			}
			continue
		}
		drawn, err := p.picture(ctx, support, pictures, part, maxCols)
		if err != nil {
			if err = p.printMarkdown(p.instead(part, err)); err != nil {
				return err
			}
			continue
		}
		if _, err = io.WriteString(p.out, drawn); err != nil {
			return fmt.Errorf("failed to write the picture: %w", err)
		}
	}
	return nil
}

// pageParts renders parts for a pager: their text, with blank rows where
// each picture goes, and the pictures, at most maxCols wide; the text is
// wrapped to width.
func (p *Printer) pageParts(
	ctx context.Context,
	support images.Support,
	pictures Pictures,
	parts []part,
	maxCols, width int,
) (string, []tui.Picture, error) {
	var text strings.Builder
	var pics []tui.Picture
	row := 0
	write := func(s string) {
		text.WriteString(s)
		row += strings.Count(s, "\n")
	}
	for _, pt := range parts {
		markdown := pt.text
		if pt.ref != "" {
			img, cols, rows, err := fetchPicture(ctx, support, pictures, pt, maxCols)
			if err == nil {
				write("\n")
				pics = append(pics, tui.Picture{Image: img, Row: row, Col: markdownMargin, Cols: cols, Rows: rows})
				// Not empty: the pager trims the empty lines at the end.
				write(strings.Repeat(" \n", rows))
				continue
			}
			markdown = p.instead(pt, err)
		}
		if strings.TrimSpace(Undim(markdown)) == "" {
			continue
		}
		rendered, err := p.renderMarkdown(markdown, width)
		if err != nil {
			return "", nil, err
		}
		write(rendered)
	}
	return text.String(), pics, nil
}

// markdownMargin is the left margin of Glamour's styles, in cells.
const markdownMargin = 2

// pictureLine is a Markdown image alone on its line, with BusyPeople's
// display width after it: ![alt](url "title"){width=320}.
var pictureLine = regexp.MustCompile(`^!\[([^\]]*)\]\((\S+)(?:\s+"[^"]*")?\)(?:\{width=(\d+)\})?\s*$`)

// DiagramPrefix and MathPrefix start the refs of the Mermaid diagrams
// (```mermaid blocks) and math blocks ($$ ... $$) of Markdown, their
// source after it: given among the prefixes of MarkdownPictures, they are
// drawn as pictures, and shown as their source when they can't be.
const (
	DiagramPrefix = "x-busypeople-render:mermaid:"
	MathPrefix    = "x-busypeople-render:math:"
)

// part is a piece of Markdown: text, or a picture (ref set), source
// holding the Markdown of a diagram or math block drawn as one.
type part struct {
	text   string
	ref    string
	alt    string
	width  int
	source string
	// dimmed is that a picture is in a block to dim (DimBlock): the text
	// shown instead is.
	dimmed bool
}

// splitPictures cuts markdown around the pictures alone on their line
// whose URL starts with one of prefixes, outside code blocks, and around
// the Mermaid and math blocks when prefixes hold DiagramPrefix and
// MathPrefix.
func splitPictures(markdown string, prefixes []string) []part {
	var parts []part
	var text, block strings.Builder
	fence, drawn := "", ""
	flush := func() {
		if text.Len() > 0 {
			parts = append(parts, part{text: text.String()})
			text.Reset()
		}
	}
	for line := range strings.Lines(markdown) {
		trimmed := strings.TrimSpace(line)
		switch {
		case drawn != "":
			block.WriteString(line)
			if trimmed == fence {
				parts = append(parts, drawnPart(drawn, block.String()))
				drawn, fence = "", ""
				block.Reset()
			}
			continue
		case fence != "":
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		case trimmed == "```mermaid" && hasPrefix(DiagramPrefix, prefixes):
			flush()
			fence, drawn = "```", DiagramPrefix
			block.WriteString(line)
			continue
		case trimmed == "$$" && hasPrefix(MathPrefix, prefixes):
			flush()
			fence, drawn = "$$", MathPrefix
			block.WriteString(line)
			continue
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:3]
		default:
			if m := pictureLine.FindStringSubmatch(trimmed); m != nil && hasPrefix(m[2], prefixes) {
				flush()
				width, _ := strconv.Atoi(m[3])
				parts = append(parts, part{ref: m[2], alt: m[1], width: width})
				continue
			}
		}
		text.WriteString(line)
	}
	// A block left open is text.
	text.WriteString(block.String())
	flush()
	if len(parts) == 0 {
		parts = append(parts, part{})
	}
	splitDim(parts)
	return parts
}

// splitDim has each of parts hold whole blocks to dim: those a picture cuts
// end before it, and start again after it.
func splitDim(parts []part) {
	open := false
	for i := range parts {
		pt := &parts[i]
		if pt.ref != "" {
			pt.dimmed = open
			continue
		}
		if open {
			pt.text = blockStart + "\n\n" + pt.text
		}
		open = strings.LastIndex(pt.text, blockStart) > strings.LastIndex(pt.text, blockEnd)
		if open && i < len(parts)-1 {
			pt.text += "\n\n" + blockEnd + "\n\n"
		}
	}
}

// drawnPart is the picture of a Mermaid or math block, its Markdown
// block: the ref is prefix, then the source between its fences.
func drawnPart(prefix, block string) part {
	lines := strings.Split(strings.TrimSuffix(block, "\n"), "\n")
	source := strings.Join(lines[1:len(lines)-1], "\n")
	alt := "diagram"
	if prefix == MathPrefix {
		alt = "formula"
	}
	return part{ref: prefix + source, alt: alt, source: block}
}

// hasPrefix tells whether s starts with one of prefixes.
func hasPrefix(s string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

// joinParts is the Markdown of parts, pictures written by text.
func joinParts(parts []part, text func(part) string) string {
	var b strings.Builder
	for _, pt := range parts {
		if pt.ref == "" {
			b.WriteString(pt.text)
			continue
		}
		b.WriteString(text(pt))
		b.WriteString("\n")
	}
	return b.String()
}

// placeholder is the text of a picture not drawn: a diagram's or
// formula's source, else [image: name].
func (p *Printer) placeholder(pt part) string {
	if pt.dimmed {
		pt.dimmed = false
		return DimBlock(p.placeholder(pt)) + "\n"
	}
	if pt.source != "" {
		return pt.source
	}
	if p.locale == nil {
		return fmt.Sprintf("*[image: %s]*\n", pt.alt)
	}
	name := pt.alt
	if name == "" {
		name = p.locale.Get("picture")
	}
	return fmt.Sprintf("*%s*\n", p.locale.Get("[image: %s]", name))
}

// imageSupport tells, once, how the terminal draws pictures; ok is false
// when it can't.
func (p *Printer) imageSupport() (images.Support, bool) {
	p.imagesOnce.Do(func() {
		if p.images == nil {
			return
		}
		if s, err := p.images(); err == nil {
			p.support = &s
		}
	})
	if p.support == nil {
		return images.Support{}, false
	}
	return *p.support, true
}

// fetchPicture fetches the picture of pt and gives its size in cells, at
// most maxCols wide.
func fetchPicture(
	ctx context.Context,
	support images.Support,
	pictures Pictures,
	pt part,
	maxCols int,
) (image.Image, int, int, error) {
	cw, _ := support.Cells()
	if pt.width > 0 {
		maxCols = min(maxCols, (pt.width+cw-1)/cw)
	}
	img, err := pictures(ctx, pt.ref, maxCols*cw)
	if err != nil {
		return nil, 0, 0, err
	}
	cols, rows := support.Box(img, maxCols)
	return img, cols, rows, nil
}

// picture fetches and encodes the picture of pt, at most maxCols wide,
// indented by Glamour's margin.
func (p *Printer) picture(
	ctx context.Context,
	support images.Support,
	pictures Pictures,
	pt part,
	maxCols int,
) (string, error) {
	img, cols, rows, err := fetchPicture(ctx, support, pictures, pt, maxCols)
	if err != nil {
		return "", err
	}
	drawn, err := support.Encode(img, cols, rows)
	if err != nil {
		return "", err
	}
	margin := strings.Repeat(" ", markdownMargin)
	if support.Protocol == images.Blocks || support.Protocol == images.Auto {
		return "\n" + margin + strings.ReplaceAll(strings.TrimSuffix(drawn, "\n"), "\n", "\n"+margin) + "\n", nil
	}
	return "\n" + margin + drawn, nil
}

// printMarkdown renders markdown with Glamour and prints it, unpaged.
func (p *Printer) printMarkdown(markdown string) error {
	if strings.TrimSpace(Undim(markdown)) == "" {
		return nil
	}
	rendered, err := p.RenderMarkdown(markdown)
	if err != nil {
		return err
	}
	if _, err = io.WriteString(p.styled(), rendered); err != nil {
		return fmt.Errorf("failed to write the text: %w", err)
	}
	return nil
}
