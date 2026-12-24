package admin

import (
	"bytes"
	"context"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
)

const (
	flagFile          = "file"
	flagFeature       = "feature"
	flagAddFeature    = "add-feature"
	flagRemoveFeature = "remove-feature"
	flagLimit         = "limit"

	// unlimited is the value of a limit that takes it away.
	unlimited = "unlimited"
	// allFeatures stands for every feature.
	allFeatures = "all"
)

// allowance is a limit every plan has a field for.
type allowance struct {
	key, flag string
	title     string
	usage     string
	of        func(p plan) *int64
	size      bool
}

func allowances(st *app.State) []allowance {
	loc := st.Locale
	return []allowance{
		{
			key: cmdUsers, flag: cmdUsers, title: loc.Get("Users"),
			usage: loc.Get("the most users a workspace has: a `number`, or unlimited"),
			of:    func(p plan) *int64 { return p.Users },
		},
		{
			key: "storage", flag: "storage", title: loc.Get("Storage"),
			usage: loc.Get("the most its files take: a `size` such as 10GB, or unlimited"),
			of:    func(p plan) *int64 { return p.Storage }, size: true,
		},
		{
			key: "messages", flag: "messages", title: loc.Get("Messages"),
			usage: loc.Get("the most messages it has: a `number`, or unlimited"),
			of:    func(p plan) *int64 { return p.Messages },
		},
		{
			key: "projects", flag: "projects", title: loc.Get("Projects"),
			usage: loc.Get("the most projects it has: a `number`, or unlimited"),
			of:    func(p plan) *int64 { return p.Projects },
		},
		{
			key: "documents", flag: "documents", title: loc.Get("Documents"),
			usage: loc.Get("the most pages it has: a `number`, or unlimited"),
			of:    func(p plan) *int64 { return p.Documents },
		},
		{
			key: "call_participants", flag: "call-participants", title: loc.Get("People in a call"),
			usage: loc.Get("the most people in one call: a `number` from 2, or unlimited"),
			of:    func(p plan) *int64 { return p.CallParticipants },
		},
		{
			key: "call_hours", flag: "call-hours", title: loc.Get("Hours of calls a month"),
			usage: loc.Get("the most hours of calls in a calendar month (UTC): a `number`, or unlimited"),
			of:    func(p plan) *int64 { return p.CallHours },
		},
	}
}

// shown is a limit as a reader wants it.
func (a allowance) shown(st *app.State, n *int64) string {
	switch {
	case n == nil:
		return st.Locale.Get("unlimited")
	case a.size:
		return blocks.Size(st.Locale, *n)
	default:
		return strconv.FormatInt(*n, 10)
	}
}

func plansCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "plans",
		Usage: loc.Get("The plans of the instance: what the workspaces that have one may use"),
		Description: loc.Get(
			"A plan is named by its name or its id. Give one to a workspace with bp adm ws update --plan; a workspace without a plan has every feature and no limit.",
		),
		Commands: []*cli.Command{
			planListCommand(st), planShowCommand(st), planCreateCommand(st), planUpdateCommand(st),
			planDeleteCommand(st), planEntriesCommand(st, "features",
				loc.Get("List the features a plan can include"), (*opened).features),
			planEntriesCommand(st, "limits",
				loc.Get("List the settings of the workspaces a plan can limit"), (*opened).limits),
		},
	}
}

func planListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      cmdList,
		Aliases:   []string{aliasList},
		Usage:     loc.Get("List the plans, by name"),
		ArgsUsage: loc.Get("[search]"),
		Description: loc.Get(
			"The search is looked for in the names. In the interactive mode, a view: Enter shows a plan, n makes one, e changes one, d deletes one.",
		),
		Flags: app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list := func(ctx context.Context) ([]plan, error) {
				return o.findPlans(ctx, strings.Join(cmd.Args().Slice(), " "), opts.Options)
			}
			found, err := list(ctx)
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok && len(found) > 0 {
				return o.plansView(ctx, env, found, list)
			}
			w := st.Printer.List(planColumns(st)...).Empty(loc.Get("No plan."))
			for _, p := range found {
				if err = w.Add(p, planRow(st, p)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func planColumns(st *app.State) []string {
	loc := st.Locale
	return []string{
		loc.Get("NAME"), loc.Get("WORKSPACES"), loc.Get("USERS"), loc.Get("STORAGE"), loc.Get("MESSAGES"),
		loc.Get("PROJECTS"), loc.Get("DOCUMENTS"),
	}
}

func planRow(st *app.State, p plan) []string {
	row := []string{p.Name, strconv.FormatInt(p.Workspaces, 10)}
	for _, a := range allowances(st)[:5] {
		row = append(row, a.shown(st, a.of(p)))
	}
	return row
}

func planShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:        cmdShow,
		Usage:       loc.Get("Show a plan: its limits and its features"),
		ArgsUsage:   loc.Get("<plan>"),
		Description: loc.Get("With --json, what --file of create and update takes."),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, p, err := openPlan(ctx, st, cmd)
			if err != nil {
				return err
			}
			fields, err := o.planFields(ctx, *p)
			if err != nil {
				return err
			}
			return st.Printer.Object(p, fields)
		},
	}, complete.Spec{Args: []complete.Func{completePlans(st)}})
}

// openPlan opens the session, and finds the plan of the only argument.
func openPlan(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *plan, error) {
	args, err := st.Args(ctx, cmd, planField(st))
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
	p, err := o.plan(ctx, args[0])
	return o, p, err
}

func planField(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("Plan"), Required: true, Complete: named(completePlans(st))}
}

func (o *opened) planFields(ctx context.Context, p plan) ([]output.Field, error) {
	loc := o.st.Locale
	features, err := o.features(ctx)
	if err != nil {
		return nil, err
	}
	limits, err := o.limits(ctx)
	if err != nil {
		return nil, err
	}
	fields := []output.Field{
		{Label: loc.Get("ID"), Value: p.Id.String()},
		{Label: loc.Get("Name"), Value: p.Name},
	}
	if text := deref(p.Description); text != "" {
		fields = append(fields, output.Field{Label: loc.Get("Description"), Value: text})
	}
	fields = append(fields, output.Field{Label: loc.Get("Workspaces"), Value: strconv.FormatInt(p.Workspaces, 10)})
	for _, a := range allowances(o.st) {
		fields = append(fields, output.Field{Label: a.title, Value: a.shown(o.st, a.of(p))})
	}
	for _, l := range limits {
		value := loc.Get("unlimited")
		if n, ok := p.Limits[l.Key]; ok {
			value = strconv.FormatInt(n, 10)
		}
		fields = append(fields, output.Field{Label: l.Title, Value: value})
	}
	included := make([]string, 0, len(p.Features))
	for _, f := range features {
		if slices.Contains(p.Features, f.Key) {
			included = append(included, f.Title)
		}
	}
	value := strings.Join(included, "\n")
	if value == "" {
		value = loc.Get("none")
	}
	fields = append(fields, output.Field{Label: loc.Get("Features"), Value: value})
	if p.Managed {
		fields = append(fields, output.Field{
			Label: loc.Get("Managed"), Value: loc.Get("outside the instance: it can't be changed here"),
		})
	}
	return fields, nil
}

// planFlags are the flags create and update share.
func planFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	flags := []cli.Flag{
		&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`, for the administrators")},
	}
	for _, a := range allowances(st) {
		flags = append(flags, &cli.StringFlag{Name: a.flag, Usage: a.usage})
	}
	return append(flags,
		&cli.StringSliceFlag{
			Name: flagLimit,
			Usage: loc.Get(
				"limits a setting of the workspaces: `key=number`, or key=unlimited (repeat it); see bp adm plans limits",
			),
		},
		&cli.StringFlag{
			Name:    flagFile,
			Aliases: []string{"F"},
			Usage: loc.Get(
				"reads the plan from this `path`, JSON with comments, as show --json writes it; - for stdin",
			),
		},
	)
}

// planFlagValues completes the flags create and update share.
func planFlagValues(st *app.State) map[string]complete.Func {
	flags := map[string]complete.Func{flagLimit: completeLimits(st)}
	for _, a := range allowances(st) {
		flags[a.flag] = complete.Words(unlimited)
	}
	return flags
}

func planCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := planFlagValues(st)
	flags[flagFeature] = complete.Union(complete.Words(allFeatures), completeFeatures(st))
	return complete.Set(&cli.Command{
		Name:      cmdCreate,
		Aliases:   []string{cmdAdd},
		Usage:     loc.Get("Create a plan"),
		ArgsUsage: loc.Get("<name>"),
		Description: loc.Get(
			"What isn't given is unlimited, but a feature that isn't given is turned off in the workspaces that have the plan. The flags go over what --file says. Without an argument in the interactive mode, a form.",
		),
		Flags: append(planFlags(st), &cli.StringSliceFlag{
			Name: flagFeature, Usage: loc.Get("includes this `feature`, or all (repeat it); see bp adm plans features"),
		}),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args := cmd.Args().Slice()
			if len(args) > 1 || (len(args) == 1 && strings.TrimSpace(args[0]) == "") {
				return wrongArgs(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			body, err := o.planBody(ctx, cmd, nil, http.MethodPost)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				body[keyName] = strings.TrimSpace(args[0])
			}
			if _, given := body[keyName]; !given {
				env, views := st.Printer.Views()
				if !views {
					return wrongArgs(st, cmd)
				}
				if body, err = o.askPlan(ctx, env, body); err != nil {
					return err
				}
			}
			p, err := o.postPlan(ctx, body)
			if err != nil {
				return err
			}
			return st.Printer.Message(p, o.planCreated(*p))
		},
	}, complete.Spec{Flags: flags})
}

// planCreated says what to do with a new plan.
func (o *opened) planCreated(p plan) string {
	loc := o.st.Locale
	said := loc.Get("plan %[1]s created: give it to a workspace with bp adm ws update <workspace> --plan %[2]s",
		p.Name, quoted(p.Name))
	if len(p.Features) == 0 {
		said = strings.Join([]string{said, loc.Get(
			"It includes no feature: add some with bp adm plans update %s --add-feature <feature>", quoted(p.Name),
		)}, "\n")
	}
	return said
}

// quoted is a name to type in a shell.
func quoted(name string) string {
	plain := func(r rune) bool {
		return 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || strings.ContainsRune("-_.", r)
	}
	if strings.TrimFunc(name, plain) == "" {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
}

func (o *opened) postPlan(ctx context.Context, body planBody) (*plan, error) {
	if limits, ok := body[keyLimits].(map[string]any); ok {
		maps.DeleteFunc(limits, func(_ string, n any) bool { return n == nil })
	}
	data, err := o.checkedPlan(http.MethodPost, body)
	if err != nil {
		return nil, err
	}
	res, err := o.c.PlansPostWithBodyWithResponse(ctx, contentJSON, bytes.NewReader(data))
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON201, nil
}

func planUpdateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := planFlagValues(st)
	flags[flagAddFeature] = complete.Union(complete.Words(allFeatures), completeFeatures(st))
	flags[flagRemoveFeature] = flags[flagAddFeature]
	return complete.Set(&cli.Command{
		Name:      cmdUpdate,
		Aliases:   []string{aliasEdit},
		Usage:     loc.Get("Change a plan, for the workspaces that have it too"),
		ArgsUsage: loc.Get("<plan>"),
		Description: loc.Get(
			"Only what is given changes; an empty description clears it. In --file, null takes a limit away, and the features given replace those of the plan; the flags go over it. Without a flag in the interactive mode, a form.",
		),
		Flags: append([]cli.Flag{&cli.StringFlag{Name: flagName, Usage: loc.Get("its new `name`")}},
			append(planFlags(st),
				&cli.StringSliceFlag{
					Name: flagAddFeature, Usage: loc.Get("includes this `feature` too, or all (repeat it)"),
				},
				&cli.StringSliceFlag{
					Name: flagRemoveFeature, Usage: loc.Get("no longer includes this `feature`, or all (repeat it)"),
				},
			)...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			env, views := st.Printer.Views()
			given := slices.ContainsFunc(cmd.Flags, func(f cli.Flag) bool { return cmd.IsSet(f.Names()[0]) })
			if !given && !views {
				return app.UsageError{Err: loc.Errorf("nothing to change: give a flag, or --file")}
			}
			o, p, err := openPlan(ctx, st, cmd)
			if err != nil {
				return err
			}
			if err = o.planChangeable(*p); err != nil {
				return err
			}
			var body planBody
			if given {
				body, err = o.planBody(ctx, cmd, p, http.MethodPatch)
			} else {
				body, err = o.askPlan(ctx, env, bodyOf(o.st, *p))
			}
			if err != nil {
				return err
			}
			now, err := o.patchPlan(ctx, *p, body)
			if err != nil {
				return err
			}
			if now == nil {
				return st.Printer.Message(p, loc.Get("nothing changed"))
			}
			return st.Printer.Message(now, loc.Get("%s changed", now.Name))
		},
	}, complete.Spec{Args: []complete.Func{completePlans(st)}, Flags: flags})
}

// planChangeable refuses the changes of a plan managed elsewhere, as the
// server would.
func (o *opened) planChangeable(p plan) error {
	if !p.Managed {
		return nil
	}
	return exitcode.New(exitcode.Forbidden, o.st.Locale.Errorf(
		"%s is managed outside the instance: it can't be changed nor deleted here", p.Name,
	))
}

// patchPlan changes what differs in body from p; nil when nothing does.
func (o *opened) patchPlan(ctx context.Context, p plan, body planBody) (*plan, error) {
	changes := planChanges(o.st, p, body)
	if len(changes) == 0 {
		return nil, nil //nolint:nilnil // Nothing changed, and nothing failed.
	}
	data, err := o.checkedPlan(http.MethodPatch, changes)
	if err != nil {
		return nil, err
	}
	res, err := o.c.PlansIdPatchWithBodyWithResponse(ctx, p.Id, contentJSON, bytes.NewReader(data))
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200, nil
}

func planDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      cmdDelete,
		Aliases:   []string{aliasDelete},
		Usage:     loc.Get("Delete plans"),
		ArgsUsage: loc.Get("<plan>..."),
		Description: loc.Get(
			"The workspaces that have one are left without a plan: with every feature, and no limit.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, planField(st))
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
			list := make([]plan, len(args))
			for i, ref := range args {
				p, errFind := o.plan(ctx, ref)
				if errFind != nil {
					return errFind
				}
				if err = o.planChangeable(*p); err != nil {
					return err
				}
				list[i] = *p
			}
			if err = st.Confirm(ctx, o.deletePlanQuestion(list...)); err != nil {
				return err
			}
			return app.Each(ctx, st, list, o.deletePlan)
		},
	}, complete.Spec{Rest: completePlans(st)})
}

func (o *opened) deletePlanQuestion(list ...plan) string {
	loc := o.st.Locale
	names, used := make([]string, len(list)), int64(0)
	for i, p := range list {
		names[i] = p.Name
		used += p.Workspaces
	}
	if used == 0 {
		return loc.Get("Delete %s? No workspace has it.", strings.Join(names, ", "))
	}
	return loc.GetN(
		"Delete %s? %d workspace is left without a plan: with every feature, and no limit.",
		"Delete %s? %d workspaces are left without a plan: with every feature, and no limit.",
		int(used), strings.Join(names, ", "), used,
	)
}

func (o *opened) deletePlan(ctx context.Context, p plan) (any, string, error) {
	if _, err := o.c.PlansIdDeleteWithResponse(ctx, p.Id); err != nil {
		return nil, "", o.failed(err)
	}
	return p, o.st.Locale.Get("plan %s deleted", p.Name), nil
}

func planEntriesCommand(
	st *app.State, name, usage string, read func(o *opened, ctx context.Context) ([]planEntry, error),
) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  name,
		Usage: usage,
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := read(o, ctx)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("KEY"), loc.Get("WHAT"), loc.Get("DESCRIPTION")).Empty(loc.Get("None."))
			for _, e := range list {
				if err = w.Add(e, e.Key, e.Title, deref(e.Description)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

// planEntry is a feature or a limit a plan can have.
type planEntry = api.PlansEntryOutput

func (o *opened) features(ctx context.Context) ([]planEntry, error) {
	res, err := o.c.PlansFeaturesGetWithResponse(ctx)
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200.List, nil
}

func (o *opened) limits(ctx context.Context) ([]planEntry, error) {
	res, err := o.c.PlansLimitsGetWithResponse(ctx)
	if err != nil {
		return nil, o.failed(err)
	}
	return res.JSON200.List, nil
}

func completeFeatures(st *app.State) complete.Func {
	return completeEntries(st, "admin plan features", "", (*opened).features)
}

func completeLimits(st *app.State) complete.Func {
	return completeEntries(st, "admin plan limits", "=", (*opened).limits)
}

// completeEntries completes the keys read gives, each with suffix.
func completeEntries(
	st *app.State, name, suffix string, read func(o *opened, ctx context.Context) ([]planEntry, error),
) complete.Func {
	return cached(st, func(*cli.Command) string { return name },
		func(ctx context.Context, o *opened, _ *cli.Command) ([]complete.Value, error) {
			list, err := read(o, ctx)
			values := make([]complete.Value, len(list))
			for i, e := range list {
				values[i] = complete.Value{Value: e.Key + suffix, Description: e.Title}
			}
			return values, err
		})
}
