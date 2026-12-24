package output

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	"github.com/charmbracelet/colorprofile"
)

// progressBarWidth is the width of the progress bar, its percentage
// included.
const progressBarWidth = 36

// clearLine moves to the start of the line and clears it.
const clearLine = "\r\x1b[2K"

// Progress shows how a long task goes, on stderr, in the interactive mode
// only (and when stderr is a terminal): a spinner and a label, and a bar
// when the total is known. Otherwise its methods do nothing. It is also an
// [io.Writer] that counts the bytes written to it, to follow a copy with
// [io.TeeReader] or [io.MultiWriter].
type Progress struct {
	mu      sync.Mutex
	w       io.Writer
	profile colorprofile.Profile
	label   string
	total   int64
	done    int64
	frame   int
	frames  []string
	bar     progress.Model
	stop    chan struct{}
	stopped chan struct{}
	once    sync.Once
}

// Progress starts showing the progress of a task; total is its size, or 0
// when it is unknown (a spinner only). Call Done when it ends.
func (p *Printer) Progress(label string, total int64) *Progress {
	pr := &Progress{label: label, total: total}
	if p.mode != Interactive || !p.errTerminal {
		return pr
	}
	theme := p.Theme()
	pr.w, pr.profile = p.errOut, p.profileOf(p.errOut)
	pr.frames = make([]string, len(spinner.MiniDot.Frames))
	for i, f := range spinner.MiniDot.Frames {
		pr.frames[i] = theme.Heading().Render(f)
	}
	pr.bar = progress.New(progress.WithWidth(progressBarWidth), progress.WithColors(theme.Accent))
	pr.stop = make(chan struct{})
	pr.stopped = make(chan struct{})
	pr.draw()
	go pr.run(spinner.MiniDot.FPS)
	return pr
}

// Add counts n more done.
func (pr *Progress) Add(n int64) {
	pr.mu.Lock()
	pr.done += n
	pr.mu.Unlock()
}

// Set sets how much is done.
func (pr *Progress) Set(done int64) {
	pr.mu.Lock()
	pr.done = done
	pr.mu.Unlock()
}

// SetTotal sets the size of the task, 0 when it is unknown.
func (pr *Progress) SetTotal(total int64) {
	pr.mu.Lock()
	pr.total = total
	pr.mu.Unlock()
}

// SetLabel changes the label.
func (pr *Progress) SetLabel(label string) {
	pr.mu.Lock()
	pr.label = label
	pr.mu.Unlock()
}

// Write counts len(b) bytes done; it never fails.
func (pr *Progress) Write(b []byte) (int, error) {
	pr.Add(int64(len(b)))
	return len(b), nil
}

// Done stops showing the progress and clears its line. It may be called
// more than once.
func (pr *Progress) Done() {
	if pr.w == nil {
		return
	}
	pr.once.Do(func() {
		close(pr.stop)
		<-pr.stopped
		pr.draw()
		pr.mu.Lock()
		_, _ = io.WriteString(pr.w, clearLine)
		pr.mu.Unlock()
	})
}

func (pr *Progress) run(every time.Duration) {
	defer close(pr.stopped)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-pr.stop:
			return
		case <-ticker.C:
			pr.draw()
		}
	}
}

func (pr *Progress) draw() {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	var sb strings.Builder
	sb.WriteString(pr.frames[pr.frame%len(pr.frames)])
	pr.frame++
	sb.WriteString(" ")
	sb.WriteString(pr.label)
	if pr.total > 0 {
		sb.WriteString(" ")
		sb.WriteString(pr.bar.ViewAs(min(float64(pr.done)/float64(pr.total), 1)))
	}
	// The colors go through the terminal's profile, the cursor moves don't.
	var line bytes.Buffer
	line.WriteString(clearLine)
	_, _ = io.WriteString(&colorprofile.Writer{Forward: &line, Profile: pr.profile}, sb.String())
	_, _ = pr.w.Write(line.Bytes())
}
