package docs

import (
	"context"
	"errors"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// explorer is bp d ls in the interactive mode, a file explorer: a table of
// a folder's content where Enter opens a folder or a page, and Backspace
// goes up to the parent folder.
type explorer struct {
	ctx   context.Context //nolint:containedctx // The view's commands load folders.
	st    *app.State
	o     *opened
	env   tui.Env
	depth int
	// folder is the folder shown, nil for the root, at path.
	folder  *api.DocumentsFolderOutput
	path    string
	entries []refs.Entry
	table   *tui.Table
	size    *tea.WindowSizeMsg
}

// folderMsg is a folder loaded, to show in place of the current one;
// from is the folder to select, the one left going up.
type folderMsg struct {
	folder  *api.DocumentsFolderOutput
	path    string
	entries []refs.Entry
	from    uuid.UUID
	err     error
}

// explore opens the explorer on folder (nil: the root), listing depth
// levels under it (-1: all).
func (o *opened) explore(
	ctx context.Context,
	st *app.State,
	env tui.Env,
	folder *api.DocumentsFolderOutput,
	depth int,
) error {
	entries, err := o.r.Walk(ctx, folderID(folder), depth)
	if err != nil {
		return err
	}
	e := &explorer{
		ctx: ctx, st: st, o: o, env: env, depth: depth,
		folder: folder, path: o.r.FolderPath(ctx, folder), entries: entries,
	}
	e.show(uuid.Nil)
	_, err = env.Run(ctx, e)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// Init starts nothing.
func (e *explorer) Init() tea.Cmd {
	return nil
}

// Update shows the folders loaded, and hands the rest to the table.
func (e *explorer) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		e.size = &msg
	case folderMsg:
		if msg.err != nil {
			return e, func() tea.Msg { return tui.StatusMsg{Text: msg.err.Error(), Level: tui.StatusBad} }
		}
		e.folder, e.path, e.entries = msg.folder, msg.path, msg.entries
		e.show(msg.from)
		return e, nil
	}
	_, cmd := e.table.Update(msg)
	return e, cmd
}

// View draws the table.
func (e *explorer) View() tea.View {
	return e.table.View()
}

// show makes the table of the current folder, the folder from selected.
func (e *explorer) show(from uuid.UUID) {
	loc := e.st.Locale
	rows, pages := entryRows(e.st, e.entries, e.depth != 0)
	for i := range rows {
		rows[i] = rows[i][1:] // the id helps no one browsing: bp d ls keeps it
	}
	for i := range pages {
		if pages[i].id != uuid.Nil {
			pages[i].path = e.o.ws.Host + refs.PathSeparator + joinPath(e.path, e.entries[i].Path)
		}
	}
	title := refs.PathSeparator + e.path
	e.table = tui.NewTable(e.env, entryColumns(e.st)[1:], rows).Title(loc.Get("Pages in %s", title)).
		OnOpen(func(row int) tea.Cmd {
			if f := e.entries[row].Folder; f != nil {
				return e.load(f, joinPath(e.path, e.entries[row].Path), uuid.Nil)
			}
			return openPage(e.ctx, e.st, e.o, e.env, pages[row])
		}).
		OnPreview(func(row int) tea.Cmd {
			if e.entries[row].Folder != nil {
				return nil
			}
			return previewPage(e.ctx, e.st, e.o, e.env, pages[row])
		}).
		Actions(tui.Action{
			Key:    key.NewBinding(key.WithKeys("backspace"), key.WithHelp("⌫", loc.Get("parent folder"))),
			Run:    func(int) tea.Cmd { return e.up() },
			Always: true,
		})
	if e.size != nil {
		e.table.Update(*e.size)
	}
	for i, entry := range e.entries {
		if entry.Folder != nil && entry.Folder.Id == from {
			e.table.Select(i)
		}
	}
}

// load reads folder, at path, to show it; from is the folder to select.
func (e *explorer) load(folder *api.DocumentsFolderOutput, path string, from uuid.UUID) tea.Cmd {
	ctx, r, depth := e.ctx, e.o.r, e.depth
	return func() tea.Msg {
		entries, err := r.Walk(ctx, folderID(folder), depth)
		return folderMsg{folder: folder, path: path, entries: entries, from: from, err: err}
	}
}

// up shows the parent of the current folder; nothing at the root.
func (e *explorer) up() tea.Cmd {
	current := e.folder
	if current == nil {
		return nil
	}
	ctx, r, depth, path := e.ctx, e.o.r, e.depth, parentPath(e.path)
	return func() tea.Msg {
		var parent *api.DocumentsFolderOutput
		if current.Parent != nil {
			var err error
			if parent, err = r.Folder(ctx, current.Parent.String()); err != nil {
				return folderMsg{err: err}
			}
		}
		entries, err := r.Walk(ctx, folderID(parent), depth)
		return folderMsg{folder: parent, path: path, entries: entries, from: current.Id, err: err}
	}
}

// openPage opens the page of a list in the reader.
func openPage(ctx context.Context, st *app.State, o *opened, env tui.Env, p listedPage) tea.Cmd {
	return st.Printer.OpenMarkdown(ctx, env, pageTitle(ctx, o, p), pageMarkdown(o, p),
		refs.PicturePrefixes, o.r.Picture)
}

// previewPage prints the page of a list with its pictures.
func previewPage(ctx context.Context, st *app.State, o *opened, env tui.Env, p listedPage) tea.Cmd {
	return st.Printer.PrintMarkdown(ctx, env, pageTitle(ctx, o, p), pageMarkdown(o, p),
		refs.PicturePrefixes, o.r.Picture)
}

// pageTitle is the title of the page p in the reader: its host and path,
// read when the list doesn't know it.
func pageTitle(ctx context.Context, o *opened, p listedPage) string {
	if p.path != "" {
		return p.path
	}
	return o.r.PageTitle(ctx, p.id, p.name)
}

// pageMarkdown reads the Markdown of the page p.
func pageMarkdown(o *opened, p listedPage) func(ctx context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		text, err := o.r.PageMarkdown(ctx, p.id)
		return text.Markdown, err
	}
}

// folderID is the id of folder, nil for the root.
func folderID(folder *api.DocumentsFolderOutput) *uuid.UUID {
	if folder == nil {
		return nil
	}
	return &folder.Id
}

// joinPath adds the relative path rel to path.
func joinPath(path, rel string) string {
	if path == "" {
		return rel
	}
	return path + refs.PathSeparator + rel
}

// parentPath is the path of the parent of the folder at path.
func parentPath(path string) string {
	parent, _, found := strings.CutLast(path, refs.PathSeparator)
	if !found {
		return "" // A folder of the root.
	}
	return parent
}
