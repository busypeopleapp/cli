package output

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"charm.land/glamour/v2"
	"github.com/charmbracelet/colorprofile"

	"busypeople.tech/cli/internal/tui"
)

// maxTextWidth is the widest the interactive mode wraps text, for lines
// that stay readable on wide terminals.
const maxTextWidth = 120

// defaultLess is what less is told when LESS is not set: quit when the
// text fits one screen, keep colors, don't clear the screen.
const defaultLess = "FRX"

// Markdown prints long text written in Markdown, like a page or a task's
// description: raw in the JSON modes; otherwise rewritten (Rewrite), as
// is in plain text, and rendered by Glamour in the interactive mode,
// through the reader (Options.Reader), else the pager, when it is taller
// than the terminal.
func (p *Printer) Markdown(ctx context.Context, raw any, markdown string) error {
	if p.mode == JSON || p.mode == JSONL {
		return p.json(raw)
	}
	return p.markdown(ctx, p.rewritten(ctx, markdown), nil)
}

// Rewrite sets how Markdown is rewritten before it is shown, in every
// mode but JSON: the commands of a workspace turn BusyPeople's links and
// blocks into names, tables and text (blocks.Render).
func (p *Printer) Rewrite(rewrite func(ctx context.Context, markdown string) string) {
	p.rewrite = rewrite
}

// KeepBreaks shows the line breaks of the Markdown rendered from now on,
// which joins lines otherwise: the messages of chats are written so.
func (p *Printer) KeepBreaks() {
	p.breaks = true
}

// rewritten is markdown rewritten for the terminal, when a rewrite is set,
// without the marks of Dim and DimBlock where nothing can be dimmed.
func (p *Printer) rewritten(ctx context.Context, markdown string) string {
	if p.rewrite != nil {
		markdown = p.rewrite(ctx, markdown)
	}
	if !p.colors() {
		return Undim(markdown)
	}
	return markdown
}

// markdown prints markdown, already rewritten, in the plain or
// interactive mode; in the reader, e edits it with edit.
func (p *Printer) markdown(ctx context.Context, markdown string, edit *Edit) error {
	if p.mode == Plain {
		if !strings.HasSuffix(markdown, "\n") {
			markdown += "\n"
		}
		if _, err := io.WriteString(p.out, markdown); err != nil {
			return fmt.Errorf("failed to write the text: %w", err)
		}
		return nil
	}
	rendered, err := p.RenderMarkdown(markdown)
	if err != nil {
		return err
	}
	if _, views := p.Views(); views && p.reader != nil && (p.inside || p.tall(rendered)) {
		return p.read(ctx, "", markdown, nil, nil, edit)
	}
	return p.Page(ctx, rendered)
}

// RenderMarkdown renders Markdown for the terminal, with the theme's
// Glamour style, wrapped to the terminal's width.
func (p *Printer) RenderMarkdown(markdown string) (string, error) {
	width := maxTextWidth
	if w, _, ok := p.Size(); ok {
		width = min(w, maxTextWidth)
	}
	return p.renderMarkdown(markdown, width)
}

// Page prints styled text; in the interactive mode, text taller than the
// terminal goes through the pager command when one is set (the pager
// preference, $PAGER; "cat" for none), through bp's own pager otherwise.
func (p *Printer) Page(ctx context.Context, text string) error {
	_, height, ok := p.Size()
	argv := strings.Fields(p.pager)
	env, views := p.Views()
	switch {
	case p.inside && views && (!p.tall(text) || (len(argv) > 0 && argv[0] == "cat")):
		_, err := env.Run(ctx, tui.NewPager(env, "", text).Wrap())
		return err
	case !ok || strings.Count(text, "\n") < height-1 || (len(argv) > 0 && argv[0] == "cat"):
	case len(argv) > 0:
		return p.runPager(ctx, argv, text)
	case views:
		_, err := env.Run(ctx, tui.NewPager(env, "", text))
		return err
	}
	if _, err := io.WriteString(p.styled(), text); err != nil {
		return fmt.Errorf("failed to write the text: %w", err)
	}
	return nil
}

// renderMarkdown is RenderMarkdown, wrapped to width.
func (p *Printer) renderMarkdown(markdown string, width int) (string, error) {
	options := []glamour.TermRendererOption{
		glamour.WithStandardStyle(p.Theme().GlamourStyle()),
		glamour.WithWordWrap(width),
	}
	if p.breaks {
		options = append(options, glamour.WithPreservedNewLines())
	}
	r, err := glamour.NewTermRenderer(options...)
	if err != nil {
		return "", fmt.Errorf("failed to render the text: %w", err)
	}
	// Without their notes, which would count in the width of the lines.
	out, err := r.Render(dimmable.ReplaceAllString(markdown, dimStart+"$1"+dimEnd))
	if err != nil {
		return "", fmt.Errorf("failed to render the text: %w", err)
	}
	return p.dimBlocks(p.dim(out)), nil
}

// runPager pipes text to the pager command argv, with LESS=FRX when LESS
// is not set.
func (p *Printer) runPager(ctx context.Context, argv []string, text string) error {
	var buf bytes.Buffer
	if _, err := io.WriteString(&colorprofile.Writer{Forward: &buf, Profile: p.profileOf(p.out)}, text); err != nil {
		return fmt.Errorf("failed to write the text: %w", err)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // the user's own pager.
	cmd.Stdin = &buf
	cmd.Stdout = p.out
	cmd.Stderr = p.errOut
	if p.getenv("LESS") == "" {
		cmd.Env = append(os.Environ(), "LESS="+defaultLess)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to run the pager %q: %w", argv[0], err)
	}
	return nil
}
