package members

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/upload"
)

const (
	flagFirstName  = "first-name"
	flagLastName   = "last-name"
	flagMiddleName = "middle-name"
	flagNickname   = "nickname"
	flagTitle      = "title"
	flagPosition   = "position"

	contentJSON = "application/json"
)

// property is a field of a member their admins change.
type property struct {
	// flag sets it, and field is its name in the API.
	flag, field string
	// label names it in a form.
	label string
	// needed can't be cleared.
	needed bool
	value  func(m member) *string
}

func properties(st *app.State) []property {
	loc := st.Locale
	return []property{
		{flagFirstName, "first_name", loc.Get("First name"), true, func(m member) *string { return m.FirstName }},
		{flagLastName, "last_name", loc.Get("Last name"), true, func(m member) *string { return m.LastName }},
		{flagMiddleName, "middle_name", loc.Get("Middle name"), false, func(m member) *string { return m.MiddleName }},
		{flagNickname, "nickname", loc.Get("Nickname"), false, func(m member) *string { return m.Nickname }},
		{flagTitle, "title", loc.Get("Title"), false, func(m member) *string { return m.Title }},
		{flagPosition, "position", loc.Get("Position"), false, func(m member) *string { return m.Position }},
	}
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "update",
		Aliases:   []string{"edit"},
		Usage:     loc.Get("Change the names and the position of a member"),
		ArgsUsage: loc.Get("<member>"),
		Description: loc.Get(
			`Only what is given changes; an empty value clears it, but for the first and last names: --position "". Without a flag in the interactive mode, a form has them all.`,
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagFirstName, Usage: loc.Get("their first `name`")},
			&cli.StringFlag{Name: flagLastName, Usage: loc.Get("their last `name`")},
			&cli.StringFlag{Name: flagMiddleName, Usage: loc.Get("their middle `name`")},
			&cli.StringFlag{Name: flagNickname, Usage: loc.Get("their `nickname`")},
			&cli.StringFlag{Name: flagTitle, Usage: loc.Get("their `title`, such as Dr")},
			&cli.StringFlag{Name: flagPosition, Usage: loc.Get("their `position`, such as Designer")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			changes := map[string]string{}
			for _, p := range properties(st) {
				if cmd.IsSet(p.flag) {
					changes[p.field] = cmd.String(p.flag)
				}
			}
			env, views := st.Printer.Views()
			if len(changes) == 0 && !views {
				return app.UsageError{Err: loc.Errorf(
					"nothing to change: give --first-name, --last-name, --middle-name, --nickname, --title or --position",
				)}
			}
			o, m, err := openMember(ctx, st, cmd)
			if err != nil {
				return err
			}
			if len(changes) == 0 {
				if changes, err = o.ask(ctx, env, *m); err != nil {
					return err
				}
			}
			if len(changes) == 0 {
				return st.Printer.Message(m, loc.Get("nothing changed"))
			}
			now, err := o.update(ctx, *m, changes)
			if err != nil {
				return err
			}
			return st.Printer.Message(now, loc.Get("%s changed", named(*now)))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteMembers(st)}})
}

// ask asks for the names and the position of m, and returns those that
// changed.
func (o *opened) ask(ctx context.Context, env tui.Env, m member) (map[string]string, error) {
	list := properties(o.st)
	answers := make([]string, len(list))
	fields := make([]tui.FormField, len(list))
	for i, p := range list {
		answers[i] = deref(p.value(m))
		fields[i] = tui.FormField{Title: p.label, Value: &answers[i], Required: p.needed}
		if !p.needed {
			fields[i].Title = o.st.Locale.Get("%s (optional)", p.label)
		}
	}
	if err := tui.Form(ctx, env, fields); err != nil {
		return nil, err
	}
	changes := map[string]string{}
	for i, p := range list {
		if answer := strings.TrimSpace(answers[i]); answer != deref(p.value(m)) {
			changes[p.field] = answer
		}
	}
	return changes, nil
}

// update sends only changes: a null position would clear it.
func (o *opened) update(ctx context.Context, m member, changes map[string]string) (*member, error) {
	body, err := json.Marshal(changes)
	if err != nil {
		return nil, o.st.Locale.Errorf("can't write the request: %v", err)
	}
	res, err := o.c.WorkspacesMembersUserIdPatchWithBodyWithResponse(ctx, m.UserId,
		&api.WorkspacesMembersUserIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON,
		bytes.NewReader(body))
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

// change makes a change to a member: it returns what the JSON modes print
// of it, and what it did.
type change func(ctx context.Context, o *opened, m member) (any, string, error)

// each sets the action and the completion of a command that takes
// members: it finds them all, asks the question about them, if any, then
// makes the change to each and says what it did.
func each(st *app.State, cmd *cli.Command, question func(names string) string, do change) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<member>...")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd, memberField(st))
		if err != nil {
			return err
		}
		if len(args) == 0 || args[0] == "" {
			return wrongArgs(st, cmd)
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		members := make([]member, len(args))
		names := make([]string, len(args))
		for i, ref := range args {
			m, errMember := o.member(ctx, ref)
			if errMember != nil {
				return errMember
			}
			members[i], names[i] = *m, named(*m)
		}
		if question != nil {
			if err = st.Confirm(ctx, question(strings.Join(names, ", "))); err != nil {
				return err
			}
		}
		return app.Each(ctx, st, members, func(ctx context.Context, m member) (any, string, error) {
			return do(ctx, o, m)
		})
	}
	return complete.Set(cmd, complete.Spec{Rest: refs.CompleteMembers(st)})
}

func removeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return each(st, &cli.Command{
		Name:    "remove",
		Aliases: []string{"rm"},
		Usage:   loc.Get("Remove members from the workspace"),
		Description: loc.Get(
			"They lose access; their account, their other workspaces and what they wrote stay, and inviting them again gives them back their projects and chats. An admin has their role taken back first: bp mb admin revoke.",
		),
	}, func(names string) string { return removeQuestion(st, names) }, remove)
}

func removeQuestion(st *app.State, names string) string {
	return st.Locale.Get("Remove %s from the workspace? They lose access; what they wrote stays.", names)
}

func remove(ctx context.Context, o *opened, m member) (any, string, error) {
	if _, err := o.c.WorkspacesMembersUserIdDeleteWithResponse(ctx, m.UserId,
		&api.WorkspacesMembersUserIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
		return nil, "", o.r.APIError(err)
	}
	m.Removed = true
	return m, o.st.Locale.Get("%s removed from the workspace", named(m)), nil
}

func adminCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "admin",
		Usage: loc.Get("Make members admins of the workspace, or take it back"),
		Description: loc.Get(
			"The admins manage the workspace: its settings, its members, its integrations. bp mb ls --role admin lists them.",
		),
		Commands: []*cli.Command{
			each(st, &cli.Command{Name: "grant", Usage: loc.Get("Make members admins of the workspace")}, nil, grant),
			each(st, &cli.Command{
				Name: "revoke", Usage: loc.Get("Take back the admin role of members; not my own"),
			}, nil, revoke),
		},
	}
}

func grant(ctx context.Context, o *opened, m member) (any, string, error) {
	if _, err := o.c.WorkspacesAdminsUserIdPutWithResponse(ctx, m.UserId,
		&api.WorkspacesAdminsUserIdPutParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
		return nil, "", o.r.APIError(err)
	}
	m.IsAdmin = true
	return m, o.st.Locale.Get("%s is an admin of the workspace", named(m)), nil
}

func revoke(ctx context.Context, o *opened, m member) (any, string, error) {
	if _, err := o.c.WorkspacesAdminsUserIdDeleteWithResponse(ctx, m.UserId,
		&api.WorkspacesAdminsUserIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
		return nil, "", o.r.APIError(err)
	}
	m.IsAdmin = false
	return m, o.st.Locale.Get("%s is no longer an admin of the workspace", named(m)), nil
}

func signOutCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return each(st, &cli.Command{
		Name:  "sign-out",
		Usage: loc.Get("End the sessions of members in the workspace"),
		Description: loc.Get(
			"On all their devices, which are told why; a mail tells them too. They can sign in again. My own current session stays.",
		),
	}, func(names string) string { return signOutQuestion(st, names) }, signOut)
}

func signOutQuestion(st *app.State, names string) string {
	return st.Locale.Get("Sign %s out of the workspace, on all their devices?", names)
}

// signedOut is a member signed out, for the JSON modes.
type signedOut struct {
	Member member `json:"member"`
	Ended  int64  `json:"ended"`
}

func signOut(ctx context.Context, o *opened, m member) (any, string, error) {
	res, err := o.c.WorkspacesMembersUserIdSessionsDeleteWithResponse(ctx, m.UserId,
		&api.WorkspacesMembersUserIdSessionsDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, "", o.r.APIError(err)
	}
	n := res.JSON200.Ended
	return signedOut{m, n}, o.st.Locale.GetN(
		"%s signed out: %d session ended", "%s signed out: %d sessions ended", int(n), named(m), n,
	), nil
}

func pictureCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:     "picture",
		Aliases:  []string{"pic"},
		Usage:    loc.Get("Set or remove the picture of a member"),
		Commands: []*cli.Command{pictureSetCommand(st), pictureRemoveCommand(st)},
	}
}

func pictureSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "set",
		Usage:     loc.Get("Set the picture of a member"),
		ArgsUsage: loc.Get("<member> <file>"),
		Description: loc.Get(
			"A square JPEG, PNG, WebP or GIF, of 128 to 2048 pixels a side, up to 5 MB; - reads it from stdin.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, memberField(st),
				app.Field{Title: loc.Get("Path of the picture"), Required: true, Path: true})
			if err != nil {
				return err
			}
			if len(args) != 2 || args[0] == "" || args[1] == "" {
				return wrongArgs(st, cmd)
			}
			data, err := upload.Picture(st, args[1], upload.MaxAvatar)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			m, err := o.member(ctx, args[0])
			if err != nil {
				return err
			}
			res, err := o.c.WorkspacesMembersUserIdPicturePutWithResponse(ctx, m.UserId,
				&api.WorkspacesMembersUserIdPicturePutParams{XBusypeopleWorkspace: o.r.Workspace()}, upload.Body(data))
			if err != nil {
				return o.r.APIError(err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("picture of %s set", named(*m)))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteMembers(st)}})
}

func pictureRemoveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return each(st, &cli.Command{
		Name:        "remove",
		Aliases:     []string{"rm"},
		Usage:       loc.Get("Remove the picture of members"),
		Description: loc.Get("They are notified."),
	}, func(names string) string { return loc.Get("Remove the picture of %s? They are notified.", names) },
		func(ctx context.Context, o *opened, m member) (any, string, error) {
			if _, err := o.c.WorkspacesMembersUserIdPictureDeleteWithResponse(ctx, m.UserId,
				&api.WorkspacesMembersUserIdPictureDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
				return nil, "", o.r.APIError(err)
			}
			m.Picture = nil
			return m, loc.Get("picture of %s removed", named(m)), nil
		})
}
