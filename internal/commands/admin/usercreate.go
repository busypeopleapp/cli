package admin

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/oapi-codegen/runtime/types"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/tui"
)

const flagWorkspace = "workspace"

// newUser is a user to create, and the names of the workspaces they join.
type newUser struct {
	in    api.UsersPostInput
	where []string
}

func userCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdCreate,
		Aliases:   []string{cmdAdd},
		Usage:     loc.Get("Create a user, in one or more workspaces, and invite them"),
		ArgsUsage: loc.Get("<email>"),
		Description: loc.Get(
			`With their name, as in a mail: "Ada Lovelace <ada@example.com>", or with --first-name and --last-name: it is theirs in the instance and in each workspace given. A mail invites them to the first one, to choose a password; when the instance sends no mail, bp shows the link to give them. It is all done, or nothing is. --instance-admin asks first (--yes in scripts). Someone who has an account is added to a workspace with bp adm ws members add. Here --workspace is where they go: another instance is chosen with bp -w before the command.`,
		),
		DisableSliceFlagSeparator: true,
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name: flagWorkspace, Usage: loc.Get("a `workspace` they join, needed; repeatable"),
			},
			&cli.StringFlag{Name: flagFirstName, Usage: loc.Get("their first `name`")},
			&cli.StringFlag{Name: flagLastName, Usage: loc.Get("their last `name`")},
			&cli.StringFlag{Name: flagMiddleName, Usage: loc.Get("their middle `name`")},
			&cli.StringFlag{Name: flagNickname, Usage: loc.Get("their `nickname`")},
			&cli.StringFlag{Name: flagTitle, Usage: loc.Get("their `title`, such as Dr")},
			&cli.StringFlag{
				Name: flagLocale,
				Usage: loc.Get(
					"the `language` of the account, such as fr_FR; that of the first workspace by default",
				),
			},
			&cli.BoolFlag{Name: flagInstanceAdmin, Usage: loc.Get("an administrator of the instance")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return createUser(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagWorkspace: completeWorkspaces(st, false),
		flagLocale:    complete.Words(i18n.Supported()...),
	}})
}

func createUser(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd,
		app.Field{Title: loc.Get("Email"), Required: true, Check: checkEmail(st)},
		app.Field{Title: loc.Get("First name"), Flag: flagFirstName, Required: true},
		app.Field{Title: loc.Get("Last name"), Flag: flagLastName, Required: true},
		app.Field{
			Title: loc.Get("Workspace"), Flag: flagWorkspace, Required: true, Complete: completeWorkspaces(st, false),
		},
		app.Field{Title: loc.Get("Role"), Flag: flagInstanceAdmin, Choices: roleOptions(st)},
	)
	if err != nil {
		return err
	}
	if len(args) != 1 || args[0] == "" {
		return wrongArgs(st, cmd)
	}
	if err = checkLocale(st, cmd); err != nil {
		return err
	}
	a, err := st.ParseAddress(args[0])
	if err != nil {
		return err
	}
	name := givenNames(cmd)
	name = fullName{cmp.Or(name.first, a.First), cmp.Or(name.last, a.Last)}
	refs := cmd.StringSlice(flagWorkspace)
	if err = completeUser(ctx, st, a.Email, &name, &refs); err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	u, err := o.newUser(ctx, a.Email, name, refs, cmd.Bool(flagInstanceAdmin))
	if err != nil {
		return err
	}
	u.in.MiddleName, u.in.Nickname, u.in.Title = text(
		cmd,
		flagMiddleName,
	), text(
		cmd,
		flagNickname,
	), text(
		cmd,
		flagTitle,
	)
	if locale := cmd.String(flagLocale); locale != "" {
		u.in.Locale = new(api.UsersPostInputLocale(locale))
	}
	made, err := o.postUser(ctx, *u, func(question string) error { return st.Confirm(ctx, question) })
	if err != nil {
		return err
	}
	if link := deref(made.ActivationLink); link != "" {
		if err = st.Printer.Notice(linkText(st, a.Email, link)); err != nil {
			return err //nolint:wrapcheck // The output's own error.
		}
	}
	return st.Printer.Message(made, o.createdText(*u, *made))
}

// text is what flag gives, nil when empty.
func text(cmd *cli.Command, flag string) *string {
	if value := strings.TrimSpace(cmd.String(flag)); value != "" {
		return &value
	}
	return nil
}

func checkEmail(st *app.State) func(string) error {
	return func(text string) error {
		_, err := st.ParseAddress(text)
		return err //nolint:wrapcheck // Not an email, as is.
	}
}

// checkLocale refuses a language BusyPeople doesn't have.
func checkLocale(st *app.State, cmd *cli.Command) error {
	if !cmd.IsSet(flagLocale) || slices.Contains(i18n.Supported(), cmd.String(flagLocale)) {
		return nil
	}
	return app.UsageError{Err: st.Locale.Errorf("--%s takes one of: %s", flagLocale,
		strings.Join(i18n.Supported(), ", "))}
}

func roleOptions(st *app.State) []tui.Option[string] {
	return []tui.Option[string]{
		{Label: st.Locale.Get("user"), Value: ""},
		{Label: st.Locale.Get("instance admin"), Value: strconv.FormatBool(true)},
	}
}

// completeUser asks for the name and the workspace of email when they are
// missing, in the interactive mode; a script fails.
func completeUser(ctx context.Context, st *app.State, email string, name *fullName, refs *[]string) error {
	loc := st.Locale
	env, views := st.Printer.Views()
	switch {
	case name.whole():
	case !views:
		return app.UsageError{Err: loc.Errorf(
			`%s needs a first and a last name: "Ada Lovelace <ada@example.com>", or --first-name and --last-name`,
			email,
		)}
	default:
		asked, err := askNames(ctx, st, env, person{Email: email}, *name)
		if err != nil {
			return err
		}
		*name = asked
	}
	if len(*refs) > 0 {
		return nil
	}
	if !views {
		return app.UsageError{Err: loc.Errorf("%s needs a workspace to be in: give --workspace", email)}
	}
	var ref string
	field, err := workspaceChoice(ctx, st, &ref)
	if err != nil {
		return err
	}
	if err = tui.Form(ctx, env, []tui.FormField{field}); err != nil {
		return err //nolint:wrapcheck // An aborted form, as is.
	}
	*refs = []string{strings.TrimSpace(ref)}
	return nil
}

// workspaceChoice is the field of a form that asks for a workspace.
func workspaceChoice(ctx context.Context, st *app.State, ref *string) (tui.FormField, error) {
	field := tui.FormField{Title: st.Locale.Get("Workspace"), Value: ref, Required: true}
	values, err := completeWorkspaces(st, false)(ctx, nil)
	for _, v := range values {
		field.Options = append(field.Options, tui.Option[string]{
			Label: v.Description + " (" + v.Value + ")", Value: v.Value,
		})
	}
	return field, err
}

// newUser finds the workspaces refs name.
func (o *opened) newUser(
	ctx context.Context, email string, name fullName, refs []string, admin bool,
) (*newUser, error) {
	u := &newUser{in: api.UsersPostInput{Email: types.Email(email), FirstName: name.first, LastName: name.last}}
	if admin {
		u.in.InstanceAdmin = &admin
	}
	for _, ref := range refs {
		w, err := o.workspace(ctx, ref, new(false))
		if err != nil {
			return nil, err
		}
		if slices.Contains(u.in.Workspaces, w.Id) {
			continue
		}
		u.in.Workspaces, u.where = append(u.in.Workspaces, w.Id), append(u.where, w.Name)
	}
	return u, nil
}

// postUser creates u, once confirm agreed to make them an instance admin.
func (o *opened) postUser(
	ctx context.Context, u newUser, confirm func(question string) error,
) (*api.UsersPostOutput, error) {
	loc, email := o.st.Locale, string(u.in.Email)
	if deref(u.in.InstanceAdmin) {
		if err := confirm(o.instanceAdminQuestion(email)); err != nil {
			return nil, err
		}
	}
	res, err := o.c.UsersPostWithResponse(ctx, u.in)
	if errors.Is(err, api.ErrConflict) {
		return nil, exitcode.New(exitcode.Conflict, loc.Errorf(
			"%[1]s already has an account: add them to a workspace with bp adm ws members add <workspace> %[1]s", email,
		))
	}
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON201, nil
}

func (o *opened) instanceAdminQuestion(email string) string {
	return o.st.Locale.Get("Make %s an instance admin? They manage all its workspaces, users and settings.", email)
}

// createdText says that u is made, and whether they were written to.
func (o *opened) createdText(u newUser, made api.UsersPostOutput) string {
	loc, email, where := o.st.Locale, string(made.Email), strings.Join(u.where, ", ")
	if deref(made.ActivationLink) != "" {
		return loc.Get("user %s created, in %s", email, where)
	}
	return loc.Get("user %[1]s created, in %[2]s: the invitation was sent to %[1]s", email, where)
}

func linkText(st *app.State, email, link string) string {
	return st.Locale.Get("This instance sends no mail: give %s this link, to choose a password: %s", email, link)
}

// createUserIn asks for a user, and creates them. A link to give them goes
// to later, for when the view closes: its status line would cut it.
func (o *opened) createUserIn(ctx context.Context, env tui.Env, later func(text string)) (string, error) {
	loc := o.st.Locale
	var email, ref, role string
	var name fullName
	workspace, err := workspaceChoice(ctx, o.st, &ref)
	if err != nil {
		return "", err
	}
	if err = tui.Form(ctx, env, []tui.FormField{
		{Title: loc.Get("Email"), Value: &email, Required: true, Check: checkEmail(o.st)},
		{Title: loc.Get("First name"), Value: &name.first, Required: true},
		{Title: loc.Get("Last name"), Value: &name.last, Required: true},
		workspace,
		{Title: loc.Get("Role"), Value: &role, Options: roleOptions(o.st)},
	}); err != nil {
		return "", err //nolint:wrapcheck // An aborted form, as is.
	}
	a, err := o.st.ParseAddress(email)
	if err != nil {
		return "", err //nolint:wrapcheck // Not an email, as is.
	}
	name = fullName{strings.TrimSpace(name.first), strings.TrimSpace(name.last)}
	u, err := o.newUser(ctx, a.Email, name, []string{ref}, role != "")
	if err != nil {
		return "", err
	}
	made, err := o.postUser(ctx, *u, func(question string) error { return o.st.ConfirmIn(ctx, env, question) })
	if err != nil {
		return "", err
	}
	if link := deref(made.ActivationLink); link != "" {
		later(linkText(o.st, a.Email, link))
		return loc.Get("user %s created, with a link to give them, shown when this list closes", a.Email), nil
	}
	return o.createdText(*u, *made), nil
}
