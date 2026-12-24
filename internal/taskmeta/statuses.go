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

// The flags of the statuses.
const (
	flagName     = "name"
	flagColor    = "color"
	flagFromTodo = "from-todo"
	flagAfter    = "after"
)

// StatusesCommand returns the statuses (st) subcommand of owner: ls, add,
// update and rm of its task statuses.
func StatusesCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "statuses",
		Aliases: []string{"st"},
		Usage:   loc.Get("Manage the task statuses"),
		Description: loc.Get(
			"A task with no status is to do. Each status says which statuses a task may come from: --from-todo for a task with no status, --after for the others.",
		),
		Commands: []*cli.Command{
			statusesListCommand(st, owner),
			statusesAddCommand(st, owner),
			statusesUpdateCommand(st, owner),
			statusesRemoveCommand(st, owner),
		},
	}
}

func statusesListCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the task statuses"),
		ArgsUsage: owner.args(loc.Get("<group>"), loc.Get("<project>")),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := openArg(ctx, st, owner, cmd, 1)
			if err != nil {
				return err
			}
			statuses, err := o.Statuses(ctx)
			if err != nil {
				return o.apiError(err)
			}
			w := st.Printer.List(loc.Get("ID"), loc.Get("NAME"), loc.Get("FROM TO DO"), loc.Get("AFTER"), loc.Get("SCOPE")).
				Empty(loc.Get("No task status: tasks are to do or done."))
			for _, s := range statuses {
				err = w.Add(
					s,
					s.Id.String(),
					s.Name,
					yesNo(st, s.FromTodo),
					statusNames(statuses, s.AfterStatuses),
					string(s.Scope),
				)
				if err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{owner.complete}})
}

func statusesAddCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbAdd,
		Aliases:   []string{verbCreate},
		Usage:     loc.Get("Add a task status"),
		ArgsUsage: owner.args(loc.Get("<group> <name>"), loc.Get("<project> <name>")),
		Flags:     statusFlags(st, false),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, owner.field(st), app.Field{Title: loc.Get("Name"), Required: true})
			if err != nil {
				return err
			}
			o, err := openArgs(ctx, st, owner, cmd, args, 2)
			if err != nil {
				return err
			}
			body := api.StatusesrestStatusBody{Name: args[1]}
			if cmd.IsSet(flagColor) {
				body.Color = new(cmd.String(flagColor))
			}
			if cmd.IsSet(flagFromTodo) {
				body.FromTodo = new(cmd.Bool(flagFromTodo))
			}
			if cmd.IsSet(flagAfter) {
				after, errAfter := afterIDs(ctx, st, o, cmd.StringSlice(flagAfter))
				if errAfter != nil {
					return errAfter
				}
				body.AfterStatuses = &after
			}
			s, err := o.CreateStatus(ctx, body)
			if err != nil {
				return o.apiError(err)
			}
			return st.Printer.Message(s, loc.Get("status %s added", s.Name))
		},
	}, complete.Spec{Args: []complete.Func{owner.complete}, Flags: map[string]complete.Func{
		flagAfter: completeStatuses(st, owner), flagFromTodo: complete.Words("true", "false"),
	}})
}

func statusesUpdateCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbUpdate,
		Aliases:   []string{verbEdit},
		Usage:     loc.Get("Change a task status"),
		ArgsUsage: owner.args(loc.Get("<group> <status>"), loc.Get("<project> <status>")),
		Flags:     statusFlags(st, true),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := openArg(ctx, st, owner, cmd, 2)
			if err != nil {
				return err
			}
			s, err := findStatus(ctx, st, o, cmd.Args().Get(1))
			if err != nil {
				return err
			}
			var body api.StatusesrestStatusPatchBody
			changed := false
			if cmd.IsSet(flagName) {
				body.Name, changed = new(cmd.String(flagName)), true
			}
			if cmd.IsSet(flagColor) {
				body.Color, changed = new(cmd.String(flagColor)), true
			}
			if cmd.IsSet(flagFromTodo) {
				body.FromTodo, changed = new(cmd.Bool(flagFromTodo)), true
			}
			if cmd.IsSet(flagAfter) {
				after, errAfter := afterIDs(ctx, st, o, cmd.StringSlice(flagAfter))
				if errAfter != nil {
					return errAfter
				}
				body.AfterStatuses, changed = &after, true
			}
			if !changed {
				return app.UsageError{
					Err: loc.Errorf("nothing to change: give --name, --color, --from-todo or --after"),
				}
			}
			updated, err := o.UpdateStatus(ctx, s.Id, body)
			if err != nil {
				return o.apiError(err)
			}
			return st.Printer.Message(updated, loc.Get("status %s changed", updated.Name))
		},
	}, complete.Spec{
		Args: []complete.Func{owner.complete, completeStatuses(st, owner)},
		Flags: map[string]complete.Func{
			flagAfter: completeStatuses(st, owner), flagFromTodo: complete.Words("true", "false"),
		},
	})
}

func statusesRemoveCommand(st *app.State, owner Owner) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbRm,
		Aliases:   []string{verbRemove, verbDelete},
		Usage:     loc.Get("Delete a task status"),
		ArgsUsage: owner.args(loc.Get("<group> <status>"), loc.Get("<project> <status>")),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, err := openArg(ctx, st, owner, cmd, 2)
			if err != nil {
				return err
			}
			s, err := findStatus(ctx, st, o, cmd.Args().Get(1))
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, loc.Get("Delete the status %s?", s.Name)); err != nil {
				return err
			}
			if err = o.DeleteStatus(ctx, s.Id); err != nil {
				return o.apiError(err)
			}
			return st.Printer.Message(s, loc.Get("status %s deleted", s.Name))
		},
	}, complete.Spec{Args: []complete.Func{owner.complete, completeStatuses(st, owner)}})
}

func statusFlags(st *app.State, update bool) []cli.Flag {
	loc := st.Locale
	var flags []cli.Flag
	if update {
		flags = append(flags, &cli.StringFlag{Name: flagName, Usage: loc.Get("the new `name`")})
	}
	return append(flags,
		&cli.StringFlag{Name: flagColor, Usage: loc.Get("its `color`, such as #0a6cb0; empty for none")},
		&cli.BoolFlag{Name: flagFromTodo, Usage: loc.Get("a task with no status may move to it")},
		&cli.StringSliceFlag{
			Name:  flagAfter,
			Usage: loc.Get("a `status` a task may come from, repeatable; replaces the list"),
		},
	)
}

// findStatus returns the status of o that ref names: its name or id.
func findStatus(
	ctx context.Context, st *app.State, o *opened, ref string,
) (*api.StatusesrestTaskStatusOutput, error) {
	statuses, err := o.Statuses(ctx)
	if err != nil {
		return nil, o.apiError(err)
	}
	return refs.Pick(st.Locale, ref, statuses,
		func(s api.StatusesrestTaskStatusOutput) (uuid.UUID, []string) { return s.Id, []string{s.Name} },
		st.Locale.Errorf("no status %s here: see the list of statuses", ref))
}

// afterIDs returns the ids of the statuses refs name.
func afterIDs(ctx context.Context, st *app.State, o *opened, names []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		s, err := findStatus(ctx, st, o, name)
		if err != nil {
			return nil, err
		}
		ids = append(ids, s.Id)
	}
	return ids, nil
}

// statusNames returns the names of the statuses of ids.
func statusNames(statuses []api.StatusesrestTaskStatusOutput, ids []uuid.UUID) string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		for _, s := range statuses {
			if s.Id == id {
				names = append(names, s.Name)
			}
		}
	}
	return strings.Join(names, ", ")
}

// completeStatuses completes the statuses of the owner of the first
// argument: their names, or ids for names with spaces.
func completeStatuses(st *app.State, owner Owner) complete.Func {
	return refs.Cached(st, func(cmd *cli.Command) string { return owner.key("statuses", cmd) },
		func(ctx context.Context, r *refs.Resolver, cmd *cli.Command) ([]complete.Value, error) {
			store, err := owner.open(ctx, r, cmd.Args().First())
			if err != nil {
				return nil, err
			}
			statuses, err := store.Statuses(ctx)
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, 0, len(statuses))
			for _, s := range statuses {
				values = append(values, refs.Named(s.Id, s.Name, ""))
			}
			return values, nil
		})
}
