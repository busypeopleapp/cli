package files

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/download"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// view is the interactive list of files: Enter shows one, w downloads it,
// o opens it on this computer and d deletes it.
type view struct {
	ctx   context.Context //nolint:containedctx // The view's commands call the API.
	st    *app.State
	o     *opened
	env   tui.Env
	list  func(ctx context.Context) ([]api.FilesFileOutput, error)
	files []api.FilesFileOutput
	table *tui.Table
}

// doneMsg is what an action did, and the files read again after it when it
// changed them.
type doneMsg struct {
	files   []api.FilesFileOutput
	changed bool
	status  string
	err     error
}

// view opens the view on files, read again with list.
func (o *opened) view(
	ctx context.Context,
	st *app.State,
	env tui.Env,
	files []api.FilesFileOutput,
	list func(ctx context.Context) ([]api.FilesFileOutput, error),
) error {
	loc := st.Locale
	v := &view{ctx: ctx, st: st, o: o, env: env, list: list, files: files}
	binding := func(k, help string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, help)) }
	v.table = tui.NewTable(env, columns(st)[1:], v.rows()).Title(loc.Get("Files")).OnOpen(v.show).Actions(
		tui.Action{Key: binding("w", loc.Get("download")), Run: v.download},
		tui.Action{Key: binding("o", loc.Get("open")), Run: v.openFile},
		tui.Action{Key: binding("d", loc.Get("delete")), Run: v.delete},
	)
	_, err := env.Run(ctx, v)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// Init starts nothing.
func (v *view) Init() tea.Cmd {
	return nil
}

// Update says what an action did, and hands the rest to the table.
func (v *view) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if done, ok := msg.(doneMsg); ok {
		if done.changed {
			v.files = done.files
			v.table.SetRows(v.rows())
		}
		switch {
		case errors.Is(done.err, tui.ErrAborted):
		case done.err != nil:
			v.table.Update(tui.StatusMsg{Text: done.err.Error(), Level: tui.StatusBad})
		default:
			v.table.Update(tui.StatusMsg{Text: done.status, Level: tui.StatusGood})
		}
		return v, nil
	}
	_, cmd := v.table.Update(msg)
	return v, cmd
}

// View draws the table.
func (v *view) View() tea.View {
	return v.table.View()
}

func (v *view) rows() [][]string {
	rows := make([][]string, len(v.files))
	for i := range v.files {
		rows[i] = row(v.st, &v.files[i])[1:]
	}
	return rows
}

// show opens the details of a file in the reader, with its picture.
func (v *view) show(row int) tea.Cmd {
	listed := v.files[row]
	return v.st.Printer.OpenMarkdown(v.ctx, v.env, listed.Name, func(ctx context.Context) (string, error) {
		f, err := v.o.r.File(ctx, listed.Id.String())
		if err != nil {
			return "", err
		}
		return details(v.st, f), nil
	}, []string{refs.ShortFilePrefix}, v.o.r.Picture)
}

// details are the fields of f in Markdown, then its picture.
func details(st *app.State, f *api.FilesFileOutput) string {
	var b strings.Builder
	for _, field := range fields(st, f) {
		b.WriteString("- **")
		b.WriteString(field.Label)
		b.WriteString(":** `")
		b.WriteString(strings.ReplaceAll(field.Value, "`", "'"))
		b.WriteString("`\n")
	}
	if refs.IsPicture(f.MimeType) {
		b.WriteString("\n")
		b.WriteString(refs.FileMarkdown(f))
		b.WriteString("\n")
	}
	return b.String()
}

// download saves a file to the current folder.
func (v *view) download(row int) tea.Cmd {
	return v.act(row, false, func(ctx context.Context, env tui.Env, f *api.FilesFileOutput) (string, error) {
		c := whole(f)
		if err := download.Replace(
			v.st,
			c.name,
			func(question string) error { return confirm(ctx, env, question) },
		); err != nil {
			return "", err
		}
		if err := v.o.save(ctx, v.st, c, c.name); err != nil {
			return "", err
		}
		path, err := filepath.Abs(c.name)
		if err != nil {
			path = c.name
		}
		return v.st.Locale.Get("%s downloaded to %s", f.Name, path), nil
	})
}

// openFile opens a file on this computer.
func (v *view) openFile(row int) tea.Cmd {
	return v.act(row, false, func(ctx context.Context, _ tui.Env, f *api.FilesFileOutput) (string, error) {
		return v.st.Locale.Get("%s opened", f.Name), v.o.openFile(ctx, v.st, f)
	})
}

// delete deletes a file, once confirmed.
func (v *view) delete(row int) tea.Cmd {
	return v.act(row, true, func(ctx context.Context, env tui.Env, f *api.FilesFileOutput) (string, error) {
		if err := confirm(ctx, env, deleteQuestion(v.st, f)); err != nil {
			return "", err
		}
		return v.st.Locale.Get("file %s deleted", f.Name), v.o.delete(ctx, v.st, f)
	})
}

// act runs do on the file of row with the terminal handed to its forms and
// progress, then reads the list again when do changes it.
func (v *view) act(
	row int,
	changes bool,
	do func(ctx context.Context, env tui.Env, f *api.FilesFileOutput) (string, error),
) tea.Cmd {
	f := v.files[row]
	var msg doneMsg
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, env tui.Env) error {
		var err error
		if msg.status, err = do(ctx, env, &f); err != nil || !changes {
			return err
		}
		msg.files, err = v.list(ctx)
		msg.changed = err == nil
		return err
	}, func(err error) tea.Msg {
		msg.err = err
		return msg
	})
}

// confirm asks question; a no is tui.ErrAborted.
func confirm(ctx context.Context, env tui.Env, question string) error {
	yes, err := tui.Confirm(ctx, env, question, false)
	if err == nil && !yes {
		return tui.ErrAborted
	}
	return err
}
