package testhelpers

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

// dialogWait is how long Dialog waits for a text before it gives up.
const dialogWait = 10 * time.Second

// Dialog is a terminal for a command that runs several forms and views, one
// after the other: Expect waits for a text to show, Type types keys. Its
// keys go to the program that runs, where Keys would lose them to one that
// quit.
type Dialog struct {
	In  io.Reader
	Out io.Writer

	keys *dialogIn
	mu   sync.Mutex
	text strings.Builder
	seen int
}

// NewDialog returns a Dialog, closed with the test.
func NewDialog(t *testing.T) *Dialog {
	t.Helper()
	in := newDialogIn()
	d := &Dialog{In: in, keys: in}
	d.Out = dialogOut{d}
	t.Cleanup(in.end)
	return d
}

// Play answers the questions of a command that runs meanwhile, step by
// step: each is a text to wait for, after the one before, then the keys to
// type. The function it returns waits for the end, and fails the test when
// a text never showed.
func (d *Dialog) Play(t *testing.T, steps ...[2]string) func() {
	t.Helper()
	failed := make(chan string, 1)
	go func() {
		defer close(failed)
		for _, step := range steps {
			if !d.expect(step[0]) {
				failed <- step[0]
				d.keys.write("\x03\x03\x03") // Let the command end.
				return
			}
			if step[1] != "" {
				d.keys.write(step[1])
			}
		}
	}()
	return func() {
		t.Helper()
		if text, bad := <-failed; bad {
			require.Fail(t, "never shown: "+text, d.Text())
		}
	}
}

// Text is all that was shown, without its styles.
func (d *Dialog) Text() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return ansi.Strip(d.text.String())
}

func (d *Dialog) expect(text string) bool {
	for until := time.Now().Add(dialogWait); time.Now().Before(until); time.Sleep(5 * time.Millisecond) {
		shown := d.Text()
		if d.seen > len(shown) {
			d.seen = len(shown)
		}
		if i := strings.Index(shown[d.seen:], text); i >= 0 {
			d.seen += i + len(text)
			time.Sleep(keyPause / 2) // The program may not read keys yet.
			return true
		}
	}
	return false
}

// dialogIn gives keys only to a Read that starts once they are typed; those
// already waiting end without any. A program that quit can't cancel its last
// Read, unless it reads a terminal or, except on Windows, a pipe: that Read
// would take the keys meant for the next program. One that runs reads again.
type dialogIn struct {
	mu    sync.Mutex
	wake  *sync.Cond
	keys  bytes.Buffer
	typed int
	ended bool
}

func newDialogIn() *dialogIn {
	in := &dialogIn{}
	in.wake = sync.NewCond(&in.mu)
	return in
}

func (in *dialogIn) Read(p []byte) (int, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	typed := in.typed
	for typed == in.typed && in.keys.Len() == 0 && !in.ended {
		in.wake.Wait()
	}
	if typed != in.typed {
		return 0, nil
	}
	return in.keys.Read(p) // io.EOF once ended.
}

func (in *dialogIn) write(keys string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.keys.WriteString(keys)
	in.typed++
	in.wake.Broadcast()
}

func (in *dialogIn) end() {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.ended = true
	in.wake.Broadcast()
}

type dialogOut struct{ d *Dialog }

func (o dialogOut) Write(p []byte) (int, error) {
	o.d.mu.Lock()
	defer o.d.mu.Unlock()
	return o.d.text.Write(p)
}
