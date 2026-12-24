package admin

import (
	"context"
	"errors"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"

	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/tui"
)

// workspacesView opens the interactive list of workspaces, read again
// with query after a change.
func (o *opened) workspacesView(
	ctx context.Context, env tui.Env, found []workspace, l *labels, query api.WorkspacesGetParams, opts paging.Options,
) error {
	loc := o.st.Locale
	open := func(w workspace) bool { return w.DeletedAt == nil }
	return tui.Records[workspace]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Workspaces"), Columns: workspaceColumns(o.st),
		Row: func(w workspace) []string { return o.workspaceRow(w, l) },
		List: func(ctx context.Context) ([]workspace, error) {
			list, err := o.workspaces(ctx, query, opts)
			if err != nil {
				return nil, err
			}
			now, err := o.labels(ctx, list...)
			if err != nil {
				return nil, err
			}
			*l = *now
			return list, nil
		},
		Open: func(w workspace) tea.Cmd {
			return o.st.Printer.OpenMarkdown(ctx, env, w.Name, func(context.Context) (string, error) {
				return output.FieldsMarkdown(o.workspaceFields(w, l)), nil
			}, nil, nil)
		},
		Actions: []tui.RecordAction[workspace]{
			{
				Key: "m", Help: loc.Get("members"), Enabled: open,
				Run: func(ctx context.Context, env tui.Env, w workspace) (string, error) {
					return "", o.membersView(ctx, env, w, everything())
				},
			},
			{Key: "n", Help: loc.Get("new"), Always: true, Run: o.createIn},
			{
				Key: "e", Help: loc.Get("edit"), Run: o.editIn,
				Enabled: func(w workspace) bool { return open(w) && !w.Managed },
			},
			{
				Key: "d", Help: loc.Get("delete"), Run: o.deleteIn,
				Enabled: func(w workspace) bool { return open(w) && !w.Managed },
			},
			{
				Key: "r", Help: loc.Get("restore"),
				Run: func(ctx context.Context, _ tui.Env, w workspace) (string, error) {
					_, status, err := o.restore(ctx, w)
					return status, err
				},
				Enabled: func(w workspace) bool { return !open(w) && !w.Managed },
			},
		},
	}.Show(ctx, env, found)
}

// createIn asks for the name and language of a workspace and creates it, with what the
// server gives by default: e changes the rest.
func (o *opened) createIn(ctx context.Context, env tui.Env, _ workspace) (string, error) {
	loc := o.st.Locale
	var in api.WorkspacesPostInput
	var slug, locale string
	if err := tui.Form(ctx, env, []tui.FormField{
		{Title: loc.Get("Name"), Value: &in.Name, Required: true},
		{Title: loc.Get("Slug (optional, made from the name)"), Value: &slug},
		{Title: loc.Get("Language"), Value: &locale, Options: append(
			[]tui.Option[string]{{Label: loc.Get("(the default language)"), Value: ""}}, languages()...,
		)},
	}); err != nil {
		return "", err //nolint:wrapcheck // An aborted form, as is.
	}
	if slug != "" {
		in.Slug = &slug
	}
	if locale != "" {
		in.Locale = new(api.WorkspacesPostInputLocale(locale))
	}
	w, err := o.post(ctx, in)
	if err != nil {
		return "", err
	}
	return loc.Get("workspace %s created, with nobody in it: add its members with m", w.Name), nil
}

func (o *opened) editIn(ctx context.Context, env tui.Env, w workspace) (string, error) {
	in, err := o.askChanges(ctx, env, w)
	if err != nil {
		return "", err
	}
	if *in == (api.WorkspacesPatchIDInput{}) {
		return "", tui.ErrAborted
	}
	now, err := o.update(ctx, w, *in, func(question string) error { return o.st.ConfirmIn(ctx, env, question) })
	if err != nil {
		return "", err
	}
	return o.st.Locale.Get("%s changed", now.Name), nil
}

func (o *opened) deleteIn(ctx context.Context, env tui.Env, w workspace) (string, error) {
	if err := o.st.ConfirmIn(ctx, env, o.deleteQuestion(ctx, w.Name)); err != nil {
		return "", err //nolint:wrapcheck // An aborted form, as is.
	}
	_, status, err := o.delete(ctx, w)
	return status, err
}

// membersView opens the interactive list of who is in w, empty for a new
// workspace.
func (o *opened) membersView(ctx context.Context, env tui.Env, w workspace, opts paging.Options) error {
	loc := o.st.Locale
	list := func(ctx context.Context) ([]member, error) { return o.members(ctx, w, opts) }
	members, err := list(ctx)
	if err != nil {
		return err
	}
	// asked is the action making a change once its question is answered yes.
	asked := func(
		question func(p person) string, do memberChange,
	) func(ctx context.Context, env tui.Env, m member) (string, error) {
		return func(ctx context.Context, env tui.Env, m member) (string, error) {
			if errConfirm := o.st.ConfirmIn(ctx, env, question(m.person())); errConfirm != nil {
				return "", errConfirm //nolint:wrapcheck // An aborted form, as is.
			}
			_, status, errDo := do(o, ctx, w, m.person())
			return status, errDo
		}
	}
	var links []string
	err = tui.Records[member]{
		Title: loc.Get("Members of %s", w.Name), Columns: memberColumns(o.st), Row: o.memberRow, List: list,
		Actions: []tui.RecordAction[member]{
			{
				Key: "n", Help: loc.Get("add"), Always: true,
				Run: func(ctx context.Context, env tui.Env, _ member) (string, error) { return o.addIn(ctx, env, w) },
			},
			{Key: "a", Help: loc.Get("admin"), Run: func(ctx context.Context, env tui.Env, m member) (string, error) {
				if m.Membership.IsAdmin {
					return asked(func(p person) string {
						return loc.Get("Take back the admin role of %s?", p.Email)
					}, (*opened).revoke)(ctx, env, m)
				}
				return asked(func(p person) string {
					return loc.Get("Make %s an admin of the workspace?", p.Email)
				}, (*opened).grant)(ctx, env, m)
			}},
			{
				Key: "i", Help: loc.Get("invite"), Enabled: func(m member) bool { return invited(m.UsersUserOutput) },
				Run: func(ctx context.Context, _ tui.Env, m member) (string, error) {
					p := m.person()
					link, errSend := o.resend(ctx, w, p)
					if errSend != nil {
						return "", errSend
					}
					if link == "" {
						return o.resentText(p), nil
					}
					links = append(links, linkText(o.st, p.Email, link))
					return loc.Get("%s has a new link, shown when this list closes", p.Email), nil
				},
			},
			{
				Key: "x", Help: loc.Get("export their data"),
				Run: asked(func(p person) string { return o.exportQuestion(w, p) }, (*opened).export),
			},
			{
				Key: "d", Help: loc.Get("remove"),
				Run: asked(func(p person) string { return o.removeQuestion(w, p.Email) }, (*opened).removeMember),
			},
		},
	}.Show(ctx, env, members)
	return o.showLinks(links, err)
}

func (o *opened) addIn(ctx context.Context, env tui.Env, w workspace) (string, error) {
	p, err := o.askUser(ctx, env, o.st.Locale.Get("Email of the user to add"))
	if err != nil {
		return "", err
	}
	names, err := o.namesOf(ctx, *p, scope{w.Id, w.Slug, w.Name}, fullName{})
	if err != nil {
		return "", err
	}
	if err = o.addMember(ctx, w, *p, names); err != nil {
		return "", err
	}
	return o.addedText(w, *p, names), nil
}

// usersView opens the interactive list of users, read again with query
// after a change.
func (o *opened) usersView(
	ctx context.Context, env tui.Env, found []user, query api.UsersGetParams, opts paging.Options,
) error {
	loc := o.st.Locale
	person := func(u user) person { return person{u.Id, string(u.Email)} }
	people := func(u user) bool { return u.Kind != api.UsersUserOutputKindBot }
	asked := func(
		question func(o *opened, names string) string, do userChange,
	) func(ctx context.Context, env tui.Env, u user) (string, error) {
		return func(ctx context.Context, env tui.Env, u user) (string, error) {
			if err := o.st.ConfirmIn(ctx, env, question(o, string(u.Email))); err != nil {
				return "", err //nolint:wrapcheck // An aborted form, as is.
			}
			_, status, err := do(o, ctx, person(u))
			return status, err
		}
	}
	var links []string
	err := tui.Records[user]{
		Title: loc.Get("Users"), Columns: userColumns(o.st), Row: o.userRow,
		List: func(ctx context.Context) ([]user, error) { return o.users(ctx, query, opts) },
		Open: func(u user) tea.Cmd {
			return o.st.Printer.OpenMarkdown(ctx, env, string(u.Email), func(ctx context.Context) (string, error) {
				a, err := o.account(ctx, u.Id.String())
				if err != nil {
					return "", err
				}
				fields, err := o.userFields(ctx, *a)
				return output.FieldsMarkdown(fields), err
			}, nil, nil)
		},
		Actions: []tui.RecordAction[user]{
			{
				Key:  "w",
				Help: loc.Get("workspaces"),
				Run: func(ctx context.Context, env tui.Env, u user) (string, error) {
					return "", o.userWorkspacesView(ctx, env, person(u))
				},
			},
			{
				Key:    "n",
				Help:   loc.Get("new"),
				Always: true,
				Run: func(ctx context.Context, env tui.Env, _ user) (string, error) {
					return o.createUserIn(ctx, env, func(text string) { links = append(links, text) })
				},
			},
			{Key: "e", Help: loc.Get("edit"), Enabled: people, Run: o.editUserIn},
			{
				Key: "r", Help: loc.Get("rename"), Enabled: people,
				Run: func(ctx context.Context, env tui.Env, u user) (string, error) {
					return o.renameIn(ctx, env, person(u), nil)
				},
			},
			{
				Key: "x", Help: loc.Get("sign out"), Enabled: people,
				Run: asked((*opened).signOutQuestion, (*opened).signOut),
			},
			{
				Key: "m", Help: loc.Get("reset second factors"), Enabled: people,
				Run: asked((*opened).resetMFAQuestion, (*opened).resetMFA),
			},
		},
	}.Show(ctx, env, found)
	return o.showLinks(links, err)
}

// showLinks shows the links to give people, once the view that made them
// closed with err: its status line would cut them.
func (o *opened) showLinks(links []string, err error) error {
	for _, link := range links {
		err = errors.Join(err, o.st.Printer.Notice(link))
	}
	return err
}

func (o *opened) editUserIn(ctx context.Context, env tui.Env, u user) (string, error) {
	changes, err := o.askAccount(ctx, env, u)
	if err != nil {
		return "", err
	}
	if changes.none() {
		return "", tui.ErrAborted
	}
	now, err := o.updateUser(ctx, u, changes, func(question string) error { return o.st.ConfirmIn(ctx, env, question) })
	if err != nil {
		return "", err
	}
	return o.st.Locale.Get("%s changed", string(now.Email)), nil
}

// renameIn asks for the name of p in where, or first for where when nil.
func (o *opened) renameIn(ctx context.Context, env tui.Env, p person, where *scope) (string, error) {
	a, err := o.account(ctx, p.ID.String())
	if err != nil {
		return "", err
	}
	if where == nil {
		chosen, errScope := o.scope(ctx, env, *a, nil)
		if errScope != nil {
			return "", errScope
		}
		where = &chosen
	}
	in, err := o.askNameParts(ctx, env, *a, *where)
	if err != nil {
		return "", err
	}
	if in == (nameChanges{}) {
		return "", tui.ErrAborted
	}
	_, status, err := o.rename(ctx, *a, *where, in)
	return status, err
}

// userWorkspacesView opens the interactive list of the workspaces p is in.
func (o *opened) userWorkspacesView(ctx context.Context, env tui.Env, p person) error {
	loc := o.st.Locale
	list := func(ctx context.Context) ([]membership, error) { return o.workspacesOf(ctx, p) }
	found, err := list(ctx)
	if err != nil {
		return err
	}
	return tui.Records[membership]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Workspaces of %s", p.Email), Columns: membershipColumns(o.st), Row: o.membershipRow,
		List: list,
		Actions: []tui.RecordAction[membership]{{
			Key: "r", Help: loc.Get("rename them there"),
			Run: func(ctx context.Context, env tui.Env, m membership) (string, error) {
				return o.renameIn(ctx, env, p, new(scopeOf(m)))
			},
		}},
	}.Show(ctx, env, found)
}
