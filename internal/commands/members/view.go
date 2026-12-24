package members

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// view opens the interactive list of members, read again with list: Enter
// shows one, and the keys of the admins change them.
func (o *opened) view(
	ctx context.Context, env tui.Env, members []member, list func(ctx context.Context) ([]member, error),
) error {
	loc := o.st.Locale
	person := func(m member) bool { return m.Bot == nil }
	// links are the links to give people, printed once the view closes:
	// whole, and there to copy.
	var links []string
	err := tui.Records[member]{
		Title: loc.Get("Members"), Columns: columns(o.st), Row: o.row, List: list,
		Open: func(m member) tea.Cmd { return o.open(ctx, env, m) },
		Actions: []tui.RecordAction[member]{
			{Key: "e", Help: loc.Get("edit"), Run: o.editIn, Enabled: person},
			{Key: "a", Help: loc.Get("admin"), Run: o.adminIn, Enabled: person},
			{
				Key: "i", Help: loc.Get("invite"),
				Run: func(ctx context.Context, _ tui.Env, m member) (string, error) {
					link, err := o.resend(ctx, m)
					if err != nil {
						return "", err
					}
					if deref(link) == "" {
						return resentText(o.st, m, link), nil
					}
					links = append(links, linkText(o.st, m.Email, *link))
					return loc.Get("%s has a new link, shown when this list closes", named(m)), nil
				},
				Enabled: func(m member) bool { return person(m) && statusOf(m) == statusInvited },
			},
			{
				Key: "x", Help: loc.Get("sign out"), Enabled: person,
				Run: o.confirmed(func(m member) string { return signOutQuestion(o.st, named(m)) }, signOut),
			},
			{
				Key: "d", Help: loc.Get("remove"),
				Run:     o.confirmed(func(m member) string { return removeQuestion(o.st, named(m)) }, remove),
				Enabled: func(m member) bool { return person(m) && !m.IsAdmin },
			},
		},
	}.Show(ctx, env, members)
	for _, link := range links {
		if errNotice := o.st.Printer.Notice(link); errNotice != nil {
			return errNotice
		}
	}
	return err //nolint:wrapcheck // The view's own error.
}

// open opens the details of a member in the reader, with their picture.
func (o *opened) open(ctx context.Context, env tui.Env, m member) tea.Cmd {
	return o.st.Printer.OpenMarkdown(ctx, env, refs.MemberName(m), func(context.Context) (string, error) {
		return strings.Join([]string{output.FieldsMarkdown(o.fields(m)), picture(m)}, "\n"), nil
	}, []string{refs.ShortFilePrefix}, o.r.SmallPicture)
}

func (o *opened) editIn(ctx context.Context, env tui.Env, m member) (string, error) {
	changes, err := o.ask(ctx, env, m)
	if err != nil {
		return "", err
	}
	if len(changes) == 0 {
		return "", tui.ErrAborted
	}
	_, err = o.update(ctx, m, changes)
	return o.st.Locale.Get("%s changed", named(m)), err
}

func (o *opened) adminIn(ctx context.Context, env tui.Env, m member) (string, error) {
	loc := o.st.Locale
	if m.IsAdmin {
		return o.confirmed(func(m member) string {
			return loc.Get("Take back the admin role of %s?", named(m))
		}, revoke)(ctx, env, m)
	}
	return o.confirmed(func(m member) string {
		return loc.Get("Make %s an admin of the workspace?", named(m))
	}, grant)(ctx, env, m)
}

// confirmed is the action making a change once question is answered yes.
func (o *opened) confirmed(
	question func(m member) string, do change,
) func(ctx context.Context, env tui.Env, m member) (string, error) {
	return func(ctx context.Context, env tui.Env, m member) (string, error) {
		if err := o.st.ConfirmIn(ctx, env, question(m)); err != nil {
			return "", err //nolint:wrapcheck // An aborted form, as is.
		}
		_, status, err := do(ctx, o, m)
		return status, err
	}
}
