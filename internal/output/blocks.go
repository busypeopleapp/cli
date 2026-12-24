package output

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/tui"
)

// Edit changes the source of what the reader shows: a page, a task's
// description. e edits all of it, or one of its diagrams and formulas.
type Edit struct {
	// Source is the Markdown shown that Change changes: only its diagrams
	// and formulas get an Edit button.
	Source string
	// Editor changes a Markdown text in the user's editor. The terminal is
	// the editor's while it runs.
	Editor func(ctx context.Context, markdown string) (string, error)
	// BlockEditor changes the source of a diagram or formula in the user's
	// editor, in a file of the given extension; bp's own text area does
	// when it is nil.
	BlockEditor func(ctx context.Context, source, extension string) (string, error)
	// Change reads the latest Markdown, gives it to change, and saves what
	// it returns, on the version it read.
	Change func(ctx context.Context, change func(markdown string) (string, error)) (Edited, error)
}

// Edited is what an Edit made: the Markdown to show, and the new
// Edit.Source; Shown is empty when nothing changed.
type Edited struct {
	Shown, Source string
}

// ErrSource is what Pictures returns for a diagram or formula whose source
// can't be drawn.
var ErrSource = errors.New("the source can't be drawn")

// BlockMark starts the line of a diagram's or formula's Edit button in the
// Markdown a Reader is given: two invisible separators, which no text holds.
const BlockMark = "\u2063\u2063"

// drawnPrefixes are the prefixes of the blocks that are drawn from a source.
var drawnPrefixes = []string{DiagramPrefix, MathPrefix}

// editable is a diagram or formula of a text: its ref, and which one it is
// among those of the same ref, from 0.
type editable struct {
	ref string
	nth int
}

// sources counts the diagrams and formulas of markdown, by ref.
func sources(markdown string) map[string]int {
	counts := map[string]int{}
	for _, pt := range splitPictures(markdown, drawnPrefixes) {
		if pt.source != "" {
			counts[pt.ref]++
		}
	}
	return counts
}

// replaceBlock is markdown with source in place of the one of block; ok is
// false when it no longer holds that block.
func replaceBlock(markdown string, block editable, source string) (string, bool) {
	var b strings.Builder
	found, seen := false, 0
	for _, pt := range splitPictures(markdown, drawnPrefixes) {
		if pt.source == "" {
			b.WriteString(pt.text)
			continue
		}
		if pt.ref != block.ref || seen != block.nth {
			if pt.ref == block.ref {
				seen++
			}
			b.WriteString(pt.source)
			continue
		}
		found = true
		seen++
		lines := strings.SplitAfter(strings.TrimSuffix(pt.source, "\n"), "\n")
		b.WriteString(lines[0])
		b.WriteString(source)
		b.WriteString("\n")
		b.WriteString(lines[len(lines)-1])
		if strings.HasSuffix(pt.source, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String(), found
}

// blockEditor edits one diagram or formula, in the user's editor or in a
// text area.
type blockEditor struct {
	p        *Printer
	support  images.Support
	pictures Pictures
	edit     *Edit
	block    editable
	// refused is a source that can't be drawn, saved when asked again.
	refused string
	edited  Edited
}

// run edits the source of the block until it is saved or left; e.edited is
// then what the change made.
func (e *blockEditor) run(ctx context.Context) error {
	env, ok := e.p.Views()
	if !ok {
		return e.p.locale.Errorf("a diagram is edited in the interactive mode")
	}
	title, extension := e.p.locale.Get("Mermaid diagram"), "mmd"
	if strings.HasPrefix(e.block.ref, MathPrefix) {
		title, extension = e.p.locale.Get("LaTeX formula"), "tex"
	}
	source := blockSource(e.block.ref)
	if e.edit.BlockEditor != nil {
		return e.runEditor(ctx, env, source, extension)
	}
	area := tui.NewSource(env, title, source, func(text string) error {
		err := e.save(ctx, text)
		if errors.Is(err, ErrSource) {
			return e.p.locale.Errorf(
				"this source can't be drawn: check its syntax, or press ctrl+s again to save it anyway")
		}
		return err
	})
	if _, err := env.Run(ctx, area); err != nil && !errors.Is(err, tui.ErrAborted) {
		return err
	}
	return nil
}

// refusal is what the user does with a text that couldn't be saved.
type refusal int

const (
	// editAgain is first: the menu starts on it.
	editAgain refusal = iota
	saveAnyway
	// leaveText is also the end of a text that was saved.
	leaveText
)

// runEditor edits source in the user's editor. When what it wrote can't be
// saved, the user is told why, and the editor opens again on that text
// unless they save it anyway or leave it.
func (e *blockEditor) runEditor(ctx context.Context, env tui.Env, source, extension string) error {
	text := source
	for {
		written, err := e.edit.BlockEditor(ctx, text+"\n", extension)
		if err != nil {
			return err
		}
		text = strings.TrimRight(written, " \t\r\n")
		if text == strings.TrimRight(source, " \t\r\n") {
			return nil
		}
		// Only the user's choice saves a source that can't be drawn, not
		// quitting the editor twice on it.
		e.refused = ""
		next, err := e.saveOrAsk(ctx, env, text)
		if err != nil || next != editAgain {
			return err
		}
	}
}

// saveOrAsk saves text, or says why it can't be and asks what to do with it.
func (e *blockEditor) saveOrAsk(ctx context.Context, env tui.Env, text string) (refusal, error) {
	loc := e.p.locale
	for {
		err := e.save(ctx, text)
		if err == nil {
			return leaveText, nil
		}
		reason := err.Error()
		options := []tui.Option[refusal]{{Label: loc.Get("Edit it again"), Value: editAgain}}
		if errors.Is(err, ErrSource) {
			reason = loc.Get("This source can't be drawn: check its syntax.")
			options = append(options, tui.Option[refusal]{Label: loc.Get("Save it anyway"), Value: saveAnyway})
		}
		options = append(options, tui.Option[refusal]{Label: loc.Get("Leave without your changes"), Value: leaveText})
		next, err := tui.Pick(ctx, env, reason, options)
		if errors.Is(err, tui.ErrAborted) {
			return leaveText, nil
		}
		if err != nil || next != saveAnyway {
			return next, err
		}
	}
}

// save checks that source can be drawn, then saves it in place of the
// block's. One that can't be is refused with ErrSource, then saved the
// second time.
func (e *blockEditor) save(ctx context.Context, source string) error {
	loc := e.p.locale
	source = strings.TrimRight(source, " \t\n")
	prefix, fence := DiagramPrefix, "```"
	if strings.HasPrefix(e.block.ref, MathPrefix) {
		prefix, fence = MathPrefix, "$$"
	}
	if strings.TrimSpace(source) == "" {
		return loc.Errorf("it is empty: remove the block by editing the whole text (e)")
	}
	for line := range strings.Lines(source) {
		if strings.HasPrefix(strings.TrimSpace(line), fence) {
			return loc.Errorf("a line can't start with %s, which ends the block", fence)
		}
	}
	if e.pictures != nil && source != e.refused {
		_, err := e.pictures(ctx, prefix+source, pictureWidth(e.support))
		if errors.Is(err, ErrSource) {
			e.refused = source
			return err
		}
	}
	edited, err := e.edit.Change(ctx, func(markdown string) (string, error) {
		changed, ok := replaceBlock(markdown, e.block, source)
		if !ok {
			return "", loc.Errorf("someone changed this block meanwhile: copy your text, leave and read it again")
		}
		return changed, nil
	})
	if err != nil {
		return err
	}
	e.edited = edited
	return nil
}

// blockSource is the source a diagram's or formula's ref holds.
func blockSource(ref string) string {
	return strings.TrimPrefix(strings.TrimPrefix(ref, DiagramPrefix), MathPrefix)
}

// pictureWidth is the width in pixels pictures are fetched at for a reader.
func pictureWidth(support images.Support) int {
	cw, _ := support.Cells()
	return maxTextWidth * cw
}

// instead is the text of pt, whose picture failed with err: its
// placeholder, and that its source can't be drawn when that is the reason.
func (p *Printer) instead(pt part, err error) string {
	text := p.placeholder(pt)
	if !errors.Is(err, ErrSource) || p.locale == nil {
		return text
	}
	return fmt.Sprintf("%s\n> ⚠  %s\n", text, p.locale.Get("This source can't be drawn: check its syntax."))
}
