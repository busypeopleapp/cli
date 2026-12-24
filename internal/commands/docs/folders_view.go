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
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// folderView is bp folders in the interactive mode: the folders of a
// folder, where Enter goes into one and Backspace up to the parent, and
// keys create, rename, move, trash a folder or show its access.
type folderView struct {
	ctx context.Context //nolint:containedctx // The view's commands call the API.
	st  *app.State
	o   *opened
	env tui.Env
	// folder is the folder shown, nil for the root, at path.
	folder  *api.DocumentsFolderOutput
	path    string
	folders []api.DocumentsFolderOutput
	table   *tui.Table
	size    *tea.WindowSizeMsg
}

// foldersMsg is a folder's folders loaded, to show; selected is the one to
// select, status what to say in the footer.
type foldersMsg struct {
	folder   *api.DocumentsFolderOutput
	path     string
	folders  []api.DocumentsFolderOutput
	selected uuid.UUID
	status   string
	err      error
}

// doneMsg follows an action: the folder to select once the current one
// is read again, and what to say; err when it failed or was left.
type doneMsg struct {
	selected uuid.UUID
	status   string
	err      error
}

// exploreFolders opens the folder view at the root.
func (o *opened) exploreFolders(ctx context.Context, st *app.State, env tui.Env) error {
	tree, err := o.r.Tree(ctx, nil)
	if err != nil {
		return err
	}
	v := &folderView{ctx: ctx, st: st, o: o, env: env, folders: tree.Folders}
	v.show(uuid.Nil)
	_, err = env.Run(ctx, v)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// Init starts nothing.
func (v *folderView) Init() tea.Cmd {
	return nil
}

// Update shows the folders loaded and the end of actions, and hands the
// rest to the table.
func (v *folderView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		v.size = &msg
	case foldersMsg:
		if msg.err != nil {
			return v, status(msg.err.Error(), tui.StatusBad)
		}
		v.folder, v.path, v.folders = msg.folder, msg.path, msg.folders
		v.show(msg.selected)
		if msg.status != "" {
			return v, status(msg.status, tui.StatusGood)
		}
		return v, nil
	case doneMsg:
		switch {
		case errors.Is(msg.err, tui.ErrAborted):
			return v, nil
		case msg.err != nil:
			return v, status(msg.err.Error(), tui.StatusBad)
		}
		return v, v.load(v.folder, v.path, msg.selected, msg.status)
	}
	_, cmd := v.table.Update(msg)
	return v, cmd
}

// View draws the table.
func (v *folderView) View() tea.View {
	return v.table.View()
}

// show makes the table of the current folder, the folder selected
// selected.
func (v *folderView) show(selected uuid.UUID) {
	loc := v.st.Locale
	rows := make([][]string, len(v.folders))
	for i, f := range v.folders {
		restricted := ""
		if f.Restricted {
			restricted = loc.Get("restricted")
		}
		rows[i] = []string{f.Name + refs.PathSeparator, string(f.Access), restricted, day(f.UpdatedAt)}
	}
	columns := []string{loc.Get("NAME"), loc.Get("MY ACCESS"), loc.Get("ACCESS"), loc.Get("UPDATED")}
	binding := func(k, help string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, help)) }
	v.table = tui.NewTable(v.env, columns, rows).Title(loc.Get("Folders in %s", refs.PathSeparator+v.path)).
		OnOpen(func(row int) tea.Cmd {
			f := v.folders[row]
			return v.load(&f, joinPath(v.path, f.Name), uuid.Nil, "")
		}).
		Actions(
			tui.Action{
				Key: key.NewBinding(key.WithKeys("backspace"), key.WithHelp("⌫", loc.Get("parent folder"))),
				Run: func(int) tea.Cmd { return v.up() }, Always: true,
			},
			tui.Action{
				Key: binding("n", loc.Get("new")), Run: func(int) tea.Cmd { return v.create() }, Always: true,
				Enabled: func(int) bool { return canAddTo(v.folder) },
			},
			tui.Action{Key: binding("r", loc.Get("rename")), Run: v.rename, Enabled: v.can(levelEdit)},
			tui.Action{Key: binding("m", loc.Get("move")), Run: v.move, Enabled: v.can(levelManage)},
			tui.Action{Key: binding("d", loc.Get("trash")), Run: v.trash, Enabled: v.can(levelManage)},
			tui.Action{Key: binding("a", loc.Get("access")), Run: v.access},
		)
	if v.size != nil {
		v.table.Update(*v.size)
	}
	for i, f := range v.folders {
		if f.Id == selected {
			v.table.Select(i)
		}
	}
}

// load reads the folders of folder, at path, to show them.
func (v *folderView) load(folder *api.DocumentsFolderOutput, path string, selected uuid.UUID, said string) tea.Cmd {
	ctx, r := v.ctx, v.o.r
	return func() tea.Msg {
		tree, err := r.Tree(ctx, folderID(folder))
		if err != nil {
			return foldersMsg{err: err}
		}
		return foldersMsg{
			folder: folder, path: path, folders: tree.Folders, selected: selected, status: said,
		}
	}
}

// up shows the parent of the current folder; nothing at the root.
func (v *folderView) up() tea.Cmd {
	current := v.folder
	if current == nil {
		return nil
	}
	ctx, r, path := v.ctx, v.o.r, parentPath(v.path)
	return func() tea.Msg {
		var parent *api.DocumentsFolderOutput
		if current.Parent != nil {
			var err error
			if parent, err = r.Folder(ctx, current.Parent.String()); err != nil {
				return foldersMsg{err: err}
			}
		}
		tree, err := r.Tree(ctx, folderID(parent))
		if err != nil {
			return foldersMsg{err: err}
		}
		return foldersMsg{folder: parent, path: path, folders: tree.Folders, selected: current.Id}
	}
}

// act runs do with the terminal handed to its forms, then reads the
// current folder again.
func (v *folderView) act(do func(ctx context.Context, env tui.Env) (uuid.UUID, string, error)) tea.Cmd {
	var selected uuid.UUID
	var said string
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, env tui.Env) error {
		var err error
		selected, said, err = do(ctx, env)
		return err
	}, func(err error) tea.Msg {
		return doneMsg{selected: selected, status: said, err: err}
	})
}

// create asks for a name, and creates that folder in the current one.
func (v *folderView) create() tea.Cmd {
	loc := v.st.Locale
	return v.act(func(ctx context.Context, env tui.Env) (uuid.UUID, string, error) {
		name, err := tui.Input(ctx, env, loc.Get("New folder in %s", refs.PathSeparator+v.path), "", required(loc))
		if err != nil {
			return uuid.Nil, "", err
		}
		f, err := v.o.subfolder(ctx, v.st, v.folder, strings.TrimSpace(name), true, true)
		if err != nil {
			return uuid.Nil, "", err
		}
		return f.Id, loc.Get("folder %s created", f.Name), nil
	})
}

// rename asks for the new name of the folder of row.
func (v *folderView) rename(row int) tea.Cmd {
	loc := v.st.Locale
	f := v.folders[row]
	return v.act(func(ctx context.Context, env tui.Env) (uuid.UUID, string, error) {
		name := f.Name
		err := tui.Form(ctx, env, []tui.FormField{{Title: loc.Get("New name"), Value: &name, Required: true}})
		if err != nil {
			return uuid.Nil, "", err
		}
		_, err = v.o.r.Client().DocumentsFoldersFolderIdPatchWithResponse(ctx, f.Id,
			&api.DocumentsFoldersFolderIdPatchParams{XBusypeopleWorkspace: v.o.r.Workspace()},
			api.DocumentsPatchFolderInput{Name: strings.TrimSpace(name)})
		if err != nil {
			return uuid.Nil, "", v.st.APIError(v.o.ws, err)
		}
		return f.Id, loc.Get("folder %s renamed %s", f.Name, name), nil
	})
}

// move asks for the folder to move the folder of row into, among the
// workspace's folders but it and those under it.
func (v *folderView) move(row int) tea.Cmd {
	loc := v.st.Locale
	f := v.folders[row]
	from := joinPath(v.path, f.Name)
	return v.act(func(ctx context.Context, env tui.Env) (uuid.UUID, string, error) {
		entries, err := v.o.r.Walk(ctx, nil, -1)
		if err != nil {
			return uuid.Nil, "", err
		}
		options := []tui.Option[string]{{Label: refs.PathSeparator, Value: refs.PathSeparator}}
		for _, e := range entries {
			if e.Folder == nil || e.Path == from || strings.HasPrefix(e.Path, from+refs.PathSeparator) ||
				!canAddTo(e.Folder) {
				continue
			}
			options = append(
				options,
				tui.Option[string]{Label: refs.PathSeparator + e.Path, Value: e.Folder.Id.String()},
			)
		}
		to, err := tui.Pick(ctx, env, loc.Get("Move %s into", f.Name), options)
		if err != nil {
			return uuid.Nil, "", err
		}
		parent, err := v.o.folder(ctx, to)
		if err != nil {
			return uuid.Nil, "", err
		}
		_, err = v.o.r.Client().DocumentsFoldersFolderIdMovePostWithResponse(ctx, f.Id,
			&api.DocumentsFoldersFolderIdMovePostParams{XBusypeopleWorkspace: v.o.r.Workspace()},
			api.DocumentsMoveFolderInput{Parent: parent})
		if err != nil {
			return uuid.Nil, "", v.st.APIError(v.o.ws, err)
		}
		target := to
		for _, o := range options {
			if o.Value == to {
				target = o.Label
			}
		}
		return uuid.Nil, loc.Get("folder %s moved to %s", f.Name, target), nil
	})
}

// trash moves the folder of row to the trash, once confirmed.
func (v *folderView) trash(row int) tea.Cmd {
	loc := v.st.Locale
	f := v.folders[row]
	return v.act(func(ctx context.Context, env tui.Env) (uuid.UUID, string, error) {
		ok, err := tui.Confirm(ctx, env,
			loc.Get("Move %s to the trash, with its folders and pages?", f.Name), false)
		if err != nil {
			return uuid.Nil, "", err
		}
		if !ok {
			return uuid.Nil, "", tui.ErrAborted
		}
		_, err = v.o.r.Client().DocumentsFoldersFolderIdDeleteWithResponse(ctx, f.Id,
			&api.DocumentsFoldersFolderIdDeleteParams{XBusypeopleWorkspace: v.o.r.Workspace()})
		if err != nil {
			return uuid.Nil, "", v.st.APIError(v.o.ws, err)
		}
		return uuid.Nil, loc.Get("folder %s moved to the trash", f.Name), nil
	})
}

// access shows the access of the folder of row in a pager.
func (v *folderView) access(row int) tea.Cmd {
	loc := v.st.Locale
	f := v.folders[row]
	return v.act(func(ctx context.Context, env tui.Env) (uuid.UUID, string, error) {
		a, err := v.o.folderAccess(ctx, v.st, &f)
		if err != nil {
			return uuid.Nil, "", err
		}
		var b strings.Builder
		for _, field := range v.o.accessFields(ctx, v.st, a) {
			b.WriteString(field.Label)
			b.WriteString(": ")
			b.WriteString(field.Value)
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(loc.Get("bp fd access set changes it."))
		title := loc.Get("Access of %s", refs.PathSeparator+joinPath(v.path, f.Name))
		if _, err = env.Run(ctx, tui.NewPager(env, title, b.String())); err != nil {
			return uuid.Nil, "", err
		}
		return f.Id, "", nil
	})
}

// can tells whether the folder of a row can be renamed (level edit), or
// moved and trashed (level manage): not a projects folder, not in an
// archived project, and the caller has the level.
func (v *folderView) can(level string) func(row int) bool {
	return func(row int) bool {
		if row < 0 {
			return false
		}
		f := v.folders[row]
		return changeable(&f) && hasLevel(string(f.Access), level)
	}
}

// canAddTo tells whether folders can be created in folder (nil: the
// root): not /projects, not in an archived project, and at the level
// edit.
func canAddTo(folder *api.DocumentsFolderOutput) bool {
	if folder == nil {
		return true
	}
	if folder.ReadOnly || (folder.System != nil && *folder.System == systemProjects) {
		return false
	}
	return hasLevel(string(folder.Access), levelEdit)
}

// status returns a command showing text in the table's footer.
func status(text string, level tui.StatusLevel) tea.Cmd {
	return func() tea.Msg { return tui.StatusMsg{Text: text, Level: level} }
}

// required refuses an empty answer.
func required(loc i18n.Locale) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return loc.Errorf("required")
		}
		return nil
	}
}
