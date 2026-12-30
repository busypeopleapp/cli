package admin

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
)

const (
	flagBots = "bots"
	flagSort = "sort"

	sortEmail = "email"
)

type (
	user       = api.UsersUserOutput
	account    = api.UsersUserDetailsOutput
	membership = api.UsersUserWorkspaceMembershipOutput
)

// sorting is an order of the server, from the end or not.
type sorting struct {
	order api.UsersGetParamsOrder
	desc  bool
}

// userSorts are the values of --sort. The server puts the administrators
// and the active accounts first, unless asked from the end.
var userSorts = map[string]sorting{
	sortEmail: {api.UsersGetParamsOrderEmail, false},
	"created": {api.UsersGetParamsOrderCreation, true},
	"role":    {api.UsersGetParamsOrderRole, false},
	"account": {api.UsersGetParamsOrderActive, true},
}

func usersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    cmdUsers,
		Aliases: []string{"u"},
		Usage:   loc.Get("The users of the instance: their accounts, names, sessions and workspaces"),
		Description: loc.Get(
			"A user is named by their email, their id, or me. Who is in a workspace is managed with bp adm ws members.",
		),
		Commands: []*cli.Command{
			userListCommand(st), userShowCommand(st), userCreateCommand(st), userUpdateCommand(st),
			userNamesCommand(st), userSignOutCommand(st), userResetMFACommand(st), userWorkspacesCommand(st),
		},
	}
}

func userListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdList,
		Aliases:   []string{aliasList},
		Usage:     loc.Get("List the users of the instance, by email"),
		ArgsUsage: loc.Get("[search]"),
		Description: loc.Get(
			"The search is looked for in the emails. In the interactive mode, a view: Enter shows a user, n creates one, w opens their workspaces, e changes their account, r their names, x signs them out, m resets their second factors.",
		),
		Flags: append(app.ListFlags(loc),
			&cli.StringFlag{
				Name: flagSort,
				Usage: loc.Get(
					"sorts by `email`, created (the latest first), role (the instance admins first) or account (the disabled first)",
				),
			},
			&cli.BoolFlag{Name: flagBots, Usage: loc.Get("the bots of the integrations, instead of people")},
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			by, ok := userSorts[cmp.Or(cmd.String(flagSort), sortEmail)]
			if !ok {
				return app.UsageError{Err: loc.Errorf("--%s takes one of: %s", flagSort,
					strings.Join(slices.Sorted(maps.Keys(userSorts)), ", "))}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			query := api.UsersGetParams{Order: &by.order}
			if by.desc {
				query.OrderDesc = new(true)
			}
			if cmd.Bool(flagBots) {
				query.Bots = new(true)
			}
			if search := strings.Join(cmd.Args().Slice(), " "); search != "" {
				query.Email = &search
			}
			return o.listUsers(ctx, query, opts.Options)
		},
	}, complete.Spec{Flags: map[string]complete.Func{
		flagSort: complete.Words(slices.Sorted(maps.Keys(userSorts))...),
	}})
}

func (o *opened) listUsers(ctx context.Context, query api.UsersGetParams, opts paging.Options) error {
	found, err := o.users(ctx, query, opts)
	if err != nil {
		return err
	}
	if env, ok := o.st.Printer.Views(); ok && len(found) > 0 {
		return o.usersView(ctx, env, found, query, opts)
	}
	list := o.st.Printer.List(userColumns(o.st)...).Empty(o.st.Locale.Get("No user."))
	for _, u := range found {
		if err = list.Add(u, o.userRow(u)...); err != nil {
			return err
		}
	}
	return list.Close(ctx)
}

func userColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("EMAIL"), loc.Get("ROLE"), loc.Get("ACCOUNT"), loc.Get("CREATED")}
}

func (o *opened) userRow(u user) []string {
	return []string{
		string(u.Email), o.roleText(u.InstanceAdmin), o.accountText(u),
		i18n.Day(o.st.Locale, u.CreatedAt.Local()),
	}
}

func (o *opened) roleText(admin bool) string {
	if admin {
		return o.st.Locale.Get("instance admin")
	}
	return ""
}

// accountText is whether u can sign in. Invited, they have no password
// and are inactive until they choose one; active without a password, they
// sign in another way.
func (o *opened) accountText(u user) string {
	loc := o.st.Locale
	switch {
	case u.Kind == api.UsersUserOutputKindBot:
		return loc.Get("bot")
	case invited(u):
		return loc.Get("invited")
	case !u.Active:
		return loc.Get("disabled")
	case !u.Password:
		return loc.Get("no password")
	}
	return loc.Get("active")
}

// invited is whether u still has to choose a password.
func invited(u user) bool {
	return u.Kind != api.UsersUserOutputKindBot && !u.Active && !u.Password
}

func userShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdShow,
		Usage:     loc.Get("Show a user: their account, and their name in each workspace"),
		ArgsUsage: loc.Get("<user>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, a, err := openUser(ctx, st, cmd)
			if err != nil {
				return err
			}
			fields, err := o.userFields(ctx, *a)
			if err != nil {
				return err
			}
			return st.Printer.Object(a, fields)
		},
	}, complete.Spec{Args: []complete.Func{completeUsers(st)}})
}

// userOf is what the lists have of a.
func userOf(a account) user {
	return user{
		Active: a.Active, CreatedAt: a.CreatedAt, Email: a.Email, Id: a.Id, InstanceAdmin: a.InstanceAdmin,
		Kind: api.UsersUserOutputKind(a.Kind), Locale: a.Locale, Password: a.Password, TimeZone: a.TimeZone,
		UpdatedAt: a.UpdatedAt,
	}
}

// userFields are what is shown of a, their name in each workspace last.
func (o *opened) userFields(ctx context.Context, a account) ([]output.Field, error) {
	loc := o.st.Locale
	role, factors, zone := o.roleText(a.InstanceAdmin), loc.Get("none"), deref(a.TimeZone)
	if role == "" {
		role = loc.Get("user")
	}
	if a.MfaEnabled {
		factors = loc.Get("on")
	}
	if zone == "" {
		zone = loc.Get("the one of the device")
	}
	fields := []output.Field{
		{Label: loc.Get("ID"), Value: a.Id.String()},
		{Label: loc.Get("Email"), Value: string(a.Email)},
	}
	if n, _ := nameIn(a.Names, scope{}); nameText(n) != "" {
		fields = append(fields, output.Field{Label: loc.Get("Name"), Value: nameText(n)})
	}
	fields = append(fields,
		output.Field{Label: loc.Get("Role"), Value: role},
		output.Field{Label: loc.Get("Account"), Value: o.accountText(userOf(a))},
		output.Field{Label: loc.Get("Second factors"), Value: factors},
		output.Field{Label: loc.Get("Language"), Value: a.Locale},
		output.Field{Label: loc.Get("Time zone"), Value: zone},
		output.Field{Label: loc.Get("Created"), Value: i18n.Day(loc, a.CreatedAt.Local())},
	)
	// The workspaces of a are given by slug: their names are read.
	in, err := o.workspacesOf(ctx, person{a.Id, string(a.Email)})
	if err != nil {
		return nil, err
	}
	for _, m := range in {
		n, _ := nameIn(a.Names, scopeOf(m))
		name := nameText(n)
		if name == "" {
			name = loc.Get("the name of the instance")
		}
		fields = append(fields, output.Field{Label: loc.Get("In %s", m.Name), Value: name})
	}
	return fields, nil
}

// nameText is a name on one line: Dr Ada King Lovelace (Countess).
func nameText(n api.UsersUserNamesOutput) string {
	parts := []string{}
	for _, part := range []*string{n.Title, n.FirstName, n.MiddleName, n.LastName} {
		if text := deref(part); text != "" {
			parts = append(parts, text)
		}
	}
	if nickname := deref(n.Nickname); nickname != "" {
		parts = append(parts, "("+nickname+")")
	}
	return strings.Join(parts, " ")
}

// account is all there is to know of the user ref names.
func (o *opened) account(ctx context.Context, ref string) (*account, error) {
	p, err := o.user(ctx, ref)
	if err != nil {
		return nil, err
	}
	res, err := o.c.UsersUserIdGetWithResponse(ctx, p.ID, &api.UsersUserIdGetParams{Details: new(true)})
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}

// notBot refuses a change to a bot, which its integration manages: the
// server would fail on it, or it means nothing.
func (o *opened) notBot(u user) error {
	if u.Kind != api.UsersUserOutputKindBot {
		return nil
	}
	return exitcode.New(exitcode.Forbidden, o.st.Locale.Errorf(
		"%s is the bot of an integration, which manages it: it can't be changed here", string(u.Email),
	))
}

func userField(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("User"), Required: true, Complete: completeUsers(st)}
}

// openUser opens the session, and finds the user of the only argument.
func openUser(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *account, error) {
	args, err := st.Args(ctx, cmd, userField(st))
	if err != nil {
		return nil, nil, err
	}
	if len(args) != 1 || args[0] == "" {
		return nil, nil, wrongArgs(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, err
	}
	a, err := o.account(ctx, args[0])
	return o, a, err
}

func userWorkspacesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdWorkspaces,
		Aliases:   []string{"ws"},
		Usage:     loc.Get("List the workspaces a user is in"),
		ArgsUsage: loc.Get("<user>"),
		Description: loc.Get(
			"Add them to one, or remove them, with bp adm ws members. In the interactive mode, a view: r changes their name in a workspace.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, a, err := openUser(ctx, st, cmd)
			if err != nil {
				return err
			}
			p := person{a.Id, string(a.Email)}
			if env, ok := st.Printer.Views(); ok {
				return o.userWorkspacesView(ctx, env, p)
			}
			found, err := o.workspacesOf(ctx, p)
			if err != nil {
				return err
			}
			list := st.Printer.List(membershipColumns(st)...).Empty(loc.Get("They are in no workspace."))
			for _, m := range found {
				if err = list.Add(m, o.membershipRow(m)...); err != nil {
					return err
				}
			}
			return list.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{completeUsers(st)}})
}

// workspacesOf are the workspaces p is in, by slug.
func (o *opened) workspacesOf(ctx context.Context, p person) ([]membership, error) {
	res, err := o.c.UsersUserIdWorkspacesGetWithResponse(ctx, p.ID)
	if err != nil {
		return nil, o.failed(err)
	}
	return slices.SortedFunc(slices.Values(res.JSON200.Memberships), func(a, b membership) int {
		return strings.Compare(a.Slug, b.Slug)
	}), nil
}

func membershipColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("SLUG"), loc.Get("NAME"), loc.Get("ROLE"), loc.Get("STATE"), loc.Get("SINCE")}
}

func (o *opened) membershipRow(m membership) []string {
	role := o.st.Locale.Get("member")
	if m.IsAdmin {
		role = o.st.Locale.Get("admin")
	}
	return []string{
		m.Slug, m.Name, role, o.stateText(workspace{State: m.State}, &labels{}),
		i18n.Day(o.st.Locale, m.Since.Local()),
	}
}
