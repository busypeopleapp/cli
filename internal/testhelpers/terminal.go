package testhelpers

import (
	"bytes"
	"fmt"
	"io"
	"sync"
	"testing"
)

// Terminal says how a FakeTerminal answers the queries of Bubble Tea's
// image check. A zero Terminal answers none of them.
type Terminal struct {
	// Kitty answers the kitty graphics query with OK.
	Kitty bool
	// Name is the answer to XTVERSION ("kitty(0.40.1)"); none when empty.
	Name string
	// Attributes is the answer to the primary device attributes ("62;4",
	// 4 being Sixel); none when empty.
	Attributes string
	// CellWidth and CellHeight are the cell size in pixels; none when 0.
	CellWidth, CellHeight int
}

// FakeTerminal is a terminal for programs under test: what they write goes
// to Out, which answers the queries it recognizes on In, as t says.
type FakeTerminal struct {
	In  io.Reader
	Out io.Writer

	term     Terminal
	w        *io.PipeWriter
	mu       sync.Mutex
	written  bytes.Buffer
	answered map[string]bool
}

// NewFakeTerminal returns a fake terminal answering as term. It is closed
// with the test.
func NewFakeTerminal(t *testing.T, term Terminal) *FakeTerminal {
	t.Helper()
	r, w := io.Pipe()
	f := &FakeTerminal{In: r, term: term, w: w, answered: map[string]bool{}}
	f.Out = fakeOut{f}
	t.Cleanup(func() { _ = w.Close() })
	return f
}

// Written returns everything written to the terminal so far.
func (f *FakeTerminal) Written() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.written.String()
}

type fakeOut struct{ f *FakeTerminal }

func (o fakeOut) Write(p []byte) (int, error) {
	f := o.f
	f.mu.Lock()
	f.written.Write(p)
	var answers bytes.Buffer
	t := f.term
	once := func(key string, query string, answer string) {
		if answer != "" && !f.answered[key] && bytes.Contains(p, []byte(query)) {
			f.answered[key] = true
			answers.WriteString(answer)
		}
	}
	if t.Kitty {
		once("kitty", "i=7577", "\x1b_Gi=7577;OK\x1b\\")
	}
	if t.Name != "" {
		once("name", "\x1b[>q", "\x1bP>|"+t.Name+"\x1b\\")
	}
	if t.CellWidth > 0 && bytes.Contains(p, []byte("\x1b[16t")) {
		fmt.Fprintf(&answers, "\x1b[6;%d;%dt", t.CellHeight, t.CellWidth)
	}
	if t.Attributes != "" {
		for range bytes.Count(p, []byte("\x1b[c")) {
			fmt.Fprintf(&answers, "\x1b[?%sc", t.Attributes)
		}
	}
	f.mu.Unlock()
	if answers.Len() > 0 {
		// The program reads its answers while it writes.
		go func(b []byte) { _, _ = f.w.Write(b) }(answers.Bytes())
	}
	return len(p), nil
}
