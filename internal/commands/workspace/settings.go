package workspace

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagCategory = "category"
	flagChanged  = "changed"
	flagDefault  = "default"

	kindBool   = "bool"
	kindInt    = "int"
	kindString = "string"

	// The values of a switch.
	isOn  = "true"
	isOff = "false"

	settingDomains  = "auth.allowed_email_domains"
	settingTimeZone = "workspace.time_zone"
)

func settingsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "settings",
		Usage: loc.Get("Read and change the settings of the workspace"),
		Commands: []*cli.Command{
			settingsListCommand(st), settingsGetCommand(st), settingsSetCommand(st),
		},
	}
}

func settingsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{aliasList},
		Usage:   loc.Get("List the settings, with their values"),
		Description: loc.Get(
			"In the interactive mode, Enter changes the setting selected, and d gives it back its default.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  flagCategory,
				Usage: loc.Get("only those of this `category`, the start of their keys"),
			},
			&cli.BoolFlag{Name: flagChanged, Usage: loc.Get("only those the workspace changed")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list := func(ctx context.Context) ([]api.WorkspacesWorkspaceSettingOutput, error) {
				all, errList := o.settings(ctx)
				if errList != nil {
					return nil, errList
				}
				kept := slices.DeleteFunc(all.List, func(s api.WorkspacesWorkspaceSettingOutput) bool {
					category := cmd.String(flagCategory)
					return category != "" && category != s.Category || cmd.Bool(flagChanged) && !s.Customized
				})
				slices.SortFunc(kept, func(a, b api.WorkspacesWorkspaceSettingOutput) int {
					return cmp.Compare(a.Key, b.Key)
				})
				return kept, nil
			}
			found, err := list(ctx)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return o.settingsView(ctx, env, found, list)
			}
			w := st.Printer.List(settingColumns(st)...).Empty(loc.Get("No setting."))
			for _, s := range found {
				if err = w.Add(s, settingRow(s)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagCategory: completeCategories(st)}})
}

func settingsGetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        verbGet,
		Usage:       loc.Get("Show a setting: its value, what it does and what it takes"),
		ArgsUsage:   loc.Get("<setting>"),
		Description: loc.Get("In a script, prints the value alone."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Setting"), Required: true, Complete: completeSettings(st)})
			if err != nil {
				return err
			}
			if err = exactly(st, cmd, args, 1); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			s, err := o.setting(ctx, args[0])
			if err != nil {
				return err
			}
			if st.Printer.Mode() == output.Plain {
				return st.Printer.Value(s, shown(*s, s.Value))
			}
			return st.Printer.Object(s, o.settingFields(ctx, *s))
		},
	}, complete.Spec{Args: []complete.Func{completeSettings(st)}})
}

func settingsSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbSet,
		Usage:     loc.Get("Change a setting, or give it back its default"),
		ArgsUsage: loc.Get("<setting> [value]"),
		Description: loc.Get(
			"For the admins of the workspace. on and off are the values of a switch; bp wsp settings get shows what another one takes.",
		),
		Flags:  []cli.Flag{&cli.BoolFlag{Name: flagDefault, Usage: loc.Get("gives it back its default value")}},
		Action: func(ctx context.Context, cmd *cli.Command) error { return setSetting(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{completeSettings(st), completeValues(st)}})
}

// setSetting changes a setting, once confirmed when it shuts members out.
func setSetting(ctx context.Context, st *app.State, cmd *cli.Command) error {
	args, err := settingArgs(ctx, st, cmd)
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	s, err := o.setting(ctx, args[0])
	if err != nil {
		return err
	}
	var value *string
	if !cmd.Bool(flagDefault) {
		if value, err = settingValue(st, *s, args[1]); err != nil {
			return err
		}
	}
	question, err := o.settingQuestion(ctx, *s, cmp.Or(value, &s.Default))
	if err != nil {
		return err
	}
	if question != "" {
		if err = st.Confirm(ctx, question); err != nil {
			return err
		}
	}
	all, err := o.setSettings(ctx, map[string]*string{s.Key: value}, false)
	if err != nil {
		return err
	}
	now := find(all.List, s.Key)
	if now == nil {
		now = s
	}
	return st.Printer.Message(now, nowIs(st, *now))
}

// settingArgs are the key of a setting and its value, without value with
// --default.
func settingArgs(ctx context.Context, st *app.State, cmd *cli.Command) ([]string, error) {
	loc := st.Locale
	args, err := st.Args(ctx, cmd,
		app.Field{Title: loc.Get("Setting"), Required: true, Complete: completeSettings(st)})
	if err != nil {
		return nil, err
	}
	expected := 2
	if cmd.Bool(flagDefault) {
		expected = 1
	}
	if asked := cmd.Args().Len() == 0; asked && len(args) == 1 && expected == 2 {
		value, errAsk := askSetting(ctx, st, cmd, args[0])
		if errAsk != nil {
			return nil, errAsk
		}
		args = append(args, value...)
	}
	// An empty value is one: no domain, no text.
	if len(args) != expected || args[0] == "" {
		return nil, app.UsageError{Err: loc.Errorf("expected arguments: %s", cmd.ArgsUsage)}
	}
	return args, nil
}

// askSetting asks for the value of a setting: a choice when it only takes
// some.
func askSetting(ctx context.Context, st *app.State, cmd *cli.Command, key string) ([]string, error) {
	o, err := open(ctx, st)
	if err != nil {
		return nil, err
	}
	s, err := o.setting(ctx, key)
	if err != nil {
		return nil, err
	}
	options := settingOptions(*s)
	return st.Args(ctx, cmd,
		app.Field{Title: st.Locale.Get("Value"), Required: len(options) > 0, Choices: options})
}

// settingOptions are the choices of a setting that only takes some, for a
// form.
func settingOptions(s api.WorkspacesWorkspaceSettingOutput) []tui.Option[string] {
	var options []tui.Option[string]
	for _, v := range choices(s) {
		options = append(options, tui.Option[string]{Label: cmp.Or(v.Description, v.Value), Value: v.Value})
	}
	return options
}

// settingValue is a value as the server takes it; it checks the rest.
func settingValue(st *app.State, s api.WorkspacesWorkspaceSettingOutput, v string) (*string, error) {
	loc := st.Locale
	switch s.Kind {
	case kindBool:
		switch v {
		case on, isOn:
			return new(isOn), nil
		case off, isOff:
			return new(isOff), nil
		}
		return nil, app.UsageError{Err: loc.Errorf("%s takes one of: %s", s.Key, "on, off")}
	case kindInt:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || s.Min != nil && n < *s.Min || s.Max != nil && n > *s.Max {
			return nil, app.UsageError{Err: loc.Errorf("%s takes a number: %s", s.Key, takes(st, s))}
		}
	case kindString:
		if values := deref(s.Values); len(values) > 0 && !slices.ContainsFunc(values,
			func(o api.WorkspacesWorkspaceSettingValueOutput) bool { return o.Value == v }) {
			return nil, app.UsageError{Err: loc.Errorf("%s takes one of: %s", s.Key, takes(st, s))}
		}
	}
	return &v, nil
}

// nowIs says the value a setting has once changed.
func nowIs(st *app.State, s api.WorkspacesWorkspaceSettingOutput) string {
	return st.Locale.Get("%s is now %s", s.Key, cmp.Or(shown(s, s.Value), `""`))
}

// settingQuestion is what to ask before a change that shuts members out of
// something; empty for the others.
func (o *opened) settingQuestion(
	ctx context.Context, s api.WorkspacesWorkspaceSettingOutput, value *string,
) (string, error) {
	loc := o.st.Locale
	switch s.Key {
	case private.SettingEnabled:
		if s.Value == isOn && *value == isOff {
			return privateOff(o.st), nil
		}
	case settingDomains:
		would, err := o.setSettings(ctx, map[string]*string{s.Key: value}, true)
		if err != nil {
			return "", err
		}
		now := find(would.List, s.Key)
		if now == nil || deref(now.ExcludedMembers) == 0 {
			return "", nil
		}
		n := *now.ExcludedMembers
		return loc.GetN(
			"%d member has an email outside these domains, and can no longer sign in. Change it?",
			"%d members have an email outside these domains, and can no longer sign in. Change it?",
			int(n), n,
		), nil
	}
	return "", nil
}

// settings are those of the workspace, and their categories.
func (o *opened) settings(ctx context.Context) (*api.WorkspacesWorkspaceSettingsOutput, error) {
	res, err := o.c.WorkspacesSettingsGetWithResponse(ctx,
		&api.WorkspacesSettingsGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

func (o *opened) setting(ctx context.Context, key string) (*api.WorkspacesWorkspaceSettingOutput, error) {
	all, err := o.settings(ctx)
	if err != nil {
		return nil, err
	}
	if s := find(all.List, key); s != nil {
		return s, nil
	}
	return nil, exitcode.New(exitcode.NotFound, o.st.Locale.Errorf("no setting %s: see bp wsp settings ls", key))
}

// setSettings changes settings, a nil value giving back the default; with
// check, it only returns them as they would be.
func (o *opened) setSettings(
	ctx context.Context, changes map[string]*string, check bool,
) (*api.WorkspacesWorkspaceSettingsOutput, error) {
	params := &api.WorkspacesSettingsPatchParams{XBusypeopleWorkspace: o.r.Workspace()}
	if check {
		params.DryRun = &check
	}
	res, err := o.c.WorkspacesSettingsPatchWithResponse(
		ctx,
		params,
		api.WorkspacesPatchSettingsInput{Settings: changes},
	)
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

func (o *opened) settingFields(ctx context.Context, s api.WorkspacesWorkspaceSettingOutput) []output.Field {
	loc := o.st.Locale
	list := []output.Field{
		{Label: loc.Get("Setting"), Value: s.Key},
		{Label: loc.Get("What"), Value: s.Title},
		{Label: loc.Get("Value"), Value: shown(s, s.Value)},
		{Label: loc.Get("Default"), Value: shown(s, s.Default)},
	}
	add := func(label, value string) {
		if value != "" {
			list = append(list, output.Field{Label: label, Value: value})
		}
	}
	add(loc.Get("Takes"), takes(o.st, s))
	add(loc.Get("Description"), deref(s.Description))
	if !s.Available {
		reason := loc.Get("turned off on the instance")
		if deref(s.UnavailableReason) == "plan" {
			reason = loc.Get("not in the workspace's plan")
		}
		add(loc.Get("Not available"), reason)
	}
	if s.UpdatedAt != nil {
		changed := conversation.Moment(loc, *s.UpdatedAt)
		if s.UpdatedBy != nil {
			// Without its name, the change still has its date.
			names, _ := o.r.MemberNames(ctx, nil, *s.UpdatedBy)
			if name := names[*s.UpdatedBy]; name != "" {
				changed = loc.Get("%s, by %s", changed, name)
			}
		}
		add(loc.Get("Changed"), changed)
	}
	return list
}

// takes says what values a setting takes.
func takes(st *app.State, s api.WorkspacesWorkspaceSettingOutput) string {
	loc := st.Locale
	switch {
	case s.Kind == kindBool:
		return "on, off"
	case s.Kind == kindInt:
		var parts []string
		if s.Min != nil {
			parts = append(parts, loc.Get("from %s", number(*s.Min)))
		}
		if s.Max != nil {
			parts = append(parts, loc.Get("up to %s", number(*s.Max)))
		}
		if s.Step != nil && *s.Step > 1 {
			parts = append(parts, loc.Get("a multiple of %s", number(*s.Step)))
		}
		return strings.Join(parts, ", ")
	case len(deref(s.Values)) > 0:
		values := make([]string, len(*s.Values))
		for i, v := range *s.Values {
			values[i] = v.Value
		}
		return strings.Join(values, ", ")
	case deref(s.Format) == "domains":
		return loc.Get("domain names separated by commas")
	case deref(s.Format) == "timezone":
		return loc.Get("a time zone, such as Europe/Paris")
	default:
		return ""
	}
}

// shown is a value of a setting, on or off for a switch.
func shown(s api.WorkspacesWorkspaceSettingOutput, value string) string {
	switch {
	case s.Kind != kindBool:
		return value
	case value == isOn:
		return on
	default:
		return off
	}
}

func find(list []api.WorkspacesWorkspaceSettingOutput, key string) *api.WorkspacesWorkspaceSettingOutput {
	i := slices.IndexFunc(list, func(s api.WorkspacesWorkspaceSettingOutput) bool { return s.Key == key })
	if i < 0 {
		return nil
	}
	return &list[i]
}

func cachedSettings(
	st *app.State,
	name string,
	values func(cmd *cli.Command, all *api.WorkspacesWorkspaceSettingsOutput) []complete.Value,
) complete.Func {
	return refs.Cached(st, func(cmd *cli.Command) string { return name + cmd.Args().First() },
		func(ctx context.Context, r *refs.Resolver, cmd *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, c: r.Client()}
			all, err := o.settings(ctx)
			if err != nil {
				return nil, err
			}
			return values(cmd, all), nil
		})
}

func completeSettings(st *app.State) complete.Func {
	return cachedSettings(st, "wsp-settings ",
		func(_ *cli.Command, all *api.WorkspacesWorkspaceSettingsOutput) []complete.Value {
			values := make([]complete.Value, len(all.List))
			for i, s := range all.List {
				values[i] = complete.Value{Value: s.Key, Description: s.Title}
			}
			return values
		})
}

func completeCategories(st *app.State) complete.Func {
	return cachedSettings(st, "wsp-categories ",
		func(_ *cli.Command, all *api.WorkspacesWorkspaceSettingsOutput) []complete.Value {
			values := make([]complete.Value, len(all.Categories))
			for i, c := range all.Categories {
				values[i] = complete.Value{Value: c.Key, Description: c.Title}
			}
			return values
		})
}

// completeValues completes the value of the setting of the first
// argument.
func completeValues(st *app.State) complete.Func {
	return cachedSettings(st, "wsp-values ",
		func(cmd *cli.Command, all *api.WorkspacesWorkspaceSettingsOutput) []complete.Value {
			s := find(all.List, cmd.Args().First())
			if s == nil {
				return nil
			}
			if values := choices(*s); len(values) > 0 {
				return values
			}
			return []complete.Value{{Value: s.Value, Description: st.Locale.Get("the value now")}}
		})
}

// choices are the values of a setting that only takes some; none for the
// others.
func choices(s api.WorkspacesWorkspaceSettingOutput) []complete.Value {
	if s.Kind == kindBool {
		return []complete.Value{{Value: on}, {Value: off}}
	}
	var values []complete.Value
	for _, v := range deref(s.Values) {
		values = append(values, complete.Value{Value: v.Value, Description: deref(v.Label)})
	}
	return values
}
