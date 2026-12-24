package admin

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagMiddleName = "middle-name"
	flagNickname   = "nickname"
	flagTitle      = "title"
)

type (
	userNames   = api.UsersUserNamesOutput
	nameChanges = api.UsersPatchNamesByIDInput
)

// scope is where a name is used: a workspace, or the whole instance when
// it is zero.
type scope struct {
	id         uuid.UUID
	slug, name string
}

func (s scope) instance() bool { return s == scope{} }

func scopeOf(m membership) scope { return scope{m.Id, m.Slug, m.Name} }

// nameIn is the name someone has in where, among theirs by workspace id,
// and whether they have one of their own there.
func nameIn(names map[string]userNames, where scope) (userNames, bool) {
	var key string
	if !where.instance() {
		key = where.id.String()
	}
	n, ok := names[key]
	return n, ok
}

// renamed is a name that changed, for the JSON modes: without a
// workspace, that of the instance.
type renamed struct {
	User      person     `json:"user"`
	Workspace string     `json:"workspace,omitempty"`
	Names     *userNames `json:"names"`
}

// namePart is a part of a name.
type namePart struct {
	flag, label string
	// needed can't be empty in a workspace.
	needed bool
	value  func(n userNames) *string
	field  func(in *nameChanges) **string
}

func nameParts(st *app.State) []namePart {
	loc := st.Locale
	return []namePart{
		{
			flagFirstName, loc.Get("First name"), true,
			func(n userNames) *string { return n.FirstName }, func(in *nameChanges) **string { return &in.FirstName },
		},
		{
			flagLastName, loc.Get("Last name"), true,
			func(n userNames) *string { return n.LastName }, func(in *nameChanges) **string { return &in.LastName },
		},
		{
			flagMiddleName, loc.Get("Middle name"), false,
			func(n userNames) *string { return n.MiddleName }, func(in *nameChanges) **string { return &in.MiddleName },
		},
		{
			flagNickname, loc.Get("Nickname"), false,
			func(n userNames) *string { return n.Nickname }, func(in *nameChanges) **string { return &in.Nickname },
		},
		{
			flagTitle, loc.Get("Title"), false,
			func(n userNames) *string { return n.Title }, func(in *nameChanges) **string { return &in.Title },
		},
	}
}

func userNamesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "names",
		Usage:     loc.Get("Change the name of a user in a workspace, or in the instance"),
		ArgsUsage: loc.Get("<user> [workspace]"),
		Description: loc.Get(
			`Without a workspace, the name they have in the instance: bp gives it to them in the workspaces they are added to. Only what is given changes; an empty value clears it, but for the first and last names in a workspace: --nickname "". Each workspace says whether it uses titles and nicknames. Without a flag in the interactive mode, a form has them all.`,
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagFirstName, Usage: loc.Get("their first `name`")},
			&cli.StringFlag{Name: flagLastName, Usage: loc.Get("their last `name`")},
			&cli.StringFlag{Name: flagMiddleName, Usage: loc.Get("their middle `name`")},
			&cli.StringFlag{Name: flagNickname, Usage: loc.Get("their `nickname`")},
			&cli.StringFlag{Name: flagTitle, Usage: loc.Get("their `title`, such as Dr")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return changeNames(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{completeUsers(st), completeWorkspacesOf(st)}})
}

func changeNames(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd, userField(st))
	if err != nil {
		return err
	}
	if len(args) == 0 || len(args) > 2 || args[0] == "" {
		return wrongArgs(st, cmd)
	}
	in, err := namesGiven(st, cmd)
	if err != nil {
		return err
	}
	env, views := st.Printer.Views()
	if in == (nameChanges{}) && !views {
		return app.UsageError{Err: loc.Errorf(
			"nothing to change: give --first-name, --last-name, --middle-name, --nickname or --title",
		)}
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	a, err := o.account(ctx, args[0])
	if err != nil {
		return err
	}
	if err = o.notBot(userOf(*a)); err != nil {
		return err
	}
	where, err := o.scope(ctx, env, *a, cmd.Args().Slice())
	if err != nil {
		return err
	}
	if in == (nameChanges{}) {
		if in, err = o.askNameParts(ctx, env, *a, where); err != nil {
			return err
		}
	}
	if in == (nameChanges{}) {
		return st.Printer.Message(nil, loc.Get("nothing changed"))
	}
	now, text, err := o.rename(ctx, *a, where, in)
	if err != nil {
		return err
	}
	return st.Printer.Message(now, text)
}

// namesGiven are the changes the flags of cmd ask for.
func namesGiven(st *app.State, cmd *cli.Command) (nameChanges, error) {
	var in nameChanges
	for _, part := range nameParts(st) {
		if !cmd.IsSet(part.flag) {
			continue
		}
		value := strings.TrimSpace(cmd.String(part.flag))
		if value == "" && part.needed && cmd.Args().Len() == 2 {
			return in, app.UsageError{Err: st.Locale.Errorf("--%s can't be empty in a workspace", part.flag)}
		}
		*part.field(&in) = &value
	}
	return in, nil
}

// scope is where the name of a changes: the workspace of args, the user
// first, or the instance without one. Run without arguments, it asks.
func (o *opened) scope(ctx context.Context, env tui.Env, a account, args []string) (scope, error) {
	loc := o.st.Locale
	if len(args) == 1 {
		return scope{}, nil
	}
	found, err := o.workspacesOf(ctx, person{a.Id, string(a.Email)})
	if err != nil {
		return scope{}, err
	}
	var ref string
	if len(args) == 2 {
		ref = args[1]
	} else {
		options := []tui.Option[string]{{Label: loc.Get("the instance"), Value: ""}}
		for _, m := range found {
			options = append(options, tui.Option[string]{Label: m.Name, Value: m.Id.String()})
		}
		if err = tui.Form(ctx, env, []tui.FormField{
			{Title: loc.Get("Their name in"), Value: &ref, Options: options},
		}); err != nil || ref == "" {
			return scope{}, err //nolint:wrapcheck // An aborted form, as is.
		}
	}
	m, err := refs.Pick(loc, ref, found,
		func(m membership) (uuid.UUID, []string) { return m.Id, []string{m.Slug, m.Name} },
		exitcode.New(exitcode.NotFound, loc.Errorf("%s is in no workspace %s: see bp adm u ws", string(a.Email), ref)))
	if err != nil {
		return scope{}, err //nolint:wrapcheck // Not found, as is.
	}
	return scopeOf(*m), nil
}

// askNameParts asks for the name of a in where, and returns what changed.
func (o *opened) askNameParts(ctx context.Context, env tui.Env, a account, where scope) (nameChanges, error) {
	loc := o.st.Locale
	parts := nameParts(o.st)
	was, own := nameIn(a.Names, where)
	start := was
	if !own {
		start, _ = nameIn(a.Names, scope{})
	}
	answers, fields := make([]string, len(parts)), make([]tui.FormField, len(parts))
	for i, part := range parts {
		answers[i] = deref(part.value(start))
		fields[i] = tui.FormField{Title: part.label, Value: &answers[i], Required: part.needed && !where.instance()}
		if !fields[i].Required {
			fields[i].Title = loc.Get("%s (optional)", part.label)
		}
	}
	var in nameChanges
	if err := tui.Form(ctx, env, fields); err != nil {
		return in, err //nolint:wrapcheck // An aborted form, as is.
	}
	for i, part := range parts {
		if answer := strings.TrimSpace(answers[i]); answer != deref(part.value(was)) {
			*part.field(&in) = &answer
		}
	}
	return in, nil
}

// rename makes the changes in to the name of a in where.
func (o *opened) rename(ctx context.Context, a account, where scope, in nameChanges) (*renamed, string, error) {
	loc, email := o.st.Locale, string(a.Email)
	if _, own := nameIn(a.Names, where); !own && !where.instance() {
		// Until they have a name there, that of the instance shows: the
		// parts that don't change are kept.
		instance, _ := nameIn(a.Names, scope{})
		for _, part := range nameParts(o.st) {
			if field := part.field(&in); *field == nil && part.needed {
				*field = part.value(instance)
			}
		}
	}
	names, err := o.patchNames(ctx, a.Id, where, in)
	if err != nil {
		return nil, "", o.failed(err)
	}
	now := &renamed{person{a.Id, email}, where.slug, names}
	name := nameText(*names)
	switch {
	case where.instance() && name == "":
		return now, loc.Get("%s has no name in the instance anymore", email), nil
	case where.instance():
		return now, loc.Get("%s is %s in the instance", email, name), nil
	}
	return now, loc.Get("%s is %s in %s", email, name, where.name), nil
}

// patchNames makes the changes in to the name of user in where.
func (o *opened) patchNames(ctx context.Context, user uuid.UUID, where scope, in nameChanges) (*userNames, error) {
	if where.instance() {
		res, err := o.c.UsersUserIdNamesPatchWithResponse(ctx, user, api.UsersPatchNamesInput(in))
		if err != nil {
			return nil, err //nolint:wrapcheck // Told by the caller.
		}
		return res.JSON200, nil
	}
	res, err := o.c.UsersUserIdNamesWorkspacePatchWithResponse(ctx, user, where.id, in)
	if err != nil {
		return nil, err //nolint:wrapcheck // Told by the caller.
	}
	return res.JSON200, nil
}
