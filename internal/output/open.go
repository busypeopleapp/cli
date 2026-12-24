package output

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/tui"
)

// clearScreen clears the terminal and moves the cursor home.
const clearScreen = "\x1b[2J\x1b[H"

// OpenMarkdown returns a command, for a view, showing the Markdown that
// markdown reads, titled title, in the reader (Options.Reader): pictures
// drawn there with the kitty, iTerm2 and sixel protocols, shown as text
// ([image: name]) otherwise; PrintMarkdown prints them. Without a reader,
// it shows in the pager of views, rendered, its pictures drawn there with
// any protocol.
func (p *Printer) OpenMarkdown(
	ctx context.Context,
	env tui.Env,
	title string,
	markdown func(ctx context.Context) (string, error),
	prefixes []string,
	pictures Pictures,
) tea.Cmd {
	return tui.Exec(ctx, env, func(ctx context.Context, env tui.Env) error {
		return p.open(ctx, env, title, p.markdownOf(ctx, markdown), prefixes, pictures)
	}, nil)
}

// PrintMarkdown returns a command, for a view, printing the Markdown that
// markdown reads, titled title, with its pictures (see MarkdownPictures),
// for the terminals whose reader can't draw them: the view hands the terminal over, the screen
// is cleared, the Markdown printed with its pictures drawn, and Enter goes
// back to the view. Without pictures to draw it opens like OpenMarkdown.
func (p *Printer) PrintMarkdown(
	ctx context.Context,
	env tui.Env,
	title string,
	markdown func(ctx context.Context) (string, error),
	prefixes []string,
	pictures Pictures,
) tea.Cmd {
	return tui.Exec(ctx, env, func(ctx context.Context, env tui.Env) error {
		md := p.markdownOf(ctx, markdown)
		parts := splitPictures(md, prefixes)
		support, ok := p.imageSupport()
		if pictures == nil || !ok || !holdsPictures(parts) {
			return p.open(ctx, env, title, md, prefixes, pictures)
		}
		return p.printOpened(ctx, env, title, support, pictures, parts)
	}, nil)
}

// markdownOf is the Markdown markdown reads, rewritten (Rewrite), or the
// error it returns.
func (p *Printer) markdownOf(ctx context.Context, markdown func(ctx context.Context) (string, error)) string {
	md, err := markdown(ctx)
	if err != nil {
		return p.locale.Get("Can't open it: %v", err)
	}
	return p.rewritten(ctx, md)
}

// open shows md in the reader, or in the pager of views without one.
func (p *Printer) open(
	ctx context.Context,
	env tui.Env,
	title, md string,
	prefixes []string,
	pictures Pictures,
) error {
	if p.reader != nil {
		return p.read(ctx, title, md, prefixes, pictures, nil)
	}
	parts := splitPictures(md, prefixes)
	var pics []tui.Picture
	var text string
	var err error
	support, ok := images.Support{}, false
	if pictures != nil && holdsPictures(parts) {
		support, ok = p.imageSupport()
	}
	if ok {
		env.Images = support.Protocol.Tea()
		text, pics, err = p.pageParts(ctx, support, pictures, parts, textCols(env)-2*markdownMargin, textCols(env))
	} else {
		text, err = p.RenderMarkdown(joinParts(parts, p.placeholder))
	}
	if err != nil {
		text, pics = md, nil
	}
	_, err = env.Run(ctx, tui.NewPager(env, title, text).Pictures(pics...))
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// printOpened prints parts with their pictures on a cleared screen, then
// waits for Enter.
func (p *Printer) printOpened(
	ctx context.Context,
	env tui.Env,
	title string,
	support images.Support,
	pictures Pictures,
	parts []part,
) error {
	if _, err := fmt.Fprintf(env.Out, "%s%s\n", clearScreen, env.Theme.Heading().Render(title)); err != nil {
		return fmt.Errorf("failed to write the title: %w", err)
	}
	if err := p.printParts(ctx, support, pictures, parts, textCols(env)-2*markdownMargin); err != nil {
		return err
	}
	prompt := env.Theme.Faint().Render(p.locale.Get("Enter: back"))
	if _, err := fmt.Fprintf(env.Out, "\n%s", prompt); err != nil {
		return fmt.Errorf("failed to write the prompt: %w", err)
	}
	if env.In == nil {
		return nil
	}
	_, err := bufio.NewReader(env.In).ReadString('\n')
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// textCols is the width of the text in env's terminal, in cells.
func textCols(env tui.Env) int {
	if env.Width > 0 {
		return min(env.Width, maxTextWidth)
	}
	return maxTextWidth
}

// holdsPictures tells whether parts hold a picture.
func holdsPictures(parts []part) bool {
	for _, pt := range parts {
		if pt.ref != "" {
			return true
		}
	}
	return false
}
