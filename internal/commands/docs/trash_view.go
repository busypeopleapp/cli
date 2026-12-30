package docs

import (
	"context"
	"errors"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// trashView is bp fd trash and bp d trash without arguments in the
// interactive mode: the folders and pages of the trash, where r restores
// one and d deletes it for good once confirmed.
type trashView struct {
	ctx   context.Context //nolint:containedctx // The view's commands call the API.
	st    *app.State
	o     *opened
	env   tui.Env
	items []trashed
	table *tui.Table
	size  *tea.WindowSizeMsg
}

// trashed is a folder or a page of the trash.
type trashed struct {
	id     uuid.UUID
	name   string
	folder bool
	at     string
}

// trashMsg is the trash read again, and what to say in the footer.
type trashMsg struct {
	trash  *api.DocumentsTrashOutput
	status string
	err    error
}

// exploreTrash opens the trash view.
func (o *opened) exploreTrash(ctx context.Context, st *app.State, env tui.Env) error {
	trash, err := o.trash(ctx, st)
	if err != nil {
		return err
	}
	v := &trashView{ctx: ctx, st: st, o: o, env: env}
	v.show(trash)
	_, err = env.Run(ctx, v)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// openTrash opens the trash view when cmd has no arguments and views may
// open; done tells it did, err how it ended.
func openTrash(ctx context.Context, st *app.State, cmd *cli.Command) (bool, error) {
	if cmd.Args().Len() > 0 {
		return false, nil
	}
	env, ok := st.Printer.Views()
	if !ok {
		return false, nil
	}
	o, err := open(ctx, st)
	if err != nil {
		return true, err
	}
	return true, o.exploreTrash(ctx, st, env)
}

// Init says when the trash is empty.
func (v *trashView) Init() tea.Cmd {
	return v.empty()
}

// Update shows the trash read again, and hands the rest to the table.
func (v *trashView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		v.size = &msg
	case trashMsg:
		switch {
		case errors.Is(msg.err, tui.ErrAborted):
			return v, nil
		case msg.err != nil:
			return v, status(msg.err.Error(), tui.StatusBad)
		}
		v.show(msg.trash)
		if len(v.items) == 0 {
			return v, v.empty()
		}
		return v, status(msg.status, tui.StatusGood)
	}
	_, cmd := v.table.Update(msg)
	return v, cmd
}

// View draws the table.
func (v *trashView) View() tea.View {
	return v.table.View()
}

// show makes the table of trash: its folders, then its pages.
func (v *trashView) show(trash *api.DocumentsTrashOutput) {
	loc := v.st.Locale
	v.items = v.items[:0]
	for _, f := range trash.Folders {
		v.items = append(v.items,
			trashed{id: f.Id, name: f.Name + refs.PathSeparator, folder: true, at: trashedAt(v.st.Locale, f.TrashedAt)})
	}
	for _, d := range trash.Documents {
		v.items = append(v.items, trashed{id: d.Id, name: d.Name, at: trashedAt(v.st.Locale, d.TrashedAt)})
	}
	rows := make([][]string, len(v.items))
	for i, item := range v.items {
		kind := loc.Get("page")
		if item.folder {
			kind = loc.Get("folder")
		}
		rows[i] = []string{kind, item.name, item.at}
	}
	columns := []string{loc.Get("KIND"), loc.Get("NAME"), loc.Get("TRASHED")}
	binding := func(k, help string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, help)) }
	onRow := func(row int) bool { return row >= 0 }
	v.table = tui.NewTable(v.env, columns, rows).Title(loc.Get("Trash")).NoOpen().
		Actions(
			tui.Action{Key: binding("r", loc.Get("restore")), Run: v.restore, Enabled: onRow},
			tui.Action{Key: binding("d", loc.Get("delete for good")), Run: v.purge, Enabled: onRow},
		)
	if v.size != nil {
		v.table.Update(*v.size)
	}
}

// restore takes the item of row out of the trash.
func (v *trashView) restore(row int) tea.Cmd {
	loc := v.st.Locale
	item := v.items[row]
	return v.act(func(ctx context.Context, _ tui.Env) (string, error) {
		params := v.o.r.Workspace()
		if item.folder {
			_, err := v.o.r.Client().DocumentsFoldersFolderIdRestorePostWithResponse(ctx, item.id,
				&api.DocumentsFoldersFolderIdRestorePostParams{XBusypeopleWorkspace: params})
			if err != nil {
				return "", v.st.APIError(v.o.ws, err)
			}
			return loc.Get("folder %s restored", item.name), nil
		}
		_, err := v.o.r.Client().DocumentsDocumentIdRestorePostWithResponse(ctx, item.id,
			&api.DocumentsDocumentIdRestorePostParams{XBusypeopleWorkspace: params})
		if err != nil {
			return "", v.st.APIError(v.o.ws, err)
		}
		return loc.Get("page %s restored", item.name), nil
	})
}

// purge deletes the item of row for good, once confirmed.
func (v *trashView) purge(row int) tea.Cmd {
	loc := v.st.Locale
	item := v.items[row]
	return v.act(func(ctx context.Context, env tui.Env) (string, error) {
		question := loc.Get("Delete page %s for good? It can't be restored.", item.name)
		if item.folder {
			question = loc.Get(
				"Delete folder %s for good, with its folders and pages? It can't be restored.",
				item.name,
			)
		}
		ok, err := tui.Confirm(ctx, env, question, false)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", tui.ErrAborted
		}
		var input api.DocumentsPurgeTrashInput
		said := loc.Get("page %s deleted for good", item.name)
		if item.folder {
			input.Folders = &[]uuid.UUID{item.id}
			said = loc.Get("folder %s deleted for good", item.name)
		} else {
			input.Documents = &[]uuid.UUID{item.id}
		}
		_, err = v.o.r.Client().DocumentsTrashPurgePostWithResponse(ctx,
			&api.DocumentsTrashPurgePostParams{XBusypeopleWorkspace: v.o.r.Workspace()}, input)
		if err != nil {
			return "", v.st.APIError(v.o.ws, err)
		}
		return said, nil
	})
}

// act runs do with the terminal handed to its forms, then reads the trash
// again.
func (v *trashView) act(do func(ctx context.Context, env tui.Env) (string, error)) tea.Cmd {
	var msg trashMsg
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, env tui.Env) error {
		said, err := do(ctx, env)
		if err != nil {
			return err
		}
		trash, err := v.o.trash(ctx, v.st)
		msg = trashMsg{trash: trash, status: said}
		return err
	}, func(err error) tea.Msg {
		msg.err = err
		return msg
	})
}

// empty says the trash is empty, when it is.
func (v *trashView) empty() tea.Cmd {
	if len(v.items) > 0 {
		return nil
	}
	return status(v.st.Locale.Get("The trash is empty."), tui.StatusInfo)
}
