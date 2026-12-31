package testhelpers

import (
	"io"
	"os"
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
// after the other: Expect waits for a text to show, Type types keys. In is a
// pipe, which a program that quits stops reading, where Keys would lose the
// keys of the next one.
type Dialog struct {
	In  io.Reader
	Out io.Writer

	keys *os.File
	mu   sync.Mutex
	text strings.Builder
	seen int
}

// NewDialog returns a Dialog, closed with the test.
func NewDialog(t *testing.T) *Dialog {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	d := &Dialog{In: r, keys: w}
	d.Out = dialogOut{d}
	t.Cleanup(func() {
		_ = w.Close()
		_ = r.Close()
	})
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
				_, _ = d.keys.WriteString("\x03\x03\x03") // Let the command end.
				return
			}
			_, _ = d.keys.WriteString(step[1])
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

type dialogOut struct{ d *Dialog }

func (o dialogOut) Write(p []byte) (int, error) {
	o.d.mu.Lock()
	defer o.d.mu.Unlock()
	return o.d.text.Write(p)
}
