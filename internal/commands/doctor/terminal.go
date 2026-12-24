package doctor

import (
	"context"
	"fmt"

	"github.com/charmbracelet/colorprofile"

	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/output"
)

func (d *doctor) output() output.Check {
	c := output.Check{ID: "terminal.output", Label: d.loc.Get("Output"), Status: output.CheckOK}
	switch d.st.Printer.Mode() {
	case output.Interactive:
		c.Detail = d.loc.Get("interactive")
	case output.Plain:
		c.Detail = d.loc.Get("plain text (no terminal, -n, CI or the output preference)")
	case output.JSON, output.JSONL:
		c.Detail = d.loc.Get("JSON")
	}
	return c
}

func (d *doctor) colors() output.Check {
	c := output.Check{ID: "terminal.colors", Label: d.loc.Get("Colors"), Status: output.CheckOK}
	profile := d.st.Printer.Profile()
	switch profile {
	case colorprofile.TrueColor:
		c.Detail = d.loc.Get("16 million colors")
	case colorprofile.ANSI256:
		c.Detail = d.loc.Get("256 colors")
	case colorprofile.ANSI:
		c.Detail = d.loc.Get("16 colors")
	case colorprofile.Unknown, colorprofile.NoTTY, colorprofile.ASCII:
		c.Detail = d.loc.Get("none")
	}
	if d.st.Printer.Mode() == output.Interactive {
		mode := d.loc.Get("dark background")
		if !d.st.Printer.Theme().Dark {
			mode = d.loc.Get("light background")
		}
		if d.st.Config.Theme != "" {
			mode = d.loc.Get("%s, set by theme in config.toml", mode)
		}
		c.Detail += ", " + mode
	}
	return c
}

func (d *doctor) size() output.Check {
	c := output.Check{ID: "terminal.size", Label: d.loc.Get("Size"), Status: output.CheckOK}
	width, height, ok := d.st.Printer.Size()
	if !ok {
		c.Status, c.Detail = output.CheckSkipped, d.loc.Get("not a terminal")
		return c
	}
	c.Detail = d.loc.Get("%d columns, %d rows", width, height)
	return c
}

// images checks how the terminal draws pictures. It asks the terminal, so
// it only runs in one.
func (d *doctor) images(ctx context.Context) output.Check {
	c := output.Check{ID: "terminal.images", Label: d.loc.Get("Images"), Status: output.CheckOK}
	if d.st.NoImages {
		c.Status, c.Detail = output.CheckSkipped, d.loc.Get("turned off (--no-images)")
		return c
	}
	in, out, ok := d.terminals()
	if !ok {
		c.Status, c.Detail = output.CheckSkipped, d.loc.Get("not a terminal")
		return c
	}
	support, err := images.Detect(ctx, images.Terminal{
		In: in, Out: out, Getenv: d.st.Getenv, Forced: d.st.ImageProtocol(),
	})
	if err != nil {
		c.Status, c.Detail = output.CheckWarning, err.Error()
		return c
	}
	c.Detail = d.loc.Get("%s, cells of %s pixels", d.protocolName(support.Protocol),
		fmt.Sprintf("%d×%d", support.CellWidth, support.CellHeight))
	if support.Forced {
		c.Detail = d.loc.Get("%s, set by images in config.toml or BP_IMAGES", c.Detail)
	}
	if support.Protocol == images.Blocks && !support.Forced {
		c.Status = output.CheckWarning
		switch {
		case d.st.Getenv("TERM_PROGRAM") == "vscode":
			c.Hint = d.loc.Get(
				"in VS Code, turn on terminal.integrated.enableImages, and GPU acceleration (terminal.integrated.gpuAcceleration not off), then open a new terminal",
			)
		case d.st.Getenv("TMUX") != "":
			c.Hint = d.loc.Get("run: tmux set -g allow-passthrough on")
		default:
			c.Hint = d.loc.Get(
				"this terminal shows no sharp pictures: kitty, Ghostty, WezTerm, iTerm2, foot and Windows Terminal do",
			)
		}
	}
	return c
}

// protocolName is how the images check names a protocol.
func (d *doctor) protocolName(p images.Protocol) string {
	switch p {
	case images.Kitty:
		return d.loc.Get("kitty graphics")
	case images.ITerm:
		return d.loc.Get("iTerm2 images")
	case images.Sixel:
		return d.loc.Get("Sixel")
	case images.Blocks, images.Auto:
	}
	return d.loc.Get("half-blocks, blurry")
}
