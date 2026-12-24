package taskmeta

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
)

// The flags of the labels.
const (
	flagShort       = "short"
	flagDescription = "description"
	flagMultiple    = "multiple"
	flagPriority    = "priority"
	flagPosition    = "position"
)

// LabelsCommand returns the labels (lb) subcommand of owner: ls, add,
// update and rm of its label categories, and their values.
func LabelsCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "labels",
		Aliases: []string{"lb"},
		Usage:   loc.Get("Manage the label categories and their values"),
		Description: owner.pick(
			loc.Get(
				"A label is a value of a category, written category::value (priority::high). A category is single-choice unless --multiple. A project uses its group's categories too.",
			),
			loc.Get(
				"A label is a value of a category, written category::value (status::draft). A category is single-choice unless --multiple. The page label categories are the workspace's: bp d properties set gives labels to a page.",
			),
		),
		Commands: []*cli.Command{
			labelsListCommand(st, owner),
			labelsAddCommand(st, owner),
			labelsUpdateCommand(st, owner),
			labelsRemoveCommand(st, owner),
			valuesCommand(st, owner),
		},
	}
}

func labelsListCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the label categories and their values"),
		ArgsUsage: owner.labelArgs(loc.Get("<group>"), loc.Get("<project>"), ""),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := openLabelsArg(ctx, st, owner, cmd, 0)
			if err != nil {
				return err
			}
			labels, err := o.Labels(ctx)
			if err != nil {
				return o.apiError(err)
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("SHORT"), loc.Get("VALUES"),
				loc.Get("MULTIPLE"), loc.Get("SCOPE")).Empty(loc.Get("No label category."))
			for _, c := range labels {
				names := make([]string, 0)
				for _, v := range deref(c.Values) {
					names = append(names, v.Name)
				}
				scope := ""
				if c.Scope != nil {
					scope = string(*c.Scope)
				}
				err = w.Add(c, c.Id.String(), c.Name, deref(c.Short), strings.Join(names, ", "),
					yesNo(st, c.Multiple), scope)
				if err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, owner.completions())
}

func labelsAddCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbAdd,
		Aliases: []string{verbCreate},
		Usage:   loc.Get("Add a label category"),
		ArgsUsage: owner.labelArgs(
			loc.Get("<group> <name> [value...]"), loc.Get("<project> <name> [value...]"), loc.Get("<name> [value...]"),
		),
		Flags: categoryFlags(st, owner, false),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, owner.fields(st, app.Field{Title: loc.Get("Name"), Required: true})...)
			if err != nil {
				return err
			}
			n := owner.argc()
			if len(args) < n+1 {
				return app.UsageError{Err: loc.Errorf("expected arguments: %s", cmd.ArgsUsage)}
			}
			ref := ""
			if n > 0 {
				ref = args[0]
			}
			o, err := openLabels(ctx, st, owner, ref)
			if err != nil {
				return err
			}
			c, err := o.CreateLabel(ctx, categoryBody(cmd, args[n]))
			if err != nil {
				return o.apiError(err)
			}
			for _, name := range args[n+1:] {
				v, errValue := o.CreateValue(ctx, c.Id, api.LabelsrestValueBody{Name: name})
				if errValue != nil {
					return o.apiError(errValue)
				}
				c.Values = new(append(deref(c.Values), *v))
			}
			return st.Printer.Message(c, loc.Get("label category %s added", c.Name))
		},
	}, owner.completions())
}

func labelsUpdateCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbUpdate,
		Aliases: []string{verbEdit},
		Usage:   loc.Get("Change a label category"),
		ArgsUsage: owner.labelArgs(
			loc.Get("<group> <category>"),
			loc.Get("<project> <category>"),
			loc.Get("<category>"),
		),
		Flags: categoryFlags(st, owner, true),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := openLabelsArg(ctx, st, owner, cmd, 1)
			if err != nil {
				return err
			}
			c, err := findCategory(ctx, st, o, owner.arg(cmd, 0))
			if err != nil {
				return err
			}
			body, changed := categoryPatch(cmd)
			if !changed {
				return app.UsageError{Err: loc.Errorf(
					"nothing to change: give --name, --short, --color, --description, --multiple or --priority",
				)}
			}
			updated, err := o.UpdateLabel(ctx, c.Id, body)
			if err != nil {
				return o.apiError(err)
			}
			return st.Printer.Message(updated, loc.Get("label category %s changed", updated.Name))
		},
	}, owner.completions(completeCategories(st, owner)))
}

func labelsRemoveCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbRm,
		Aliases: []string{verbRemove, verbDelete},
		Usage:   loc.Get("Delete a label category and its values"),
		ArgsUsage: owner.labelArgs(
			loc.Get("<group> <category>"),
			loc.Get("<project> <category>"),
			loc.Get("<category>"),
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := openLabelsArg(ctx, st, owner, cmd, 1)
			if err != nil {
				return err
			}
			c, err := findCategory(ctx, st, o, owner.arg(cmd, 0))
			if err != nil {
				return err
			}
			question := owner.pick(
				loc.Get("Delete the label category %s? Its values go from every task that has them.", c.Name),
				loc.Get("Delete the label category %s? Its values go from every page that has them.", c.Name),
			)
			if err = st.Confirm(ctx, question); err != nil {
				return err
			}
			if err = o.DeleteLabel(ctx, c.Id); err != nil {
				return o.apiError(err)
			}
			return st.Printer.Message(c, loc.Get("label category %s deleted", c.Name))
		},
	}, owner.completions(completeCategories(st, owner)))
}

func valuesCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "values",
		Aliases: []string{"v"},
		Usage:   loc.Get("Manage the values of a label category"),
		Commands: []*cli.Command{
			complete.Set(&cli.Command{
				Name:      verbAdd,
				Aliases:   []string{verbCreate},
				Usage:     loc.Get("Add a value to a label category"),
				ArgsUsage: valueArgs(st, owner),
				Flags:     valueFlags(st, false),
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return addValue(ctx, st, owner, cmd)
				},
			}, owner.completions(completeCategories(st, owner))),
			complete.Set(&cli.Command{
				Name:      verbUpdate,
				Aliases:   []string{verbEdit},
				Usage:     loc.Get("Change or move a value of a label category"),
				ArgsUsage: valueArgs(st, owner),
				Flags:     valueFlags(st, true),
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return updateValue(ctx, st, owner, cmd)
				},
			}, owner.completions(completeCategories(st, owner), completeValues(st, owner))),
			complete.Set(&cli.Command{
				Name:      verbRm,
				Aliases:   []string{verbRemove, verbDelete},
				Usage:     loc.Get("Delete a value of a label category"),
				ArgsUsage: valueArgs(st, owner),
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return removeValue(ctx, st, owner, cmd)
				},
			}, owner.completions(completeCategories(st, owner), completeValues(st, owner))),
		},
	}
}

func addValue(ctx context.Context, st *app.State, owner Owner, cmd *cli.Command) error {
	o, err := openLabelsArg(ctx, st, owner, cmd, 2)
	if err != nil {
		return err
	}
	c, err := findCategory(ctx, st, o, owner.arg(cmd, 0))
	if err != nil {
		return err
	}
	body := api.LabelsrestValueBody{Name: owner.arg(cmd, 1)}
	if cmd.IsSet(flagShort) {
		body.Short = new(cmd.String(flagShort))
	}
	if cmd.IsSet(flagColor) {
		body.Color = new(cmd.String(flagColor))
	}
	if cmd.IsSet(flagDescription) {
		body.Description = new(cmd.String(flagDescription))
	}
	v, err := o.CreateValue(ctx, c.Id, body)
	if err != nil {
		return o.apiError(err)
	}
	return st.Printer.Message(v, st.Locale.Get("label %s::%s added", c.Name, v.Name))
}

func updateValue(ctx context.Context, st *app.State, owner Owner, cmd *cli.Command) error {
	loc := st.Locale
	o, err := openLabelsArg(ctx, st, owner, cmd, 2)
	if err != nil {
		return err
	}
	c, v, err := findValue(ctx, st, o, owner.arg(cmd, 0), owner.arg(cmd, 1))
	if err != nil {
		return err
	}
	var body api.LabelsrestValuePatchBody
	changed := false
	if cmd.IsSet(flagName) {
		body.Name, changed = new(cmd.String(flagName)), true
	}
	if cmd.IsSet(flagShort) {
		body.Short, changed = new(cmd.String(flagShort)), true
	}
	if cmd.IsSet(flagColor) {
		body.Color, changed = new(cmd.String(flagColor)), true
	}
	if cmd.IsSet(flagDescription) {
		body.Description, changed = new(cmd.String(flagDescription)), true
	}
	if cmd.IsSet(flagPosition) {
		body.Position, changed = new(int32(cmd.Int(flagPosition))), true
	}
	if !changed {
		return app.UsageError{Err: loc.Errorf(
			"nothing to change: give --name, --short, --color, --description or --position",
		)}
	}
	updated, err := o.UpdateValue(ctx, c.Id, v.Id, body)
	if err != nil {
		return o.apiError(err)
	}
	return st.Printer.Message(updated, loc.Get("label %s::%s changed", c.Name, updated.Name))
}

func removeValue(ctx context.Context, st *app.State, owner Owner, cmd *cli.Command) error {
	loc := st.Locale
	o, err := openLabelsArg(ctx, st, owner, cmd, 2)
	if err != nil {
		return err
	}
	c, v, err := findValue(ctx, st, o, owner.arg(cmd, 0), owner.arg(cmd, 1))
	if err != nil {
		return err
	}
	if err = st.Confirm(ctx, owner.pick(
		loc.Get("Delete the label %s::%s? It goes from every task that has it.", c.Name, v.Name),
		loc.Get("Delete the label %s::%s? It goes from every page that has it.", c.Name, v.Name),
	)); err != nil {
		return err
	}
	if err = o.DeleteValue(ctx, c.Id, v.Id); err != nil {
		return o.apiError(err)
	}
	return st.Printer.Message(v, loc.Get("label %s::%s deleted", c.Name, v.Name))
}

func categoryFlags(st *app.State, owner Owner, update bool) []cli.Flag {
	loc := st.Locale
	var flags []cli.Flag
	if update {
		flags = append(flags, &cli.StringFlag{Name: flagName, Usage: loc.Get("the new `name`")})
	}
	return append(
		flags,
		&cli.StringFlag{
			Name:  flagShort,
			Usage: loc.Get("a short `name` of 1 to 5 characters, shown where space is short"),
		},
		&cli.StringFlag{Name: flagColor, Usage: loc.Get("its `color`, such as #0a6cb0")},
		&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`")},
		&cli.BoolFlag{Name: flagMultiple, Usage: owner.pick(
			loc.Get("a task may have several of its values"), loc.Get("a page may have several of its values"),
		)},
		&cli.IntFlag{Name: flagPriority, Usage: loc.Get("its `priority`, from 0 (shown first) to 5 (last)")},
	)
}

func valueFlags(st *app.State, update bool) []cli.Flag {
	loc := st.Locale
	var flags []cli.Flag
	if update {
		flags = append(flags,
			&cli.StringFlag{Name: flagName, Usage: loc.Get("the new `name`")},
			&cli.IntFlag{Name: flagPosition, Usage: loc.Get("its new `position` in the category, from 0")},
		)
	}
	return append(
		flags,
		&cli.StringFlag{
			Name:  flagShort,
			Usage: loc.Get("a short `name` of 1 to 5 characters, shown where space is short"),
		},
		&cli.StringFlag{Name: flagColor, Usage: loc.Get("its `color`, such as #0a6cb0")},
		&cli.StringFlag{Name: flagDescription, Usage: loc.Get("its `description`")},
	)
}

// categoryPatch returns the changes the flags of cmd ask for, and whether
// there is one.
func categoryPatch(cmd *cli.Command) (api.LabelsrestCategoryPatchBody, bool) {
	var body api.LabelsrestCategoryPatchBody
	changed := false
	for name, field := range map[string]**string{
		flagName: &body.Name, flagShort: &body.Short, flagColor: &body.Color, flagDescription: &body.Description,
	} {
		if cmd.IsSet(name) {
			*field, changed = new(cmd.String(name)), true
		}
	}
	if cmd.IsSet(flagMultiple) {
		body.Multiple, changed = new(cmd.Bool(flagMultiple)), true
	}
	if cmd.IsSet(flagPriority) {
		body.Priority, changed = new(
			int32(cmd.Int(flagPriority)),
		), true
	}
	return body, changed
}

// findCategory returns the label category of o that ref names: its name,
// short name or id.
func findCategory(
	ctx context.Context, st *app.State, o *openedLabels, ref string,
) (*api.LabelsrestLabelCategoryOutput, error) {
	labels, err := o.Labels(ctx)
	if err != nil {
		return nil, o.apiError(err)
	}
	return refs.Pick(st.Locale, ref, labels,
		func(c api.LabelsrestLabelCategoryOutput) (uuid.UUID, []string) {
			return c.Id, []string{c.Name, deref(c.Short)}
		},
		st.Locale.Errorf("no label category %s here: see the list of labels", ref))
}

// findValue returns the category and the value of it that refs name.
func findValue(
	ctx context.Context, st *app.State, o *openedLabels, category, value string,
) (*api.LabelsrestLabelCategoryOutput, *api.LabelsrestLabelValueOutput, error) {
	c, err := findCategory(ctx, st, o, category)
	if err != nil {
		return nil, nil, err
	}
	v, err := refs.Pick(st.Locale, value, deref(c.Values),
		func(v api.LabelsrestLabelValueOutput) (uuid.UUID, []string) { return v.Id, []string{v.Name} },
		st.Locale.Errorf("no value %s in the label category %s", value, c.Name))
	return c, v, err
}

// completeCategories completes the label categories of the owner of the
// first argument.
func completeCategories(st *app.State, owner Owner) complete.Func {
	return refs.Cached(st, func(cmd *cli.Command) string { return owner.key("labels", cmd) },
		func(ctx context.Context, r *refs.Resolver, cmd *cli.Command) ([]complete.Value, error) {
			labels, err := ownerLabels(ctx, r, owner, cmd)
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, 0, len(labels))
			for _, c := range labels {
				values = append(values, complete.Value{Value: c.Name, Description: deref(c.Description)})
			}
			return values, nil
		})
}

// completeValues completes the values of the category of the second
// argument.
func completeValues(st *app.State, owner Owner) complete.Func {
	return refs.Cached(st,
		func(cmd *cli.Command) string { return owner.key("label values", cmd) + " " + owner.arg(cmd, 0) },
		func(ctx context.Context, r *refs.Resolver, cmd *cli.Command) ([]complete.Value, error) {
			labels, err := ownerLabels(ctx, r, owner, cmd)
			if err != nil {
				return nil, err
			}
			var values []complete.Value
			for _, c := range labels {
				if !strings.EqualFold(c.Name, owner.arg(cmd, 0)) && c.Id.String() != owner.arg(cmd, 0) {
					continue
				}
				for _, v := range deref(c.Values) {
					values = append(values, complete.Value{Value: v.Name, Description: deref(v.Description)})
				}
			}
			return values, nil
		})
}

// ownerLabels returns the labels of the owner of cmd's first argument.
func ownerLabels(
	ctx context.Context, r *refs.Resolver, owner Owner, cmd *cli.Command,
) ([]api.LabelsrestLabelCategoryOutput, error) {
	store, err := owner.labels(ctx, r, owner.ref(cmd))
	if err != nil {
		return nil, err
	}
	return store.Labels(ctx)
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// categoryBody is the new label category name of bp pg|p|d labels add.
func categoryBody(cmd *cli.Command, name string) api.LabelsrestCategoryBody {
	body := api.LabelsrestCategoryBody{Name: name}
	if cmd.IsSet(flagShort) {
		body.Short = new(cmd.String(flagShort))
	}
	if cmd.IsSet(flagColor) {
		body.Color = new(cmd.String(flagColor))
	}
	if cmd.IsSet(flagDescription) {
		body.Description = new(cmd.String(flagDescription))
	}
	if cmd.IsSet(flagMultiple) {
		body.Multiple = new(cmd.Bool(flagMultiple))
	}
	if cmd.IsSet(flagPriority) {
		body.Priority = new(int32(cmd.Int(flagPriority)))
	}
	return body
}

// valueArgs is the usage of the arguments of the values subcommands.
func valueArgs(st *app.State, owner Owner) string {
	loc := st.Locale
	return owner.labelArgs(
		loc.Get("<group> <category> <value>"), loc.Get("<project> <category> <value>"), loc.Get("<category> <value>"),
	)
}

// openLabelsArg opens the label store of the owner of cmd, once cmd has
// n arguments after those naming the owner.
func openLabelsArg(ctx context.Context, st *app.State, owner Owner, cmd *cli.Command, n int) (*openedLabels, error) {
	if cmd.Args().Len() != owner.argc()+n {
		return nil, app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
	}
	return openLabels(ctx, st, owner, owner.ref(cmd))
}
