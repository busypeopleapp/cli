package admin

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagFirstName = "first-name"
	flagLastName  = "last-name"
	flagConfirm   = "confirm"

	// together is how many memberships are read at once.
	together = 8
)

// member is a user in a workspace. The API lists them without their role:
// Membership, read for each, has it.
type member struct {
	api.UsersUserOutput

	Membership *api.UsersUserWorkspaceMembershipOutput `json:"membership"`
}

func (m member) person() person { return person{m.Id, string(m.Email)} }

// fullName is the name of someone in a workspace.
type fullName struct{ first, last string }

func (n fullName) whole() bool { return n.first != "" && n.last != "" }

func givenNames(cmd *cli.Command) fullName {
	return fullName{strings.TrimSpace(cmd.String(flagFirstName)), strings.TrimSpace(cmd.String(flagLastName))}
}

func membersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "members",
		Aliases: []string{"mb"},
		Usage:   loc.Get("List who is in a workspace, add, invite again and remove them"),
		Commands: []*cli.Command{
			memberListCommand(st), memberAddCommand(st), memberResendCommand(st), memberRemoveCommand(st),
		},
	}
}

func memberListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdList,
		Aliases:   []string{aliasList},
		Usage:     loc.Get("List the members of a workspace, by email"),
		ArgsUsage: loc.Get("<workspace>"),
		Description: loc.Get(
			"In the interactive mode, a view: n adds a member, a makes one an admin or takes it back, i sends their invitation again, x exports their data, d removes them.",
		),
		Flags: app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, w, err := openWorkspace(ctx, st, cmd, new(false))
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok {
				return o.membersView(ctx, env, *w, opts.Options)
			}
			members, err := o.members(ctx, *w, opts.Options)
			if err != nil {
				return err
			}
			list := st.Printer.List(memberColumns(st)...).Empty(loc.Get("No member."))
			for _, m := range members {
				if err = list.Add(m, o.memberRow(m)...); err != nil {
					return err
				}
			}
			return list.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{completeWorkspaces(st, false)}})
}

func memberColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("EMAIL"), loc.Get("ROLE"), loc.Get("ACCOUNT"), loc.Get("SINCE")}
}

func (o *opened) memberRow(m member) []string {
	loc := o.st.Locale
	role := loc.Get("member")
	if m.Membership.IsAdmin {
		role = loc.Get("admin")
	}
	return []string{
		string(m.Email),
		role,
		o.accountText(m.UsersUserOutput),
		i18n.Day(loc, m.Membership.Since.Local()),
	}
}

// members reads who is in w, by email, with the membership of each, read
// a few at a time. Someone who leaves meanwhile is left out.
func (o *opened) members(ctx context.Context, w workspace, opts paging.Options) ([]member, error) {
	users, err := o.users(ctx, api.UsersGetParams{
		Workspace: &w.Id, Order: new(api.UsersGetParamsOrderEmail),
	}, opts)
	if err != nil {
		return nil, err
	}
	members := []member{}
	for batch := range slices.Chunk(users, together) {
		in, errBatch := o.memberships(ctx, w, batch)
		if errBatch != nil {
			return nil, errBatch
		}
		members = append(members, in...)
	}
	return members, nil
}

// memberships are those of users who are in w, read together.
func (o *opened) memberships(ctx context.Context, w workspace, users []api.UsersUserOutput) ([]member, error) {
	members, errs := make([]member, len(users)), make([]error, len(users))
	var wg sync.WaitGroup
	for i, u := range users {
		wg.Go(func() {
			members[i].UsersUserOutput = u
			members[i].Membership, errs[i] = o.membership(ctx, w, u.Id)
		})
	}
	wg.Wait()
	in := slices.DeleteFunc(members, func(m member) bool { return m.Membership == nil })
	return in, errors.Join(errs...)
}

// membership is what user is in w; nil when they aren't in it.
func (o *opened) membership(
	ctx context.Context, w workspace, user uuid.UUID,
) (*api.UsersUserWorkspaceMembershipOutput, error) {
	res, err := o.c.UsersUserIdWorkspacesGetWithResponse(ctx, user)
	if err != nil {
		return nil, o.failed(err)
	}
	for _, m := range res.JSON200.Memberships {
		if m.Id == w.Id {
			return &m, nil
		}
	}
	return nil, nil //nolint:nilnil // Not a member, as documented.
}

func memberAddCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdAdd,
		Usage:     loc.Get("Add a user of the instance to a workspace"),
		ArgsUsage: loc.Get("<workspace> <user>"),
		Description: loc.Get(
			"Without --first-name and --last-name, they get the name they already have in the instance; without one, the interactive mode asks for it. Someone already in the workspace is renamed there. People without an account are created with bp adm u create, or invited by the admins of the workspace: bp mb invite.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagFirstName, Usage: loc.Get("their first `name` in this workspace")},
			&cli.StringFlag{Name: flagLastName, Usage: loc.Get("their last `name` in this workspace")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, workspaceField(st),
				app.Field{Title: loc.Get("User"), Required: true, Complete: completeUsers(st)})
			if err != nil {
				return err
			}
			if len(args) != 2 || args[0] == "" || args[1] == "" {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			w, err := o.workspace(ctx, args[0], new(false))
			if err != nil {
				return err
			}
			p, err := o.user(ctx, args[1])
			if err != nil {
				return err
			}
			names, err := o.namesOf(ctx, *p, scope{w.Id, w.Slug, w.Name}, givenNames(cmd))
			if err != nil {
				return err
			}
			if err = o.addMember(ctx, *w, *p, names); err != nil {
				return err
			}
			return st.Printer.Message(p, o.addedText(*w, *p, names))
		},
	}, complete.Spec{Args: []complete.Func{completeWorkspaces(st, false), completeUsers(st)}})
}

func (o *opened) addedText(w workspace, p person, names fullName) string {
	return o.st.Locale.Get("%s is in %s, as %s",
		p.Email, w.Name, strings.Join([]string{names.first, names.last}, " "))
}

// namesOf is the name p gets in where, zero for a workspace to create:
// given, completed with the one they have there, in the instance, or in
// all their other workspaces; else asked for in the interactive mode.
func (o *opened) namesOf(ctx context.Context, p person, where scope, given fullName) (fullName, error) {
	loc := o.st.Locale
	if given.whole() {
		return given, nil
	}
	res, err := o.c.UsersUserIdGetWithResponse(ctx, p.ID, &api.UsersUserIdGetParams{Details: new(true)})
	if err != nil {
		return given, o.failed(err)
	}
	if given == (fullName{}) {
		if name := knownName(res.JSON200.Names, where); name.whole() {
			return name, nil
		}
	}
	env, ok := o.st.Printer.Views()
	if !ok {
		return given, app.UsageError{Err: loc.Errorf(
			"%s needs a first and a last name: give --first-name and --last-name", p.Email,
		)}
	}
	return askNames(ctx, o.st, env, p, given)
}

func askNames(ctx context.Context, st *app.State, env tui.Env, p person, name fullName) (fullName, error) {
	loc := st.Locale
	err := tui.Form(ctx, env, []tui.FormField{
		{Title: loc.Get("First name of %s", p.Email), Value: &name.first, Required: true},
		{Title: loc.Get("Last name"), Value: &name.last, Required: true},
	})
	return fullName{
		strings.TrimSpace(name.first),
		strings.TrimSpace(name.last),
	}, err //nolint:wrapcheck // An aborted form.
}

// knownName is the name someone has in where, else in the instance, else
// in every workspace they are in, when it is the same everywhere.
func knownName(names map[string]api.UsersUserNamesOutput, where scope) fullName {
	of := func(n api.UsersUserNamesOutput) fullName { return fullName{deref(n.FirstName), deref(n.LastName)} }
	for _, in := range []scope{where, {}} {
		if n, _ := nameIn(names, in); of(n).whole() {
			return of(n)
		}
	}
	var same fullName
	for _, n := range names {
		name := of(n)
		switch {
		case !name.whole():
		case same == fullName{}:
			same = name
		case same != name:
			return fullName{}
		}
	}
	return same
}

func (o *opened) addMember(ctx context.Context, w workspace, p person, name fullName) error {
	if _, err := o.c.WorkspacesAdminIdMembersUserIdPutWithResponse(ctx, w.Id, p.ID,
		api.WorkspacesAdminMemberInput{FirstName: &name.first, LastName: &name.last}); err != nil {
		return o.failed(err)
	}
	return nil
}

// memberChange makes a change to a member of w, and says what it did.
type memberChange func(o *opened, ctx context.Context, w workspace, p person) (any, string, error)

func memberResendCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return eachMember(st, &cli.Command{
		Name:  "resend",
		Usage: loc.Get("Send again the invitation of members who never chose a password"),
		Description: loc.Get(
			"At most once an hour; the links sent before still work. When the instance sends no mail, bp shows the link to give them.",
		),
	}, nil, func(o *opened, ctx context.Context, w workspace, p person) (any, string, error) {
		link, err := o.resend(ctx, w, p)
		if err != nil {
			return nil, "", err
		}
		if link == "" {
			return resent{User: p}, o.resentText(p), nil
		}
		if err = st.Printer.Notice(linkText(st, p.Email, link)); err != nil {
			return nil, "", err //nolint:wrapcheck // The output's own error.
		}
		return resent{p, &link}, loc.Get("%s has a new link", p.Email), nil
	})
}

// resent is an invitation sent again, for the JSON modes.
type resent struct {
	User           person  `json:"user"`
	ActivationLink *string `json:"activation_link"`
}

func (o *opened) resentText(p person) string {
	return o.st.Locale.Get("invitation sent again to %s", p.Email)
}

// resend sends the invitation of p to w again; it returns the link to give
// them when the instance sends no mail, else nothing.
func (o *opened) resend(ctx context.Context, w workspace, p person) (string, error) {
	res, err := o.c.WorkspacesAdminIdMembersUserIdInvitationPostWithResponse(ctx, w.Id, p.ID)
	if err != nil {
		return "", o.failed(err)
	}
	return deref(res.JSON200.ActivationLink), nil
}

func memberRemoveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return eachMember(st, &cli.Command{
		Name:    "remove",
		Aliases: []string{aliasDelete},
		Usage:   loc.Get("Remove members from a workspace"),
		Description: loc.Get(
			"They lose access; their account, their other workspaces and what they wrote stay.",
		),
	}, (*opened).removeQuestion, (*opened).removeMember)
}

func (o *opened) removeQuestion(w workspace, names string) string {
	return o.st.Locale.Get("Remove %s from %s? They lose access; what they wrote stays.", names, w.Name)
}

func (o *opened) removeMember(ctx context.Context, w workspace, p person) (any, string, error) {
	if _, err := o.c.WorkspacesAdminIdMembersUserIdDeleteWithResponse(ctx, w.Id, p.ID); err != nil {
		return nil, "", o.failed(err)
	}
	return p, o.st.Locale.Get("%s removed from %s", p.Email, w.Name), nil
}

func adminsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:        "admins",
		Usage:       loc.Get("Make members admins of a workspace, or take it back"),
		Description: loc.Get("bp adm ws members ls shows who they are."),
		Commands: []*cli.Command{
			eachMember(st, &cli.Command{Name: "grant", Usage: loc.Get("Make members admins of a workspace")},
				nil, (*opened).grant),
			eachMember(st, &cli.Command{Name: "revoke", Usage: loc.Get("Take back the admin role of members")},
				nil, (*opened).revoke),
		},
	}
}

func (o *opened) setAdmin(ctx context.Context, w workspace, p person, admin bool) error {
	var err error
	if admin {
		_, err = o.c.WorkspacesAdminIdAdminsUserIdPutWithResponse(ctx, w.Id, p.ID)
	} else {
		_, err = o.c.WorkspacesAdminIdAdminsUserIdDeleteWithResponse(ctx, w.Id, p.ID)
	}
	if err != nil {
		return o.failed(err)
	}
	return nil
}

func (o *opened) grant(ctx context.Context, w workspace, p person) (any, string, error) {
	return p, o.st.Locale.Get("%s is an admin of %s", p.Email, w.Name), o.setAdmin(ctx, w, p, true)
}

func (o *opened) revoke(ctx context.Context, w workspace, p person) (any, string, error) {
	return p, o.st.Locale.Get("%s is no longer an admin of %s", p.Email, w.Name), o.setAdmin(ctx, w, p, false)
}

// eachMember sets the action and the completion of a command that takes a
// workspace, then members of it: it finds them all, asks the question
// about them, if any, then makes the change to each.
func eachMember(
	st *app.State, cmd *cli.Command, question func(o *opened, w workspace, names string) string, do memberChange,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<workspace> <user>...")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		o, w, people, err := openMembers(ctx, st, cmd)
		if err != nil {
			return err
		}
		if question != nil {
			names := make([]string, len(people))
			for i, p := range people {
				names[i] = p.Email
			}
			if err = st.Confirm(ctx, question(o, *w, strings.Join(names, ", "))); err != nil {
				return err
			}
		}
		return app.Each(ctx, st, people, func(ctx context.Context, p person) (any, string, error) {
			return do(o, ctx, *w, p)
		})
	}
	return complete.Set(cmd, complete.Spec{
		Args: []complete.Func{completeWorkspaces(st, false)}, Rest: completeMembers(st),
	})
}

// openMembers opens the session, and finds the workspace given first and
// the users after it.
func openMembers(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *workspace, []person, error) {
	args, err := st.Args(ctx, cmd, workspaceField(st), app.Field{Title: st.Locale.Get("Member"), Required: true})
	if err != nil {
		return nil, nil, nil, err
	}
	if len(args) < 2 || args[0] == "" || args[1] == "" {
		return nil, nil, nil, wrongArgs(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, nil, err
	}
	w, err := o.workspace(ctx, args[0], new(false))
	if err != nil {
		return nil, nil, nil, err
	}
	people := make([]person, len(args)-1)
	for i, ref := range args[1:] {
		p, errUser := o.user(ctx, ref)
		if errUser != nil {
			return nil, nil, nil, errUser
		}
		people[i] = *p
	}
	return o, w, people, nil
}

func eraseCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "erase-member",
		Usage:     loc.Get("Remove a member from a workspace for good, and erase their data from it"),
		ArgsUsage: loc.Get("<workspace> <user>"),
		Description: loc.Get(
			"Only on their written request: it can't be undone, and it is written to the admin log. Their messages and comments are erased, what only they could see is deleted, and what they shared (pages, tasks, events) stays without their name. Their account and their other workspaces stay. It asks twice: a question, then their email to type; a script gives --yes and --confirm.",
		),
		Flags: []cli.Flag{&cli.StringFlag{
			Name: flagConfirm, Usage: loc.Get("the `email` of the member, to confirm without being asked"),
		}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, w, p, err := openMember(ctx, st, cmd)
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, loc.Get(
				"Erase the data of %s from %s? They leave it for good. This can't be undone.", p.Email, w.Name,
			)); err != nil {
				return err
			}
			if err = confirmEmail(ctx, st, cmd, *p); err != nil {
				return err
			}
			if _, err = o.c.WorkspacesAdminIdMembersUserIdDataDeleteWithResponse(ctx, w.Id, p.ID); err != nil {
				return o.failed(err)
			}
			return st.Printer.Message(p, loc.Get("%s left %s, and their data there is being erased", p.Email, w.Name))
		},
	}, complete.Spec{Args: []complete.Func{completeWorkspaces(st, false), completeMembers(st)}})
}

// confirmEmail checks the email of p given with --confirm, or typed:
// --yes alone is not enough.
func confirmEmail(ctx context.Context, st *app.State, cmd *cli.Command, p person) error {
	loc := st.Locale
	check := func(text string) error {
		if strings.EqualFold(strings.TrimSpace(text), p.Email) {
			return nil
		}
		return app.UsageError{Err: loc.Errorf("this is not the email of the member, %s", p.Email)}
	}
	if cmd.IsSet(flagConfirm) {
		return check(cmd.String(flagConfirm))
	}
	env, ok := st.Printer.Views()
	if !ok {
		return app.UsageError{Err: loc.Errorf("give the email of the member too, with --confirm")}
	}
	_, err := tui.Input(ctx, env, loc.Get("Type the email of the member to erase their data"), "", check)
	return err //nolint:wrapcheck // The view's own error, or none.
}

func exportCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "export-member",
		Usage:     loc.Get("Export the data of a member from a workspace"),
		ArgsUsage: loc.Get("<workspace> <user>"),
		Description: loc.Get(
			"Only on their written request: it is written to the admin log. The archive is mine to download, among my own exports, and to hand to them. One an hour for a member.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, w, p, err := openMember(ctx, st, cmd)
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, o.exportQuestion(*w, *p)); err != nil {
				return err
			}
			raw, text, err := o.export(ctx, *w, *p)
			if err != nil {
				return err
			}
			return st.Printer.Message(raw, text)
		},
	}, complete.Spec{Args: []complete.Func{completeWorkspaces(st, false), completeMembers(st)}})
}

func (o *opened) exportQuestion(w workspace, p person) string {
	return o.st.Locale.Get("Export the data of %s from %s? Only on their written request.", p.Email, w.Name)
}

func (o *opened) export(ctx context.Context, w workspace, p person) (any, string, error) {
	loc := o.st.Locale
	res, err := o.c.ExportsAdminIdMembersUserIdPostWithResponse(ctx, w.Id, p.ID)
	if err != nil {
		return nil, "", o.failed(err)
	}
	if res.JSON201 == nil {
		return res.JSON200, loc.Get("export %s is still being built", res.JSON200.Id), nil
	}
	return res.JSON201, loc.Get(
		"export %[1]s started: get it with bp -w %[2]s me export download %[1]s once it is ready",
		res.JSON201.Id, o.ws.Host,
	), nil
}

// openMember opens the session, and finds the workspace and the only user
// given.
func openMember(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *workspace, *person, error) {
	if cmd.Args().Len() > 2 {
		return nil, nil, nil, wrongArgs(st, cmd)
	}
	o, w, people, err := openMembers(ctx, st, cmd)
	if err != nil {
		return nil, nil, nil, err
	}
	return o, w, &people[0], nil
}

// askUser asks for the email of a user, and finds them.
func (o *opened) askUser(ctx context.Context, env tui.Env, title string) (*person, error) {
	var found *person
	_, err := tui.Input(ctx, env, title, "", func(text string) error {
		var errUser error
		found, errUser = o.user(ctx, strings.TrimSpace(text))
		return errUser
	})
	return found, err //nolint:wrapcheck // An aborted form, as is.
}
