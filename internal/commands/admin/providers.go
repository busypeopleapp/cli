package admin

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/tui"
)

const (
	providerApple = "apple"
	flagClientID  = "client-id"

	credentialID     = "client_id"
	credentialSecret = "client_secret"
	credentialTeam   = "team_id"
	credentialKeyID  = "key_id"
	credentialKey    = "private_key"
)

type provider = api.SigninProviderOutput

// credential is a setting the instance needs to use a provider.
type credential struct {
	key, flag, title string
	// secret is never a flag: it is asked for, or read on stdin.
	secret bool
}

// credentials are what the provider id needs.
func credentials(st *app.State, id string) []credential {
	loc := st.Locale
	if id != providerApple {
		return []credential{
			{key: credentialID, flag: flagClientID, title: loc.Get("Client ID")},
			{key: credentialSecret, title: loc.Get("Client secret"), secret: true},
		}
	}
	return []credential{
		{key: credentialID, flag: flagClientID, title: loc.Get("Services ID")},
		{key: credentialTeam, flag: "team-id", title: loc.Get("Team ID")},
		{key: credentialKeyID, flag: "key-id", title: loc.Get("Key ID")},
		{key: credentialKey, title: loc.Get("Private key (.p8 file)"), secret: true},
	}
}

// credentialSetting is the key of the instance setting of a credential,
// and methodSetting that of the switch of a provider.
func credentialSetting(id, key string) string { return strings.Join([]string{"auth", id, key}, ".") }

func methodSetting(id string) string { return "auth.methods." + id }

func providersCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "providers",
		Usage: loc.Get("The social sign-in of the instance: Google, Apple, Microsoft, LinkedIn, GitHub"),
		Description: loc.Get(
			"The members sign in with the providers that are on, in the workspaces that allow them. Each needs credentials, from its developer console, where its redirect URL has to be registered. The identity providers of a workspace are in bp workspace idp.",
		),
		Commands: []*cli.Command{
			providerListCommand(st), providerSetCommand(st),
			providerSwitchCommand(st, &cli.Command{
				Name: switchOn, Usage: loc.Get("Offer a provider, once it has its credentials"),
			}, true),
			providerSwitchCommand(st, &cli.Command{
				Name: switchOff, Usage: loc.Get("Stop offering a provider"),
				Description: loc.Get("Its credentials are kept."),
			}, false),
		},
	}
}

func providerListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    cmdList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List the providers: whether they are on, their credentials, the redirect URL to register"),
		Description: loc.Get(
			"In the interactive mode, a view: Enter shows a provider, c gives its credentials, o turns it on or off.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			found, err := o.providers(ctx)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return o.providersView(ctx, env, found)
			}
			w := st.Printer.List(providerColumns(st)...).Empty(loc.Get("No provider."))
			for _, p := range found {
				if err = w.Add(p, providerRow(st, p)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func (o *opened) providers(ctx context.Context) ([]provider, error) {
	res, err := o.c.AuthProvidersGetWithResponse(ctx)
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200.List, nil
}

// provider is the one ref names: its id or its name.
func (o *opened) provider(ctx context.Context, ref string) (*provider, error) {
	all, err := o.providers(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(all))
	for i, p := range all {
		if strings.EqualFold(p.Provider, ref) || strings.EqualFold(p.Name, ref) {
			return &all[i], nil
		}
		ids[i] = p.Provider
	}
	return nil, exitcode.New(exitcode.NotFound,
		o.st.Locale.Errorf("no provider %s: there are %s", ref, strings.Join(ids, ", ")))
}

func providerColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("PROVIDER"), loc.Get("STATE"), loc.Get("CREDENTIALS"), loc.Get("REDIRECT URL")}
}

func providerRow(st *app.State, p provider) []string {
	loc := st.Locale
	state, given := loc.Get("off"), loc.Get("none")
	if p.Enabled {
		state = loc.Get("on")
	}
	if p.Configured {
		given = loc.Get("set")
	}
	return []string{p.Provider, state, given, p.CallbackUrl}
}

// openProvider opens the session, and finds the provider of the only
// argument.
func openProvider(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *provider, error) {
	args, err := st.Args(ctx, cmd,
		app.Field{Title: st.Locale.Get("Provider"), Required: true, Complete: completeProviders(st)})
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
	p, err := o.provider(ctx, args[0])
	return o, p, err
}

// providerSwitchCommand sets the action of cmd, which turns a provider on
// or off.
func providerSwitchCommand(st *app.State, cmd *cli.Command, on bool) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<provider>")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		o, p, err := openProvider(ctx, st, cmd)
		if err != nil {
			return err
		}
		said, err := o.switchProvider(ctx, p, on, func(question string) error { return st.Confirm(ctx, question) })
		if err != nil {
			return err
		}
		return st.Printer.Message(p, said)
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{completeProviders(st)}})
}

// switchProvider turns p on or off, off once confirm agreed.
func (o *opened) switchProvider(
	ctx context.Context, p *provider, on bool, confirm func(question string) error,
) (string, error) {
	loc := o.st.Locale
	if on && !p.Configured {
		return "", exitcode.New(exitcode.Conflict, loc.Errorf(
			"%s has no credentials yet: give them with bp adm providers set %s", p.Name, p.Provider,
		))
	}
	if !on && p.Enabled {
		if err := confirm(loc.Get(
			"Stop offering %s? The members who only sign in with it need another way, such as a new password.", p.Name,
		)); err != nil {
			return "", err
		}
	}
	if p.Enabled != on {
		s, err := o.setting(ctx, methodSetting(p.Provider), false)
		if err != nil {
			return "", err
		}
		if _, err = o.setSetting(ctx, *s, strconv.FormatBool(on), confirm); err != nil {
			return "", err
		}
	}
	p.Enabled = on
	if on {
		return loc.Get("%s is on: the members can sign in with it, in the workspaces that allow it", p.Name), nil
	}
	return loc.Get("%s is off", p.Name), nil
}

func providerSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "set",
		Usage:     loc.Get("Give the credentials of a provider"),
		ArgsUsage: loc.Get("<provider>"),
		Description: loc.Get(
			"Only what is given changes. The secret is asked for, or read with --stdin, never given as an argument: the client secret, or the .p8 file for Apple (--stdin < key.p8). Without a flag in the interactive mode, a form.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagClientID, Usage: loc.Get("the client `id` (for Apple, the Services ID)")},
			&cli.StringFlag{Name: "team-id", Usage: loc.Get("apple: the `id` of the team")},
			&cli.StringFlag{Name: "key-id", Usage: loc.Get("apple: the `id` of the key")},
			&cli.BoolFlag{
				Name:  flagStdin,
				Usage: loc.Get("reads the client secret, or Apple's private key, from the standard input"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			env, views := st.Printer.Views()
			given := slices.ContainsFunc(cmd.Flags, func(f cli.Flag) bool { return cmd.IsSet(f.Names()[0]) })
			if !given && !views {
				return app.UsageError{Err: loc.Errorf("nothing to change: give a flag")}
			}
			o, p, err := openProvider(ctx, st, cmd)
			if err != nil {
				return err
			}
			var values map[string]string
			if given {
				values, err = o.givenCredentials(ctx, cmd, *p)
			} else {
				values, err = o.askCredentials(ctx, env, *p)
			}
			if err != nil {
				return err
			}
			p, said, err := o.setCredentials(
				ctx,
				*p,
				values,
				func(question string) error { return st.Confirm(ctx, question) },
			)
			if err != nil {
				return err
			}
			return st.Printer.Message(p, said)
		},
	}, complete.Spec{Args: []complete.Func{completeProviders(st)}})
}

// givenCredentials are the credentials the flags give, by key.
func (o *opened) givenCredentials(ctx context.Context, cmd *cli.Command, p provider) (map[string]string, error) {
	loc := o.st.Locale
	values := map[string]string{}
	taken := map[string]bool{flagStdin: true}
	for _, c := range credentials(o.st, p.Provider) {
		taken[c.flag] = true
		if c.secret {
			if !cmd.Bool(flagStdin) {
				continue
			}
			secret, err := o.st.Secret(ctx, true, "")
			if err != nil {
				return nil, err //nolint:wrapcheck // It says what failed.
			}
			if strings.TrimSpace(secret) == "" {
				return nil, o.st.NeedStdin() //nolint:wrapcheck // A usage error, as is.
			}
			values[c.key] = secret
		} else if cmd.IsSet(c.flag) {
			values[c.key] = strings.TrimSpace(cmd.String(c.flag))
		}
	}
	for _, f := range cmd.Flags {
		if name := f.Names()[0]; cmd.IsSet(name) && !taken[name] {
			return nil, app.UsageError{Err: loc.Errorf("%s takes no --%s", p.Name, name)}
		}
	}
	return values, nil
}

// askCredentials asks for the credentials of p, starting from those it
// has; an empty secret keeps the one it has.
func (o *opened) askCredentials(ctx context.Context, env tui.Env, p provider) (map[string]string, error) {
	loc := o.st.Locale
	all := credentials(o.st, p.Provider)
	was, answers := make([]string, len(all)), make([]string, len(all))
	var form []tui.FormField
	for i, c := range all {
		if c.secret {
			continue
		}
		s, err := o.setting(ctx, credentialSetting(p.Provider, c.key), false)
		if err != nil {
			return nil, err
		}
		was[i], answers[i] = s.Value, s.Value
		form = append(form, tui.FormField{Title: c.title, Value: &answers[i], Required: true})
	}
	form[0].Description = loc.Get("Redirect URL to register at the provider: %s", p.CallbackUrl)
	secret := len(all) - 1
	title := all[secret].title
	if p.Configured {
		title = loc.Get("%s (empty to keep it)", title)
	}
	path := ""
	if all[secret].key == credentialKey {
		form = append(form, tui.FormField{Title: title, Value: &path, Path: true, Required: !p.Configured})
	}
	if err := tui.Form(ctx, env, form); err != nil {
		return nil, err //nolint:wrapcheck // An aborted form, as is.
	}
	var err error
	switch {
	case path != "":
		answers[secret], err = o.st.ReadText(path)
	case all[secret].key != credentialKey:
		answers[secret], err = tui.Password(ctx, env, title)
	}
	if err != nil {
		return nil, err //nolint:wrapcheck // It says what failed, or an aborted form.
	}
	values := map[string]string{}
	for i, c := range all {
		if answer := strings.TrimSpace(answers[i]); answer != was[i] {
			values[c.key] = answer
		}
	}
	return values, nil
}

// setCredentials gives p credentials, by key, and returns it as it is
// then.
func (o *opened) setCredentials(
	ctx context.Context, p provider, values map[string]string, confirm func(question string) error,
) (*provider, string, error) {
	loc := o.st.Locale
	if len(values) == 0 {
		return &p, loc.Get("nothing changed"), nil
	}
	var done []string
	for _, key := range slices.Sorted(maps.Keys(values)) {
		s, err := o.setting(ctx, credentialSetting(p.Provider, key), false)
		if err == nil {
			_, err = o.setSetting(ctx, *s, values[key], confirm)
		}
		if err != nil {
			if len(done) > 0 {
				err = errors.Join(err, loc.Errorf("already changed: %s", strings.Join(done, ", ")))
			}
			return nil, "", err
		}
		done = append(done, credentialSetting(p.Provider, key))
	}
	now, err := o.provider(ctx, p.Provider)
	if err != nil {
		return nil, "", err
	}
	said := loc.Get(
		"the credentials of %s are saved. Its redirect URL, to register there: %s",
		now.Name,
		now.CallbackUrl,
	)
	switch {
	case !now.Configured:
		said = strings.Join(
			[]string{said, loc.Get("Some are still missing: see bp adm settings ls %s", now.Provider)},
			"\n",
		)
	case !now.Enabled:
		said = strings.Join([]string{said, loc.Get("Offer it with bp adm providers on %s", now.Provider)}, "\n")
	}
	return now, said, nil
}

func (o *opened) providersView(ctx context.Context, env tui.Env, found []provider) error {
	loc := o.st.Locale
	return tui.Records[provider]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Sign-in providers"), Columns: providerColumns(o.st), List: o.providers,
		Row: func(p provider) []string { return providerRow(o.st, p) },
		Open: func(p provider) tea.Cmd {
			return o.st.Printer.OpenMarkdown(ctx, env, p.Name, func(context.Context) (string, error) {
				row := providerRow(o.st, p)
				return output.FieldsMarkdown([]output.Field{
					{Label: loc.Get("Provider"), Value: p.Name}, {Label: loc.Get("State"), Value: row[1]},
					{Label: loc.Get("Credentials"), Value: row[2]},
					{Label: loc.Get("Redirect URL to register"), Value: p.CallbackUrl},
				}), nil
			}, nil, nil)
		},
		Actions: []tui.RecordAction[provider]{
			{
				Key: "c", Help: loc.Get("credentials"),
				Run: func(ctx context.Context, env tui.Env, p provider) (string, error) {
					values, err := o.askCredentials(ctx, env, p)
					if err != nil {
						return "", err
					}
					if len(values) == 0 {
						return "", tui.ErrAborted
					}
					now, _, err := o.setCredentials(ctx, p, values,
						func(question string) error { return o.st.ConfirmIn(ctx, env, question) })
					if err != nil {
						return "", err
					}
					return loc.Get("the credentials of %s are saved", now.Name), nil
				},
			},
			{
				Key: "o", Help: loc.Get("turn on or off"),
				Run: func(ctx context.Context, env tui.Env, p provider) (string, error) {
					return o.switchProvider(ctx, &p, !p.Enabled,
						func(question string) error { return o.st.ConfirmIn(ctx, env, question) })
				},
			},
		},
	}.Show(ctx, env, found)
}

func completeProviders(st *app.State) complete.Func {
	return cached(st, func(*cli.Command) string { return "admin providers" },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			all, err := o.providers(ctx)
			values := make([]complete.Value, len(all))
			for i, p := range all {
				values[i] = complete.Value{Value: p.Provider, Description: p.Name}
			}
			return values, err
		})
}
