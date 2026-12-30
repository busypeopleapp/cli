package tasks

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// The flags of the lists.
const (
	flagDueBefore = "due-before"
	flagDueAfter  = "due-after"
	flagTopLevel  = "top-level"
	flagCompleted = "completed"
	flagArchived  = "archived"
	flagLabels    = "labels"
	flagCurrent   = "current-sprint"
	flagOpen      = "open"
)

// sortable are the fields bp t ls sorts by, as the API names them.
var sortable = []string{"created", "name", "assignee", "due_date", "done_at", "position"}

// errEnough stops a list filtered by bp once it has --limit items.
var errEnough = errors.New("enough items")

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := []cli.Flag{
		projectFlag(st),
		&cli.StringSliceFlag{
			Name:    flagAssignee,
			Aliases: []string{"a"},
			Usage: loc.Get(
				"tasks assigned to this `member` (repeat it): me, an email, a name or an id; none for nobody, alone or with others",
			),
		},
		&cli.StringSliceFlag{
			Name:    flagStatus,
			Aliases: []string{"s"},
			Usage: loc.Get(
				"tasks with this `status` (repeat it): a name or an id; todo for none, alone or with others",
			),
		},
		&cli.StringSliceFlag{
			Name:    flagMile,
			Aliases: []string{"m"},
			Usage: loc.Get(
				"tasks of this `milestone` (repeat it): a name or an id; none for none, alone or with others",
			),
		},
		&cli.StringSliceFlag{
			Name: flagSprint,
			Usage: loc.Get(
				"tasks planned in this `sprint` (repeat it): a number or current; none for none, alone or with others",
			),
		},
		&cli.StringSliceFlag{
			Name: flagLabel, Aliases: []string{"l"},
			Usage: loc.Get("tasks with this `label` (repeat it: every one): category::value, a value or an id"),
		},
		&cli.StringFlag{
			Name:  flagLabels,
			Usage: loc.Get("a label `filter`: priority::high and not area::[api, web], category::* for any value"),
		},
		&cli.StringFlag{Name: flagDueBefore, Usage: loc.Get("tasks due on or before this `day`")},
		&cli.StringFlag{Name: flagDueAfter, Usage: loc.Get("tasks due on or after this `day`")},
		&cli.StringFlag{Name: flagParent, Usage: loc.Get("the sub-tasks of this `task`")},
		&cli.BoolFlag{Name: flagTopLevel, Usage: loc.Get("leaves the sub-tasks out")},
		&cli.BoolFlag{
			Name: flagCompleted, Aliases: []string{"c"},
			Usage: loc.Get("shows the done tasks too: completed and closed"),
		},
		&cli.BoolFlag{Name: flagArchived, Usage: loc.Get("shows the archived tasks too")},
	}
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the tasks of a project"),
		Description: loc.Get(
			"Open tasks, newest first, unless --completed or --archived. The filters add up: a task matches each of them, and one of the values of a repeated flag (but every --label).",
		),
		Flags:  append(flags, app.ListFlags(loc, sortable...)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd) },
	}, complete.Spec{Flags: mergeFlags(fieldCompletions(st, refs.ProjectOf), app.ListCompletions(sortable...))})
}

// runList is bp t ls.
func runList(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return usage(st, cmd)
	}
	opts, err := app.ListOptionsOf(loc, cmd, sortable...)
	if err != nil {
		return err
	}
	ref, err := refs.ProjectOf(st, cmd)
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	p, err := o.r.Project(ctx, ref)
	if err != nil {
		return err
	}
	params, err := o.listParams(ctx, st, cmd, p.Id)
	if err != nil {
		return err
	}
	if opts.Sort != "" {
		params.Order = new(api.ProjectsIdTasksGetParamsOrder(opts.Sort))
		if opts.Desc {
			params.OrderDesc = new(true)
		}
	}
	w := st.Printer.List(loc.Get("TASK"), loc.Get("NAME"), loc.Get("STATUS"), loc.Get("ASSIGNEE"),
		loc.Get("DUE")).Empty(loc.Get("No task."))
	err = paging.Fetch(ctx, opts.Options, o.listPages(p.Id, params),
		func(t api.ProjectsListedTaskOutput) error {
			r := row{
				number: t.Number, name: t.Name, project: t.Project, status: t.Status, assignee: t.Assignee,
				due: t.DueDate, completedAt: t.CompletedAt, archivedAt: t.ArchivedAt, closed: t.Closed,
			}
			return w.Add(t, number(t.Number), t.Name, o.state(ctx, st, r),
				o.personName(ctx, t.Project, t.Assignee), day(loc, t.DueDate))
		})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return w.Close(ctx)
}

// listPages fetches the pages of the tasks of project that params ask for.
func (o *opened) listPages(
	project uuid.UUID,
	params api.ProjectsIdTasksGetParams,
) func(ctx context.Context, rng string) (paging.Page[api.ProjectsListedTaskOutput], error) {
	return func(ctx context.Context, rng string) (paging.Page[api.ProjectsListedTaskOutput], error) {
		params.Range = &rng
		res, err := o.client().ProjectsIdTasksGetWithResponse(ctx, project, &params)
		if err != nil {
			return paging.Page[api.ProjectsListedTaskOutput]{}, err
		}
		return paging.Page[api.ProjectsListedTaskOutput]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	}
}

// listParams reads the filters of bp t ls.
func (o *opened) listParams(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	project uuid.UUID,
) (api.ProjectsIdTasksGetParams, error) {
	params := api.ProjectsIdTasksGetParams{XBusypeopleWorkspace: o.r.Workspace()}
	for _, f := range []func(context.Context, *app.State, *cli.Command, uuid.UUID, *api.ProjectsIdTasksGetParams) error{
		o.fieldFilters, o.sprintFilter, o.labelFilters, o.dayFilters, o.scopeFilters,
	} {
		if err := f(ctx, st, cmd, project, &params); err != nil {
			return params, err
		}
	}
	return params, nil
}

// fieldFilters reads --assignee, --status and --milestone.
func (o *opened) fieldFilters(
	ctx context.Context,
	_ *app.State,
	cmd *cli.Command,
	project uuid.UUID,
	params *api.ProjectsIdTasksGetParams,
) error {
	byFlag := map[string]scalarField{}
	for _, f := range o.scalarFields(project) {
		byFlag[f.flag] = f
	}
	targets := []struct {
		flag string
		ids  **[]uuid.UUID
		with **bool
	}{
		{flagAssignee, &params.Assignee, &params.Assigned},
		{flagStatus, &params.Status, &params.WithStatus},
		{flagMile, &params.Milestone, &params.WithMilestone},
	}
	for _, target := range targets {
		f := byFlag[target.flag]
		values, without := cutValue(cmd.StringSlice(target.flag), f.none)
		if without {
			*target.with = new(false)
		}
		if len(values) == 0 {
			continue
		}
		ids := make([]uuid.UUID, 0, len(values))
		for _, v := range values {
			id, err := f.id(ctx, v)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		*target.ids = &ids
	}
	return nil
}

// sprintFilter reads --sprint.
func (o *opened) sprintFilter(
	_ context.Context,
	st *app.State,
	cmd *cli.Command,
	_ uuid.UUID,
	params *api.ProjectsIdTasksGetParams,
) error {
	values, without := cutValue(cmd.StringSlice(flagSprint), valueNone)
	if without {
		params.WithSprint = new(false)
	}
	if len(values) == 0 {
		return nil
	}
	for _, v := range values {
		if _, ok := refs.TaskNumber(v); !ok && v != valueCurrent {
			return app.UsageError{Err: st.Locale.Errorf("--sprint takes a number, current or none")}
		}
	}
	params.Sprint = &values
	return nil
}

// labelFilters reads --label and --labels.
func (o *opened) labelFilters(
	ctx context.Context,
	_ *app.State,
	cmd *cli.Command,
	project uuid.UUID,
	params *api.ProjectsIdTasksGetParams,
) error {
	if values := cmd.StringSlice(flagLabel); len(values) > 0 {
		names := make([]string, 0, len(values))
		for _, v := range values {
			l, err := o.r.Label(ctx, project, v)
			if err != nil {
				return err
			}
			names = append(names, l.CategoryName+"::"+l.Name)
		}
		params.HasLabelValue = &names
	}
	if cmd.IsSet(flagLabels) {
		params.Labels = new(cmd.String(flagLabels))
	}
	return nil
}

// dayFilters reads --due-before and --due-after.
func (o *opened) dayFilters(
	_ context.Context,
	st *app.State,
	cmd *cli.Command,
	_ uuid.UUID,
	params *api.ProjectsIdTasksGetParams,
) error {
	var err error
	if cmd.IsSet(flagDueBefore) {
		if params.DueBefore, err = readDay(st, flagDueBefore, cmd.String(flagDueBefore), true); err != nil {
			return err
		}
	}
	if cmd.IsSet(flagDueAfter) {
		params.DueAfter, err = readDay(st, flagDueAfter, cmd.String(flagDueAfter), false)
	}
	return err
}

// scopeFilters reads --parent, --top-level, --completed and --archived.
func (o *opened) scopeFilters(
	ctx context.Context,
	_ *app.State,
	cmd *cli.Command,
	_ uuid.UUID,
	params *api.ProjectsIdTasksGetParams,
) error {
	if cmd.IsSet(flagParent) {
		parent, err := o.task(ctx, cmd.String(flagParent))
		if err != nil {
			return err
		}
		params.ParentTask = &parent.Id
	}
	for flag, param := range map[string]**bool{
		flagTopLevel: &params.TopLevelOnly, flagCompleted: &params.Completed, flagArchived: &params.Archived,
	} {
		if cmd.Bool(flag) {
			*param = new(true)
		}
	}
	return nil
}

func mineCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := []cli.Flag{
		&cli.StringFlag{
			Name:  refs.FlagProject,
			Usage: loc.Get("only the tasks of this `project`: its slug or id"),
		},
		&cli.StringFlag{Name: flagDueBefore, Usage: loc.Get("tasks due on or before this `day`")},
		&cli.BoolFlag{Name: flagCurrent, Usage: loc.Get("only the tasks of their project's current sprint")},
	}
	return complete.Set(&cli.Command{
		Name:  "mine",
		Usage: loc.Get("List my open tasks, across projects"),
		Description: loc.Get(
			"Overdue first, then by due date; then the tasks without one, those of their project's current sprint first.",
		),
		Flags:  append(flags, app.ListFlags(loc)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runMine(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)}})
}

// runMine is bp t mine.
func runMine(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return usage(st, cmd)
	}
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	params := api.ProjectsTasksMineGetParams{XBusypeopleWorkspace: o.r.Workspace()}
	if cmd.IsSet(flagDueBefore) {
		if params.DueBefore, err = readDay(st, flagDueBefore, cmd.String(flagDueBefore), true); err != nil {
			return err
		}
	}
	if cmd.Bool(flagCurrent) {
		params.Sprint = new(api.Current)
	}
	keep, fetch, err := o.projectFilter(ctx, cmd, opts.Options)
	if err != nil {
		return err
	}
	w := st.Printer.List(loc.Get("TASK"), loc.Get("NAME"), loc.Get("PROJECT"), loc.Get("STATUS"),
		loc.Get("DUE")).Empty(loc.Get("No task."))
	err = paging.Fetch(ctx, fetch,
		func(ctx context.Context, rng string) (paging.Page[api.ProjectsMyTaskOutput], error) {
			params.Range = &rng
			res, errList := o.client().ProjectsTasksMineGetWithResponse(ctx, &params)
			if errList != nil {
				return paging.Page[api.ProjectsMyTaskOutput]{}, errList
			}
			body, errList := paging.Raw(res.JSON200, res.Body) // 206 is not in the spec.
			if errList != nil {
				return paging.Page[api.ProjectsMyTaskOutput]{}, errList
			}
			return paging.Page[api.ProjectsMyTaskOutput]{
				Items:        body.List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(t api.ProjectsMyTaskOutput) error {
			if ok, errKeep := keep(t.Project.Id); !ok {
				return errKeep
			}
			r := row{number: t.Number, project: t.Project.Id, status: t.Status}
			return w.Add(t, number(t.Number), t.Name, t.Project.Slug, o.state(ctx, st, r), day(loc, t.DueDate))
		})
	if err != nil && !errors.Is(err, errEnough) {
		return st.APIError(o.ws, err)
	}
	return w.Close(ctx)
}

func searchCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := []cli.Flag{
		&cli.StringFlag{
			Name:  refs.FlagProject,
			Usage: loc.Get("only the tasks of this `project`: its slug or id"),
		},
		&cli.BoolFlag{Name: flagOpen, Usage: loc.Get("only the open tasks: neither done nor archived")},
	}
	return complete.Set(&cli.Command{
		Name:      "search",
		Usage:     loc.Get("Search the tasks of every project"),
		ArgsUsage: loc.Get("<words...>"),
		Description: loc.Get(
			"Finds the tasks whose name and description hold words starting with each word given, case and accents ignored; a number finds that task. Open tasks come first, then the done and archived ones.",
		),
		Flags: append(flags, app.ListFlags(loc)...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() == 0 {
				return usage(st, cmd)
			}
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			params := api.ProjectsTasksSearchGetParams{
				XBusypeopleWorkspace: o.r.Workspace(), Q: strings.Join(cmd.Args().Slice(), " "),
			}
			if cmd.Bool(flagOpen) {
				params.Open = new(true)
			}
			keep, fetch, err := o.projectFilter(ctx, cmd, opts.Options)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("TASK"), loc.Get("NAME"), loc.Get("PROJECT"), loc.Get("STATUS")).
				Empty(loc.Get("No task found."))
			err = paging.Fetch(ctx, fetch,
				func(ctx context.Context, rng string) (paging.Page[api.ProjectsFoundTaskOutput], error) {
					params.Range = &rng
					res, errList := o.client().ProjectsTasksSearchGetWithResponse(ctx, &params)
					if errList != nil {
						return paging.Page[api.ProjectsFoundTaskOutput]{}, errList
					}
					return paging.Page[api.ProjectsFoundTaskOutput]{
						Items:        paging.Body(res.JSON200, res.JSON206).List,
						ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
					}, nil
				},
				func(t api.ProjectsFoundTaskOutput) error {
					if ok, errKeep := keep(t.Project.Id); !ok {
						return errKeep
					}
					r := row{
						number: t.Number, project: t.Project.Id, status: t.Status,
						completedAt: t.CompletedAt, archivedAt: t.ArchivedAt, closed: t.Closed,
					}
					return w.Add(t, number(t.Number), t.Name, t.Project.Slug, o.state(ctx, st, r))
				})
			if err != nil && !errors.Is(err, errEnough) {
				return st.APIError(o.ws, err)
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)}})
}

// projectFilter reads the --project of mine and search, which the API
// can't filter on: keep tells whether to show a task of a project, or
// errEnough once --limit tasks are shown; fetch is the paging that gets
// them, every page when bp filters.
func (o *opened) projectFilter(
	ctx context.Context,
	cmd *cli.Command,
	opts paging.Options,
) (func(uuid.UUID) (bool, error), paging.Options, error) {
	if !cmd.IsSet(refs.FlagProject) {
		return func(uuid.UUID) (bool, error) { return true, nil }, opts, nil
	}
	p, err := o.r.Project(ctx, cmd.String(refs.FlagProject))
	if err != nil {
		return nil, opts, err
	}
	kept := 0
	keep := func(id uuid.UUID) (bool, error) {
		switch {
		case !opts.All && kept >= opts.Limit:
			return false, errEnough
		case id != p.Id:
			return false, nil
		}
		kept++
		return true, nil
	}
	return keep, paging.Options{All: true}, nil
}

// cutValue returns values without value, and whether it was there.
func cutValue(values []string, value string) ([]string, bool) {
	others := slices.DeleteFunc(slices.Clone(values), func(v string) bool { return v == value })
	return others, len(others) < len(values)
}

// mergeFlags merges completions of flags.
func mergeFlags(all ...map[string]complete.Func) map[string]complete.Func {
	out := map[string]complete.Func{}
	for _, m := range all {
		maps.Copy(out, m)
	}
	return out
}
