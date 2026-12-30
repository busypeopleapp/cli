package admin

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagCategory = "category"
	flagChanged  = "changed"
	flagDefault  = "default"
	flagReveal   = "reveal"
	flagStdin    = "stdin"
)

type setting = api.SettingsSettingOutput

func settingsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "settings",
		Usage: loc.Get("The settings of the instance: read and change them"),
		Description: loc.Get(
			"They are those of the whole instance: the admins of a workspace change its own with bp workspace settings.",
		),
		Commands: []*cli.Command{settingListCommand(st), settingGetCommand(st), settingSetCommand(st)},
	}
}

func settingListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdList,
		Aliases:   []string{aliasList},
		Usage:     loc.Get("List the settings by key, with their values"),
		ArgsUsage: loc.Get("[search]"),
		Description: loc.Get(
			"The search is looked for in the keys, the titles and the descriptions. The secret values are hidden. In the interactive mode, Enter changes the setting selected, and d gives it back its default.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name: flagCategory, Usage: loc.Get("only those of this `category`, the start of their keys"),
			},
			&cli.BoolFlag{Name: flagChanged, Usage: loc.Get("only those that don't have their default value")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			query := api.SettingsGetParams{}
			if search := strings.Join(cmd.Args().Slice(), " "); search != "" {
				query.Search = &search
			}
			if category := cmd.String(flagCategory); category != "" {
				query.Categories = &[]string{category}
			}
			if cmd.Bool(flagChanged) {
				query.OnlyModified = new(true)
			}
			list := func(ctx context.Context) ([]setting, error) { return o.settings(ctx, query) }
			found, err := list(ctx)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return o.settingsView(ctx, env, found, list)
			}
			w := st.Printer.List(settingColumns(st)...).Empty(loc.Get("No setting."))
			for _, s := range found {
				if err = w.Add(s, settingRow(st, s)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagCategory: completeCategories(st)}})
}

// settings reads all the settings query asks for, by key.
func (o *opened) settings(ctx context.Context, query api.SettingsGetParams) ([]setting, error) {
	found, err := collect(ctx, everything(), func(ctx context.Context, rng string) (paging.Page[setting], error) {
		p := query
		p.Range = &rng
		res, err := o.c.SettingsGetWithResponse(ctx, &p)
		if err != nil {
			return paging.Page[setting]{}, o.failed(err)
		}
		answer, err := paging.Raw(res.JSON200, res.Body)
		if err != nil {
			return paging.Page[setting]{}, o.st.Locale.Errorf("unreadable answer: %v", err)
		}
		return paging.Page[setting]{
			Items: answer.List, ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
	if deref(query.OnlyModified) {
		// The server also gives those changed, then given back their default.
		found = slices.DeleteFunc(found, func(s setting) bool { return !deref(s.Sensitive) && s.Value == s.Default })
	}
	slices.SortFunc(found, func(a, b setting) int { return cmp.Compare(a.Key, b.Key) })
	return found, err
}

func settingColumns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("KEY"), loc.Get("VALUE"), loc.Get("DEFAULT"), loc.Get("WHAT")}
}

func settingRow(st *app.State, s setting) []string {
	return []string{s.Key, currentValue(st, s), shownValue(s, s.Default), s.Title}
}

func settingGetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "get",
		Usage:     loc.Get("Show a setting: its value, what it does and what it takes"),
		ArgsUsage: loc.Get("<setting>"),
		Description: loc.Get(
			"In a script, prints the value alone. A secret one is hidden: --reveal shows it.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{Name: flagReveal, Usage: loc.Get("shows a secret value")}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, settingField(st))
			if err != nil {
				return err
			}
			if len(args) != 1 || args[0] == "" {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			reveal := cmd.Bool(flagReveal)
			s, err := o.setting(ctx, args[0], reveal)
			if err != nil {
				return err
			}
			if st.Printer.Mode() != output.Plain {
				return st.Printer.Object(s, settingFields(st, *s, reveal))
			}
			if deref(s.Sensitive) && !reveal {
				return app.UsageError{Err: loc.Errorf("%s is secret: give --reveal to print it", s.Key)}
			}
			return st.Printer.Value(s, shownValue(*s, s.Value))
		},
	}, complete.Spec{Args: []complete.Func{completeSettings(st)}})
}

func settingField(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("Setting"), Required: true, Complete: completeSettings(st)}
}

// setting is the setting key names. reveal reads a secret value, in the
// clear.
func (o *opened) setting(ctx context.Context, key string, reveal bool) (*setting, error) {
	params := &api.SettingsKeyGetParams{}
	if reveal {
		params.Sensitive = &reveal
	}
	res, err := o.c.SettingsKeyGetWithResponse(ctx, key, params)
	if err != nil {
		var failed *api.APIError
		// A key without a category is a bad request.
		if errors.As(err, &failed) &&
			(failed.Status == http.StatusNotFound || failed.Status == http.StatusBadRequest) {
			return nil, exitcode.New(exitcode.NotFound,
				o.st.Locale.Errorf("no setting %s in %s: see bp adm settings ls", key, o.ws.Host))
		}
		return nil, o.failed(err)
	}
	s := res.JSON200
	if reveal && deref(s.Sensitive) {
		value, errDecode := base64.RawURLEncoding.DecodeString(strings.TrimRight(s.Value, "="))
		if errDecode != nil {
			return nil, o.st.Locale.Errorf("unreadable answer: %v", errDecode)
		}
		s.Value = string(value)
	}
	return s, nil
}

func settingFields(st *app.State, s setting, reveal bool) []output.Field {
	loc := st.Locale
	value := currentValue(st, s)
	if reveal {
		value = shownValue(s, s.Value)
	}
	fields := []output.Field{
		{Label: loc.Get("Setting"), Value: s.Key},
		{Label: loc.Get("What"), Value: s.Title},
		{Label: loc.Get("Value"), Value: value},
		{Label: loc.Get("Default"), Value: shownValue(s, s.Default)},
	}
	add := func(label, value string) {
		if value != "" {
			fields = append(fields, output.Field{Label: label, Value: value})
		}
	}
	add(loc.Get("Takes"), takes(st, s))
	add(loc.Get("Description"), deref(s.Description))
	add(loc.Get("Warning"), deref(s.Warning))
	if deref(s.Public) {
		add(loc.Get("Public"), loc.Get("anyone can read it, signed in or not"))
	}
	if s.LastEdited != nil {
		add(loc.Get("Changed"), conversation.Moment(loc, *s.LastEdited))
	}
	return fields
}

func settingSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "set",
		Usage:     loc.Get("Change a setting, or give it back its default"),
		ArgsUsage: loc.Get("<setting> [value]"),
		Description: loc.Get(
			"on and off are the values of a switch, and a time is written 45s, 1h30m or 7d; bp adm settings get shows what a setting takes. A secret value is asked for, or read with --stdin, never given as an argument. A setting with a warning asks first (--yes in scripts).",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagDefault, Usage: loc.Get("gives it back its default value")},
			&cli.BoolFlag{Name: flagStdin, Usage: loc.Get("reads the value from the standard input")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, settingField(st))
			if err != nil {
				return err
			}
			given := cmd.Bool(flagDefault) || cmd.Bool(flagStdin)
			if len(args) == 0 || len(args) > 2 || args[0] == "" || (given && len(args) == 2) ||
				(cmd.Bool(flagDefault) && cmd.Bool(flagStdin)) {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			s, err := o.setting(ctx, args[0], false)
			if err != nil {
				return err
			}
			value, err := o.settingValue(ctx, cmd, *s, args[1:])
			if err != nil {
				return err
			}
			now, err := o.setSetting(ctx, *s, value, func(question string) error { return st.Confirm(ctx, question) })
			if err != nil {
				return err
			}
			return st.Printer.Message(now, settingSaid(st, *now))
		},
	}, complete.Spec{Args: []complete.Func{completeSettings(st), completeValues(st)}})
}

// settingValue is the value a user gives s, as the server takes it: its
// default, that of stdin, the argument, or asked for.
func (o *opened) settingValue(ctx context.Context, cmd *cli.Command, s setting, args []string) (string, error) {
	st, loc := o.st, o.st.Locale
	secret := deref(s.Sensitive)
	switch {
	case cmd.Bool(flagDefault):
		return s.Default, nil
	case cmd.Bool(flagStdin):
		text, err := st.Secret(ctx, true, "")
		if err != nil {
			return "", err //nolint:wrapcheck // It says what failed.
		}
		return readValue(st, s, text)
	case len(args) == 1 && secret:
		return "", app.UsageError{Err: loc.Errorf(
			"%s is secret: an argument stays in the history of the shell. Give it with --stdin", s.Key,
		)}
	case len(args) == 1:
		return readValue(st, s, args[0])
	}
	env, ok := st.Printer.Views()
	switch {
	case !ok && secret:
		return "", st.NeedStdin() //nolint:wrapcheck // A usage error, as is.
	case !ok:
		return "", wrongArgs(st, cmd)
	}
	return o.askSetting(ctx, env, s)
}

// askSetting asks for the value of s, starting from the one it has, never
// shown when it is secret.
func (o *opened) askSetting(ctx context.Context, env tui.Env, s setting) (string, error) {
	st := o.st
	secret, long := deref(s.Sensitive), deref(s.Multiline)
	if secret && !long {
		answer, err := tui.Password(ctx, env, s.Title)
		if err != nil {
			return "", err //nolint:wrapcheck // An aborted form, as is.
		}
		return readValue(st, s, answer)
	}
	answer := ""
	if !secret {
		answer = shownValue(s, s.Value)
	}
	options := settingOptions(s)
	about := []string{deref(s.Description)}
	if len(options) == 0 {
		about = append(about, takes(st, s))
	}
	if err := tui.Form(ctx, env, []tui.FormField{{
		Title: s.Title, Description: strings.TrimSpace(strings.Join(about, "\n")),
		Value: &answer, Options: options, Long: long,
		Check: func(text string) error {
			_, err := readValue(st, s, text)
			return err
		},
	}}); err != nil {
		return "", err //nolint:wrapcheck // An aborted form, as is.
	}
	return readValue(st, s, answer)
}

// setSetting gives s a value, once confirm agreed to its warning.
func (o *opened) setSetting(
	ctx context.Context, s setting, value string, confirm func(question string) error,
) (*setting, error) {
	loc := o.st.Locale
	if warning := deref(s.Warning); warning != "" {
		if err := confirm(loc.Get("%s\nChange %s?", warning, s.Key)); err != nil {
			return nil, err
		}
	}
	res, err := o.c.SettingsKeyPatchWithResponse(ctx, s.Key, api.SettingsInputPatchKey{Value: value})
	if err != nil {
		var failed *api.APIError
		if errors.As(err, &failed) && failed.Type == "MfaNotSetUp" {
			return nil, loc.Errorf(
				"you have no second factor, and could no longer administer the instance: add one first with bp me mfa",
			)
		}
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}

// settingSaid says the value a setting has once changed.
func settingSaid(st *app.State, s setting) string {
	if deref(s.Sensitive) {
		return st.Locale.Get("%s changed", s.Key)
	}
	return st.Locale.Get("%s is now %s", s.Key, cmp.Or(shownValue(s, s.Value), `""`))
}

// settingsView opens the interactive list of settings, read again with
// list: Enter changes one, d gives it back its default.
func (o *opened) settingsView(
	ctx context.Context, env tui.Env, found []setting, list func(ctx context.Context) ([]setting, error),
) error {
	loc := o.st.Locale
	change := func(ctx context.Context, env tui.Env, s setting, value string) (string, error) {
		now, err := o.setSetting(
			ctx,
			s,
			value,
			func(question string) error { return o.st.ConfirmIn(ctx, env, question) },
		)
		if err != nil {
			return "", err
		}
		return settingSaid(o.st, *now), nil
	}
	return tui.Records[setting]{ //nolint:wrapcheck // The view's own error.
		Title: loc.Get("Settings"), Columns: settingColumns(o.st), List: list,
		Row: func(s setting) []string { return settingRow(o.st, s) },
		Actions: []tui.RecordAction[setting]{
			{
				Key: "enter", Help: loc.Get("change"),
				Run: func(ctx context.Context, env tui.Env, s setting) (string, error) {
					value, err := o.askSetting(ctx, env, s)
					if err != nil {
						return "", err
					}
					if value == s.Value {
						return "", tui.ErrAborted
					}
					return change(ctx, env, s, value)
				},
			},
			{
				Key: "d", Help: loc.Get("default value"),
				Run: func(ctx context.Context, env tui.Env, s setting) (string, error) {
					if err := o.st.ConfirmIn(ctx, env, loc.Get("Give %s back its default value?", s.Key)); err != nil {
						return "", err //nolint:wrapcheck // An aborted form, as is.
					}
					return change(ctx, env, s, s.Default)
				},
				Enabled: func(s setting) bool { return s.Value != s.Default },
			},
		},
	}.Show(ctx, env, found)
}

// completeSettings completes the keys of the settings, with their titles.
func completeSettings(st *app.State) complete.Func {
	return cached(st, func(*cli.Command) string { return "admin settings" },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			list, err := o.settings(ctx, api.SettingsGetParams{})
			values := make([]complete.Value, len(list))
			for i, s := range list {
				values[i] = complete.Value{Value: s.Key, Description: s.Title}
			}
			return values, err
		})
}

func completeCategories(st *app.State) complete.Func {
	return cached(st, func(*cli.Command) string { return "admin settings categories" },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			res, err := o.c.SettingsCategoriesGetWithResponse(ctx)
			if err != nil {
				return nil, o.failed(err)
			}
			values := make([]complete.Value, len(res.JSON200.List))
			for i, c := range res.JSON200.List {
				values[i] = complete.Value{Value: c.Key, Description: c.Title}
			}
			return values, nil
		})
}

// completeValues completes the value of the setting given first: those it
// takes, else the one it has and its default.
func completeValues(st *app.State) complete.Func {
	loc := st.Locale
	return cached(st, func(cmd *cli.Command) string { return "admin setting " + cmd.Args().First() },
		func(ctx context.Context, o *opened, cmd *cli.Command) ([]complete.Value, error) {
			s, err := o.setting(ctx, cmd.Args().First(), false)
			if err != nil || deref(s.Sensitive) {
				return nil, err
			}
			if options := settingOptions(*s); len(options) > 0 {
				values := make([]complete.Value, len(options))
				for i, option := range options {
					values[i] = complete.Value{Value: option.Value}
					if option.Label != option.Value {
						values[i].Description = option.Label
					}
				}
				return values, nil
			}
			var values []complete.Value
			if now := shownValue(*s, s.Value); now != "" {
				values = append(values, complete.Value{Value: now, Description: loc.Get("the value now")})
			}
			if def := shownValue(*s, s.Default); def != "" && s.Default != s.Value {
				values = append(values, complete.Value{Value: def, Description: loc.Get("the default value")})
			}
			return values, nil
		})
}
