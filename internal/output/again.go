package output

import (
	"errors"
	"io"

	"busypeople.tech/cli/internal/images"
)

// errNoImages is that the terminal draws no picture.
var errNoImages = errors.New("the terminal draws no picture")

// Again returns a printer like p for another command run by this bp: without
// what the command running set for itself (Rewrite, KeepBreaks), and the
// terminal is not asked again how it shows things.
func (p *Printer) Again() *Printer {
	again := &Printer{
		mode: p.mode, out: p.out, errOut: p.errOut, jq: p.jq, quiet: p.quiet, noColor: p.noColor,
		errTerminal: p.errTerminal, getenv: p.getenv, size: p.size, pager: p.pager, profile: p.profile,
		stdin: p.stdin, locale: p.locale, reader: p.reader,
	}
	again.themeOnce.Do(func() { again.theme = p.Theme() })
	if p.images != nil {
		again.images = func() (images.Support, error) {
			support, ok := p.imageSupport()
			if !ok {
				return images.Support{}, errNoImages
			}
			return support, nil
		}
	}
	return again
}

// Inside is Again for a command run from a full-screen view, which takes the
// screen back when the command ends: in the interactive mode, all that is
// printed opens in the reader or the pager, however short, until the user
// leaves it. The messages and notices, with no color, go to messages, for
// the view to show.
func (p *Printer) Inside(messages io.Writer) *Printer {
	inside := p.Again()
	inside.inside, inside.quiet = true, false
	inside.errOut, inside.errTerminal = messages, false
	return inside
}

// IsInside tells whether p is one of Inside.
func (p *Printer) IsInside() bool {
	return p.inside
}
