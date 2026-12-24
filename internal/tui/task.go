package tui

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// taskBarWidth is the width of the progress bar of RunTask.
const taskBarWidth = 36

// ProgressMsg tells how far a task is: Done of Total, Total 0 when it is
// unknown.
type ProgressMsg struct {
	Done  int64
	Total int64
}

// RunTask runs work while showing a spinner and label on one line, and a
// progress bar once work reports a total through report. The line is
// cleared when work returns; Ctrl+C cancels work's context and returns
// ErrAborted.
func RunTask(
	ctx context.Context,
	env Env,
	label string,
	work func(ctx context.Context, report func(done, total int64)) error,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	updates := make(chan ProgressMsg, 1)
	report := func(done, total int64) {
		msg := ProgressMsg{Done: done, Total: total}
		select {
		case updates <- msg:
		default:
			// The view is behind: drop the older update, keep this one.
			select {
			case <-updates:
			default:
			}
			select {
			case updates <- msg:
			default:
			}
		}
	}
	m := &taskView{
		ctx:     ctx,
		env:     env,
		label:   label,
		cancel:  cancel,
		updates: updates,
		spinner: spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(env.Theme.Heading())),
		bar:     progress.New(progress.WithWidth(taskBarWidth), progress.WithColors(env.Theme.Accent)),
		work:    func() error { return work(ctx, report) },
	}
	// Run returns on this goroutine once the program ends: m is safe to read.
	if _, err := env.Run(ctx, m); err != nil {
		return err
	}
	return m.err
}

type taskDoneMsg struct {
	err error
}

type taskView struct {
	ctx      context.Context // the listener stops with the task
	env      Env
	label    string
	cancel   context.CancelFunc
	updates  chan ProgressMsg
	spinner  spinner.Model
	bar      progress.Model
	work     func() error
	progress ProgressMsg
	done     bool
	err      error
}

func (m *taskView) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.listen(), func() tea.Msg { return taskDoneMsg{err: m.work()} })
}

func (m *taskView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case taskDoneMsg:
		m.done, m.err = true, msg.err
		return m, tea.Quit
	case ProgressMsg:
		m.progress = msg
		return m, m.listen()
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.cancel()
			m.done, m.err = true, ErrAborted
			return m, tea.Quit
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)
	return m, cmd
}

func (m *taskView) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	var sb strings.Builder
	sb.WriteString(m.spinner.View())
	sb.WriteString(" ")
	sb.WriteString(m.label)
	if m.progress.Total > 0 {
		sb.WriteString(" ")
		sb.WriteString(m.bar.ViewAs(min(float64(m.progress.Done)/float64(m.progress.Total), 1)))
	}
	return tea.NewView(sb.String())
}

func (m *taskView) listen() tea.Cmd {
	return func() tea.Msg {
		select {
		case update := <-m.updates:
			return update
		case <-m.ctx.Done():
			return nil
		}
	}
}
