package testhelpers

import (
	"io"
	"sync"
	"time"
)

// keyPause is how long Keys waits before each part: long enough for a
// form to move to its next field.
const keyPause = 100 * time.Millisecond

// Keys returns a reader of keys typed part by part, a pause before each,
// as a user does: a form moves its focus between reads, and keys sent at
// once would reach the field they leave. One program reads it: one that
// quits can't cancel a read of it, as it does on a terminal.
func Keys(parts ...string) io.Reader {
	return &keys{parts: parts}
}

type keys struct {
	mu    sync.Mutex
	parts []string
}

func (k *keys) Read(p []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.parts) == 0 {
		// Wait for the program to quit rather than end its input.
		time.Sleep(time.Minute)
		return 0, io.EOF
	}
	time.Sleep(keyPause)
	n := copy(p, k.parts[0])
	if n < len(k.parts[0]) {
		k.parts[0] = k.parts[0][n:]
	} else {
		k.parts = k.parts[1:]
	}
	return n, nil
}
