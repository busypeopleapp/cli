package output

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/glow/v3/ui"
	"charm.land/glow/v3/utils"
	"github.com/charmbracelet/log"

	"busypeople.tech/cli/internal/images"
)

// Reading is what a Reader shows: a Markdown file and how to draw it.
type Reading struct {
	// Path is the Markdown file; the pictures it draws sit beside it.
	Path string
	// Style is Glamour's style: dark or light.
	Style string
	// Width is the widest the text wraps, in cells.
	Width uint
	// Breaks keeps the line breaks of the text (Printer.KeepBreaks).
	Breaks bool
	// Pictures is the protocol to draw the pictures the file links to with
	// (kitty, iTerm2 or sixel); they show as text when it is empty.
	Pictures images.Protocol
	// Restyle changes the text once rendered: it dims the blocks of DimBlock.
	Restyle func(rendered string) string
	// Root is the folder Path is shown relative to (the title's folders
	// under it), all of Path when empty.
	Root string
	// Edit, from the e key, changes the text and writes Path again; e does
	// nothing without it.
	Edit func(ctx context.Context) error
	// EditBlock edits the n-th block (from 0) that has a button, a line
	// starting with BlockMark, and writes Path again; nil without any.
	EditBlock func(ctx context.Context, n int) error
}

// Reader shows a Markdown file full screen until the user quits it, or
// until ctx is done.
type Reader func(ctx context.Context, r Reading) error

// glowPictureRows is the most terminal rows a picture takes in glow.
const glowPictureRows = 24

// Glow is the Reader of glow (charm.land/glow): the file in glow's pager,
// searchable, its pictures drawn with the protocol r gives: glow places
// kitty's itself, Bubble Tea draws the iTerm2 and sixel ones as they scroll.
// Leaving the document opens glow's file browser on the file's folder.
func Glow(ctx context.Context, r Reading) error {
	// glow logs with the default logger, to stderr unless its main says
	// otherwise: the lines would be drawn over its status bar.
	log.SetOutput(io.Discard)
	cfg := ui.Config{
		Path:             r.Path,
		GlamourEnabled:   true,
		GlamourStyle:     r.Style,
		GlamourMaxWidth:  r.Width,
		PreserveNewLines: r.Breaks,
		Images:           r.Pictures != images.Auto,
		ImageProtocol:    glowProtocol(r.Pictures),
		ImageMaxRows:     glowPictureRows,
		ReadOnly:         r.Edit == nil,
		Restyle:          r.Restyle,
	}
	if r.Edit != nil {
		cfg.Edit = func(string) tea.ExecCommand { return editRun(func() error { return r.Edit(ctx) }) }
	}
	if r.EditBlock != nil {
		cfg.BlockMark = BlockMark
		cfg.EditBlock = func(n int) tea.ExecCommand {
			return editRun(func() error { return r.EditBlock(ctx, n) })
		}
	}
	if r.Root != "" {
		// glow names the file by its path from the working directory.
		cwd, err := os.Getwd()
		if err == nil && os.Chdir(r.Root) == nil {
			defer func() { _ = os.Chdir(cwd) }()
		}
	}
	prog, stop := ui.NewProgram(cfg, "")
	defer stop()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			prog.Kill()
		case <-done:
		}
	}()
	if _, err := prog.Run(); err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		return fmt.Errorf("failed to run the reader: %w", err)
	}
	return nil
}

// read shows markdown, titled title, in the reader. It is written to a
// temporary folder, removed afterwards, under the folders of title (a
// path like team.example.com/Specs/Roadmap, which the reader shows), with
// its pictures (those alone in their paragraph whose URL starts with one
// of prefixes) saved beside it when the terminal draws them with a protocol
// of glow's (kitty, iTerm2, sixel), as text otherwise. With edit, the
// reader's e key edits its source, or the diagram or formula selected, then
// shows the result.
func (p *Printer) read(
	ctx context.Context,
	title, markdown string,
	prefixes []string,
	pictures Pictures,
	edit *Edit,
) error {
	dir, err := os.MkdirTemp("", "bp-read-")
	if err != nil {
		return fmt.Errorf("failed to create a folder for the reader: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	f := &readFile{p: p, path: filePath(dir, title), prefixes: prefixes, pictures: pictures}
	if err = os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return fmt.Errorf("failed to create a folder for the reader: %w", err)
	}
	support, ok := p.imageSupport()
	f.support = support
	f.draws = ok && pictures != nil && glowProtocol(support.Protocol) != utils.ImageProtocolNone
	if edit != nil {
		f.source = edit.Source
	}
	if err = f.write(ctx, markdown); err != nil {
		return err
	}
	reading := Reading{
		Path:   f.path,
		Style:  p.Theme().GlamourStyle(),
		Width:  maxTextWidth,
		Breaks: p.breaks,
		Root:   dir,

		Restyle: p.dimBlocks,
	}
	// A diagram that can't be drawn may be once edited.
	if f.saved > 0 || (f.draws && len(f.blocks) > 0) {
		reading.Pictures = support.Protocol
	}
	if edit != nil {
		reading.Edit = func(ctx context.Context) error { return f.editAll(ctx, edit) }
		if _, views := p.Views(); views {
			reading.EditBlock = func(ctx context.Context, n int) error { return f.editBlock(ctx, edit, n) }
		}
	}
	return p.reader(ctx, reading)
}

// readFile is the file a reader shows.
type readFile struct {
	p        *Printer
	path     string
	prefixes []string
	pictures Pictures
	support  images.Support
	// draws tells whether the reader draws pictures.
	draws bool
	// saved counts the pictures saved beside the file.
	saved int
	// source is the Markdown shown that can be edited, blocks its diagrams
	// and formulas, in the order of their buttons.
	source string
	blocks []editable
}

// write writes markdown, already rewritten, its pictures beside it and a
// button after each diagram and formula of f.source.
func (f *readFile) write(ctx context.Context, markdown string) error {
	f.blocks = nil
	left, seen := sources(f.source), map[string]int{}
	// The reader renders the text itself, and dims whole blocks only.
	md := joinParts(splitPictures(undim(markdown), f.prefixes), func(pt part) string {
		text := f.picture(ctx, pt)
		if pt.source == "" || seen[pt.ref] >= left[pt.ref] {
			return text
		}
		f.blocks = append(f.blocks, editable{ref: pt.ref, nth: seen[pt.ref]})
		seen[pt.ref]++
		return fmt.Sprintf("%s\n%s%s\n", text, BlockMark, f.p.locale.Get("[ Edit ]"))
	})
	if err := os.WriteFile(f.path, []byte(md), 0o600); err != nil {
		return fmt.Errorf("failed to write the text for the reader: %w", err)
	}
	return nil
}

// picture is the Markdown of the picture pt, saved beside the file, or its
// text when it can't be drawn.
func (f *readFile) picture(ctx context.Context, pt part) string {
	if !f.draws {
		return f.p.placeholder(pt)
	}
	name := fmt.Sprintf("picture-%d.png", f.saved+1)
	if err := savePicture(ctx, f.support, f.pictures, pt, filepath.Join(filepath.Dir(f.path), name)); err != nil {
		return f.p.instead(pt, err)
	}
	f.saved++
	return fmt.Sprintf("![%s](%s)\n", pt.alt, name)
}

// editAll edits the whole source in the user's editor.
func (f *readFile) editAll(ctx context.Context, edit *Edit) error {
	edited, err := edit.Change(ctx, func(markdown string) (string, error) { return edit.Editor(ctx, markdown) })
	if err != nil {
		return err
	}
	return f.show(ctx, edited)
}

// editBlock edits the diagram or formula of button n in a text area.
func (f *readFile) editBlock(ctx context.Context, edit *Edit, n int) error {
	if n < 0 || n >= len(f.blocks) {
		return nil
	}
	e := &blockEditor{p: f.p, support: f.support, pictures: f.pictures, edit: edit, block: f.blocks[n]}
	if err := e.run(ctx); err != nil {
		return err
	}
	return f.show(ctx, e.edited)
}

// show writes what an edit made, if anything.
func (f *readFile) show(ctx context.Context, edited Edited) error {
	if edited.Shown == "" {
		return nil
	}
	f.source = edited.Source
	return f.write(ctx, f.p.rewritten(ctx, edited.Shown))
}

// glowProtocol is glow's name of the protocol p, none for those it doesn't
// draw: half-blocks are too coarse for a page's diagrams and screenshots.
func glowProtocol(p images.Protocol) string {
	switch p {
	case images.Kitty:
		return utils.ImageProtocolKitty
	case images.ITerm:
		return utils.ImageProtocolITerm2
	case images.Sixel:
		return utils.ImageProtocolSixel
	case images.Auto, images.Blocks:
	}
	return utils.ImageProtocolNone
}

// tall tells whether text is taller than the terminal.
func (p *Printer) tall(text string) bool {
	_, height, ok := p.Size()
	return ok && strings.Count(text, "\n") >= height-1
}

// savePicture fetches the picture of pt and saves it as a PNG at path.
func savePicture(ctx context.Context, support images.Support, pictures Pictures, pt part, path string) error {
	img, err := pictures(ctx, pt.ref, pictureWidth(support))
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to save the picture: %w", err)
	}
	if err = png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("failed to save the picture: %w", err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("failed to save the picture: %w", err)
	}
	return nil
}

// filePath is the Markdown file of a page titled title in dir: its
// folders the parts of title before its last /, its name the last part
// with .md, each part keeping its letters, digits, spaces, dashes and
// dots ("page" for a name with none left).
func filePath(dir, title string) string {
	parts := strings.Split(title, "/")
	path := dir
	for _, folder := range parts[:len(parts)-1] {
		if name := cleanName(folder); name != "" {
			path = filepath.Join(path, name)
		}
	}
	name := cleanName(parts[len(parts)-1])
	if name == "" {
		name = "page"
	}
	return filepath.Join(path, name+".md")
}

// cleanName is name without what a file name can't hold.
func cleanName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.' {
			return r
		}
		return -1
	}, name))
	return strings.Trim(name, ".")
}

// editRun is Reading.Edit or EditBlock as a command the reader runs with the terminal
// released.
type editRun func() error

// Run runs the edit.
func (e editRun) Run() error { return e() }

// SetStdin does nothing: the editor uses bp's own streams.
func (editRun) SetStdin(io.Reader) {}

// SetStdout does nothing: the editor uses bp's own streams.
func (editRun) SetStdout(io.Writer) {}

// SetStderr does nothing: the editor uses bp's own streams.
func (editRun) SetStderr(io.Writer) {}
