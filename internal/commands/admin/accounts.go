package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagInstanceAdmin = "instance-admin"
	flagDisabled      = "disabled"
	flagLocale        = "locale"
	flagTimezone      = "timezone"

	contentJSON = "application/json"
)

// accountChanges are the fields of a user that change, by their name in
// the API: only what is given is sent, as a null time zone clears it.
type accountChanges struct {
	admin, active *bool
	locale, zone  *string
}

func (c accountChanges) none() bool { return c == accountChanges{} }

func (c accountChanges) fields() map[string]any {
	fields := map[string]any{}
	if c.admin != nil {
		fields["instance_admin"] = *c.admin
	}
	if c.active != nil {
		fields["active"] = *c.active
	}
	if c.locale != nil {
		fields["locale"] = *c.locale
	}
	if c.zone != nil {
		fields["time_zone"] = nil
		if *c.zone != "" {
			fields["time_zone"] = *c.zone
		}
	}
	return fields
}

func userUpdateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdUpdate,
		Aliases:   []string{aliasEdit},
		Usage:     loc.Get("Change the account of a user: disabled or not, instance admin or not, language, time zone"),
		ArgsUsage: loc.Get("<user>"),
		Description: loc.Get(
			`Only what is given changes. Disabled, they can't sign in, and their sessions end; --disabled=false lets them in again. An instance admin manages all its workspaces, users and settings; --instance-admin=false takes it back. Both ask first (--yes in scripts), and neither can be done to my own account. An empty time zone takes the one of the device: --timezone "". Their email can't be changed; their names are: bp adm u names. Without a flag in the interactive mode, a form has them all.`,
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  flagInstanceAdmin,
				Usage: loc.Get("an administrator of the instance (=false: no longer)"),
			},
			&cli.BoolFlag{Name: flagDisabled, Usage: loc.Get("can't sign in (=false: can again)")},
			&cli.StringFlag{
				Name: flagLocale, Usage: loc.Get("the `language` BusyPeople writes to them in, such as fr_FR"),
			},
			&cli.StringFlag{Name: flagTimezone, Usage: loc.Get("their time `zone`, such as Europe/Paris")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return changeAccount(ctx, st, cmd) },
	}, complete.Spec{
		Args: []complete.Func{completeUsers(st)},
		Flags: map[string]complete.Func{
			flagLocale: complete.Words(i18n.Supported()...),
			flagTimezone: func(context.Context, *cli.Command) ([]complete.Value, error) {
				if st.Zone == "" {
					return nil, nil
				}
				return []complete.Value{{Value: st.Zone, Description: loc.Get("the one of this computer")}}, nil
			},
		},
	})
}

func changeAccount(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	changes := changesGiven(cmd)
	env, views := st.Printer.Views()
	if changes.none() && !views {
		return app.UsageError{Err: loc.Errorf(
			"nothing to change: give --instance-admin, --disabled, --locale or --timezone",
		)}
	}
	if err := checkLocale(st, cmd); err != nil {
		return err
	}
	o, a, err := openUser(ctx, st, cmd)
	if err != nil {
		return err
	}
	u := userOf(*a)
	if err = o.notBot(u); err != nil {
		return err
	}
	if changes.none() {
		if changes, err = o.askAccount(ctx, env, u); err != nil {
			return err
		}
	}
	if changes.none() {
		return st.Printer.Message(u, loc.Get("nothing changed"))
	}
	now, err := o.updateUser(ctx, u, changes,
		func(question string) error { return st.Confirm(ctx, question) })
	if err != nil {
		return err
	}
	return st.Printer.Message(now, loc.Get("%s changed", string(now.Email)))
}

// changesGiven are the changes the flags of cmd ask for.
func changesGiven(cmd *cli.Command) accountChanges {
	var c accountChanges
	if cmd.IsSet(flagInstanceAdmin) {
		c.admin = new(cmd.Bool(flagInstanceAdmin))
	}
	if cmd.IsSet(flagDisabled) {
		c.active = new(!cmd.Bool(flagDisabled))
	}
	if cmd.IsSet(flagLocale) {
		c.locale = new(cmd.String(flagLocale))
	}
	if cmd.IsSet(flagTimezone) {
		c.zone = new(strings.TrimSpace(cmd.String(flagTimezone)))
	}
	return c
}

// askAccount asks for the account of u, and returns what changed.
func (o *opened) askAccount(ctx context.Context, env tui.Env, u user) (accountChanges, error) {
	loc := o.st.Locale
	yes, no := strconv.FormatBool(true), strconv.FormatBool(false)
	active, admin := strconv.FormatBool(u.Active), strconv.FormatBool(u.InstanceAdmin)
	locale, zone := u.Locale, deref(u.TimeZone)
	fields := []tui.FormField{
		{Title: loc.Get("Language"), Value: &locale, Options: languages()},
		{Title: loc.Get("Time zone, such as Europe/Paris (optional)"), Value: &zone},
	}
	mine, err := o.mine(ctx, u)
	if err != nil {
		return accountChanges{}, err
	}
	if !mine {
		fields = append([]tui.FormField{
			{Title: loc.Get("Account"), Value: &active, Options: []tui.Option[string]{
				{Label: loc.Get("active"), Value: yes},
				{Label: loc.Get("disabled: they can't sign in"), Value: no},
			}},
			{Title: loc.Get("Role"), Value: &admin, Options: []tui.Option[string]{
				{Label: loc.Get("user"), Value: no},
				{Label: loc.Get("instance admin"), Value: yes},
			}},
		}, fields...)
	}
	if err = tui.Form(ctx, env, fields); err != nil {
		return accountChanges{}, err //nolint:wrapcheck // An aborted form, as is.
	}
	var c accountChanges
	if is := active == yes; is != u.Active {
		c.active = &is
	}
	if is := admin == yes; is != u.InstanceAdmin {
		c.admin = &is
	}
	if locale != u.Locale {
		c.locale = &locale
	}
	if zone = strings.TrimSpace(zone); zone != deref(u.TimeZone) {
		c.zone = &zone
	}
	return c, nil
}

// languages are the choices of a language in a form.
func languages() []tui.Option[string] {
	var options []tui.Option[string]
	for _, code := range i18n.Supported() {
		options = append(options, tui.Option[string]{Label: code, Value: code})
	}
	return options
}

// mine tells whether u is the user of the session.
func (o *opened) mine(ctx context.Context, u user) (bool, error) {
	me, err := o.me(ctx)
	if err != nil {
		return false, err
	}
	return me.ID == u.Id, nil
}

// updateUser makes the changes c to u, once confirm agreed to those of
// what they may do. The server refuses that administrators lock
// themselves out: this says so before it asks anything.
func (o *opened) updateUser(
	ctx context.Context, u user, c accountChanges, confirm func(question string) error,
) (*user, error) {
	loc, email := o.st.Locale, string(u.Email)
	disables := c.active != nil && !*c.active && u.Active
	revokes := c.admin != nil && !*c.admin && u.InstanceAdmin
	if disables || revokes {
		mine, err := o.mine(ctx, u)
		if err != nil {
			return nil, err
		}
		if mine {
			return nil, exitcode.New(exitcode.Forbidden, loc.Errorf(
				"this is my own account: another administrator disables it, or takes back its role",
			))
		}
	}
	var questions []string
	if disables {
		questions = append(questions, loc.Get("Disable %s? Their sessions end, and they can't sign in.", email))
	}
	if revokes {
		questions = append(questions, loc.Get("Take back the role of instance admin of %s?", email))
	}
	if c.admin != nil && *c.admin && !u.InstanceAdmin {
		questions = append(questions, o.instanceAdminQuestion(email))
	}
	for _, question := range questions {
		if err := confirm(question); err != nil {
			return nil, err
		}
	}
	body, err := json.Marshal(c.fields())
	if err != nil {
		return nil, loc.Errorf("can't write the request: %v", err)
	}
	res, err := o.c.UsersUserIdPatchWithBodyWithResponse(ctx, u.Id, contentJSON, bytes.NewReader(body))
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}

// userChange makes a change to a user, and says what it did.
type userChange func(o *opened, ctx context.Context, p person) (any, string, error)

// eachUser sets the action and the completion of a command that takes
// users: it finds them all, asks the question about them, then makes the
// change to each.
func eachUser(
	st *app.State, cmd *cli.Command, question func(o *opened, names string) string, do userChange,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<user>...")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd, userField(st))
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
		people, names := make([]person, len(args)), make([]string, len(args))
		for i, ref := range args {
			a, errUser := o.account(ctx, ref)
			if errUser != nil {
				return errUser
			}
			if errUser = o.notBot(userOf(*a)); errUser != nil {
				return errUser
			}
			people[i], names[i] = person{a.Id, string(a.Email)}, string(a.Email)
		}
		if err = st.Confirm(ctx, question(o, strings.Join(names, ", "))); err != nil {
			return err
		}
		return app.Each(ctx, st, people, func(ctx context.Context, p person) (any, string, error) {
			return do(o, ctx, p)
		})
	}
	return complete.Set(cmd, complete.Spec{Rest: completeUsers(st)})
}

func userSignOutCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return eachUser(st, &cli.Command{
		Name:  "sign-out",
		Usage: loc.Get("End the sessions of users, in every workspace"),
		Description: loc.Get(
			"On all their devices, which are told why; a mail tells them too. They can sign in again: --disabled of bp adm u update prevents it. My own current session stays.",
		),
	}, (*opened).signOutQuestion, (*opened).signOut)
}

func (o *opened) signOutQuestion(names string) string {
	return o.st.Locale.Get("Sign %s out of every workspace, on all their devices?", names)
}

// signedOut is a user signed out, for the JSON modes.
type signedOut struct {
	User  person `json:"user"`
	Ended int64  `json:"ended"`
}

func (o *opened) signOut(ctx context.Context, p person) (any, string, error) {
	res, err := o.c.UsersUserIdSessionsDeleteWithResponse(ctx, p.ID)
	if err != nil {
		return nil, "", o.failed(err)
	}
	n := res.JSON200.Ended
	return signedOut{p, n}, o.st.Locale.GetN(
		"%s signed out: %d session ended", "%s signed out: %d sessions ended", int(n), p.Email, n,
	), nil
}

func userResetMFACommand(st *app.State) *cli.Command {
	loc := st.Locale
	return eachUser(st, &cli.Command{
		Name:  "reset-mfa",
		Usage: loc.Get("Remove the second factors of users who lost them"),
		Description: loc.Get(
			"With their recovery codes and their trusted browsers: they sign in with their password alone, then add a second factor again. Be sure it is them who ask. It is written to the admin log.",
		),
	}, (*opened).resetMFAQuestion, (*opened).resetMFA)
}

func (o *opened) resetMFAQuestion(names string) string {
	return o.st.Locale.Get(
		"Remove the second factors of %s? Their password alone will sign them in: be sure it is them who ask.", names,
	)
}

func (o *opened) resetMFA(ctx context.Context, p person) (any, string, error) {
	if _, err := o.c.UsersUserIdMfaDeleteWithResponse(ctx, p.ID); err != nil {
		return nil, "", o.failed(err)
	}
	return p, o.st.Locale.Get("%s has no second factor anymore", p.Email), nil
}
