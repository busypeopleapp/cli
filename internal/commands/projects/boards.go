package projects

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/kanban"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/tui"
)

// The flags of bp p boards create and update.
const (
	flagShared    = "shared"
	flagStatus    = "status"
	flagTodo      = "todo"
	flagCompleted = "completed"
	flagAssignee  = "assignee"
	flagMilestone = "milestone"
	flagSprint    = "sprint"
	flagLabels    = "labels"
	sprintCurrent = "current"
)

func boardsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "boards",
		Aliases: []string{"b"},
		Usage:   loc.Get("Manage the boards of a project, and show them as a kanban"),
		Description: loc.Get(
			"A board is a kanban of the project's tasks: Todo (tasks without a status), its status columns, then Completed, with filters on assignees, milestones, sprints and labels. Boards are mine, or shared with every member by an admin. A board is named by its slug, name or id.",
		),
		Commands: []*cli.Command{
			boardsListCommand(st),
			boardShowCommand(st),
			boardCreateCommand(st),
			boardUpdateCommand(st),
			boardDeleteCommand(st),
		},
	}
}

func boardsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbList,
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List my boards and the shared boards of a project"),
		ArgsUsage: loc.Get("<project>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			statuses, err := projectStatuses(ctx, st, ws, r, p.Id)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("SLUG"), loc.Get("NAME"), loc.Get("SHARED"), loc.Get("COLUMNS"),
				loc.Get("FILTERS")).Empty(loc.Get("No board: bp p boards show shows every task."))
			err = paging.Fetch(ctx, paging.Options{All: true}, boardsPage(r, p.Id),
				func(b api.ProjectsBoardOutput) error {
					return w.Add(b, b.Slug, b.Name, yesNo(st, b.Shared), boardColumns(st, statuses, &b),
						boardFilters(st, &b))
				})
			if err != nil {
				return st.APIError(ws, err)
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

func boardShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbShow,
		Usage:     loc.Get("Show a board as a kanban: move cards with keys"),
		ArgsUsage: loc.Get("<project> [board]"),
		Description: loc.Get(
			"Without a board, shows every open task of the project, Todo then every status then Completed. In interactive mode, the arrows select a card, Shift with them (or H, J, K, L) moves it to the next column or up and down its own, 1 to 9 move it to that column, Enter shows it, m shows more, r reloads. Otherwise, lists the cards column by column, --limit of each.",
		),
		Flags: app.ListFlags(loc),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			if n := cmd.Args().Len(); n < 1 || n > 2 {
				return usage(st, cmd)
			}
			ws, r, err := open(ctx, st)
			if err != nil {
				return err
			}
			p, err := r.Project(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			b, err := openBoard(ctx, st, ws, r, p, cmd.Args().Get(1))
			if err != nil {
				return err
			}
			if env, ok := st.Printer.Views(); ok {
				b.opts.People = r.ProjectPeople(ctx, p.Id)
				_, err = env.Run(ctx, kanban.New(ctx, env, b.store, b.opts))
				return err
			}
			return listCards(ctx, st, ws, b, opts)
		},
	}, complete.Spec{Args: []complete.Func{
		refs.CompleteProjects(st),
		refs.CompleteBoards(st, refs.FirstArg),
	}})
}

func boardCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbCreate,
		Aliases:   []string{verbAdd},
		Usage:     loc.Get("Create a board"),
		ArgsUsage: loc.Get("<project> <name>"),
		Description: loc.Get(
			"Without --status, the board has a column for every status. --shared shows it to every member of the project: project admins only.",
		),
		Flags: boardFlags(st, false),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Project"), Required: true, Complete: refs.CompleteProjects(st)},
				app.Field{Title: loc.Get("Name"), Required: true},
				app.Field{Title: loc.Get("Who sees it"), Flag: flagShared, Choices: []tui.Option[string]{
					{Label: loc.Get("only me"), Value: "false"},
					{Label: loc.Get("every member of the project"), Value: "true"},
				}},
			)
			if err != nil {
				return err
			}
			ws, r, p, err := openProjectOf(ctx, st, cmd, args, 2)
			if err != nil {
				return err
			}
			var s boardSettings
			if err = s.read(ctx, st, r, p, cmd); err != nil {
				return err
			}
			body := api.ProjectsPostBoardInput{
				Name: args[1], Shared: s.shared, Statuses: s.statuses, Assignees: s.assignees,
				Milestones: s.milestones, Sprints: s.sprints, CurrentSprint: s.current, Labels: s.labels,
				IncludeArchived: s.archived, IncludeCompleted: s.completed, IncludeTodo: s.todo,
			}
			res, err := r.Client().ProjectsIdBoardsPostWithResponse(
				ctx, p.Id, &api.ProjectsIdBoardsPostParams{XBusypeopleWorkspace: r.Workspace()}, body)
			if err != nil {
				return st.APIError(ws, err)
			}
			b := res.JSON201
			return st.Printer.Message(b, loc.Get("board %s created (%s)", b.Name, b.Slug))
		},
	}, boardCompletion(st))
}

func boardUpdateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "update",
		Aliases:   []string{"edit"},
		Usage:     loc.Get("Change a board"),
		ArgsUsage: loc.Get("<project> <board>"),
		Description: loc.Get(
			"Only the flags given change; a list flag replaces the list, none empties it (every status for --status). The owner of the board changes it, and project admins.",
		),
		Flags: boardFlags(st, true),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 2)
			if err != nil {
				return err
			}
			var s boardSettings
			if err = s.read(ctx, st, r, p, cmd); err != nil {
				return err
			}
			body := api.ProjectsPatchBoardInput{
				Shared: s.shared, Statuses: s.statuses, Assignees: s.assignees, Milestones: s.milestones,
				Sprints: s.sprints, CurrentSprint: s.current, Labels: s.labels, IncludeArchived: s.archived,
				IncludeCompleted: s.completed, IncludeTodo: s.todo,
			}
			if cmd.IsSet(flagName) {
				body.Name, s.changed = new(cmd.String(flagName)), true
			}
			if cmd.IsSet(flagSlug) {
				body.Slug, s.changed = new(cmd.String(flagSlug)), true
			}
			if !s.changed {
				return app.UsageError{
					Err: loc.Errorf("nothing to change: give one of the flags of bp p boards update --help"),
				}
			}
			b, err := r.Board(ctx, p.Id, cmd.Args().Get(1))
			if err != nil {
				return err
			}
			res, err := r.Client().ProjectsIdBoardsBoardIdPatchWithResponse(
				ctx, p.Id, b.Id, &api.ProjectsIdBoardsBoardIdPatchParams{XBusypeopleWorkspace: r.Workspace()}, body)
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("board %s changed", res.JSON200.Name))
		},
	}, boardCompletion(st))
}

func boardDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "delete",
		Aliases:   []string{verbRm},
		Usage:     loc.Get("Delete a board; its tasks stay"),
		ArgsUsage: loc.Get("<project> <board>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 2)
			if err != nil {
				return err
			}
			b, err := r.Board(ctx, p.Id, cmd.Args().Get(1))
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, loc.Get("Delete the board %s? Its tasks stay.", b.Name)); err != nil {
				return err
			}
			_, err = r.Client().ProjectsIdBoardsBoardIdDeleteWithResponse(
				ctx, p.Id, b.Id, &api.ProjectsIdBoardsBoardIdDeleteParams{XBusypeopleWorkspace: r.Workspace()})
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(b, loc.Get("board %s deleted", b.Name))
		},
	}, complete.Spec{Args: []complete.Func{
		refs.CompleteProjects(st),
		refs.CompleteBoards(st, refs.FirstArg),
	}})
}

// boardStore loads a board's columns and saves its moves through the API.
type boardStore struct {
	r       *refs.Resolver
	project uuid.UUID
	filters kanban.Filters
}

// Load returns the first limit tasks of a column.
func (s boardStore) Load(ctx context.Context, column string, limit int) ([]kanban.Task, bool, error) {
	params := s.filters.Params(s.r.Workspace(), column, limit)
	res, err := s.r.Client().ProjectsIdTasksGetWithResponse(ctx, s.project, &params)
	if err != nil {
		return nil, false, err
	}
	tasks := paging.Body(res.JSON200, res.JSON206).List
	return tasks[:min(limit, len(tasks))], len(tasks) > limit, nil
}

// Move completes the task for a move to Completed, else moves it.
func (s boardStore) Move(ctx context.Context, m kanban.Move) error {
	if m.To == kanban.CompletedColumn {
		body := api.ProjectsPutTaskCompletedInput{Completed: true}
		if m.WithSubTasks {
			body.WithSubTasks = new(true)
		}
		_, err := s.r.Client().ProjectsIdTasksTaskIdCompletedPutWithResponse(ctx, s.project, m.Task.Id,
			&api.ProjectsIdTasksTaskIdCompletedPutParams{XBusypeopleWorkspace: s.r.Workspace()}, body)
		return err
	}
	data, err := json.Marshal(kanban.PositionBody(m))
	if err != nil {
		return err
	}
	_, err = s.r.Client().ProjectsIdTasksTaskIdPositionPutWithBodyWithResponse(ctx, s.project, m.Task.Id,
		&api.ProjectsIdTasksTaskIdPositionPutParams{XBusypeopleWorkspace: s.r.Workspace()},
		"application/json", bytes.NewReader(data))
	return err
}

// openedBoard is a board ready to show.
type openedBoard struct {
	store boardStore
	opts  kanban.Options
}

// boardCard is a card of bp p boards show in plain and JSON modes: a task
// and its column.
type boardCard struct {
	kanban.Task

	Column string `json:"column"`
}

// boardSettings are the flags of bp p boards create and update, nil when
// not given.
type boardSettings struct {
	shared, todo, completed, archived, current *bool
	statuses, assignees, milestones            *[]uuid.UUID
	sprints                                    *[]int32
	labels                                     *string
	changed                                    bool
}

// openBoard reads the board of p that ref names, or the board of every
// task without one.
func openBoard(
	ctx context.Context, st *app.State, ws *session.Workspace, r *refs.Resolver, p *api.ProjectsProjectOutput,
	ref string,
) (*openedBoard, error) {
	loc := st.Locale
	statuses, err := projectStatuses(ctx, st, ws, r, p.Id)
	if err != nil {
		return nil, err
	}
	todo, completed := loc.Get("Todo"), loc.Get("Completed")
	out := &openedBoard{store: boardStore{r: r, project: p.Id}}
	out.opts.Statuses = statuses
	if ref == "" {
		out.opts.Title = loc.Get("%s: every task", p.Name)
		out.opts.Columns = kanban.Columns(statuses, nil, true, true, todo, completed)
		return out, nil
	}
	b, err := r.Board(ctx, p.Id, ref)
	if err != nil {
		return nil, err
	}
	out.opts.Title = loc.Get("%s: %s", p.Name, b.Name)
	out.opts.Columns = kanban.Columns(statuses, b.Statuses, b.IncludeTodo, b.IncludeCompleted, todo, completed)
	out.store.filters = kanban.FiltersOf(b)
	return out, nil
}

// listCards lists a board's cards, column by column, opts.Limit of each.
func listCards(ctx context.Context, st *app.State, ws *session.Workspace, b *openedBoard, opts app.ListOptions) error {
	loc := st.Locale
	people := map[uuid.UUID]string{}
	w := st.Printer.List(loc.Get("COLUMN"), loc.Get("TASK"), loc.Get("NAME"), loc.Get("ASSIGNEE"), loc.Get("DUE")).
		Empty(loc.Get("No task on this board."))
	for _, c := range b.opts.Columns {
		err := paging.Fetch(ctx, opts.Options,
			func(ctx context.Context, rng string) (paging.Page[kanban.Task], error) {
				params := b.store.filters.Params(b.store.r.Workspace(), c.ID, 0)
				params.Range = &rng
				res, err := b.store.r.Client().ProjectsIdTasksGetWithResponse(ctx, b.store.project, &params)
				if err != nil {
					return paging.Page[kanban.Task]{}, err
				}
				return paging.Page[kanban.Task]{
					Items:        paging.Body(res.JSON200, res.JSON206).List,
					ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
				}, nil
			},
			func(t kanban.Task) error {
				if t.Assignee != nil && len(people) == 0 {
					people = b.store.r.ProjectPeople(ctx, b.store.project)
				}
				return w.Add(boardCard{Task: t, Column: c.Name}, c.Name, "#"+strconv.FormatInt(t.Number, 10), t.Name,
					assigneeName(people, t.Assignee), date(loc, t.DueDate))
			})
		if err != nil {
			return st.APIError(ws, err)
		}
	}
	return w.Close(ctx)
}

func boardFlags(st *app.State, update bool) []cli.Flag {
	loc := st.Locale
	var flags []cli.Flag
	if update {
		flags = append(flags,
			&cli.StringFlag{Name: flagName, Usage: loc.Get("its new `name`")},
			&cli.StringFlag{Name: flagSlug, Usage: loc.Get("its new `slug`, unique in the project")},
		)
	}
	return append(
		flags,
		&cli.BoolFlag{Name: flagShared, Usage: loc.Get("shows it to every member of the project")},
		&cli.StringSliceFlag{
			Name:  flagStatus,
			Usage: loc.Get("a `status` column, repeatable, in order; every status without"),
		},
		&cli.BoolFlag{
			Name:  flagTodo,
			Value: true,
			Usage: loc.Get("shows the Todo column first (--todo=false hides it)"),
		},
		&cli.BoolFlag{Name: flagCompleted, Usage: loc.Get("shows the Completed column last")},
		&cli.BoolFlag{Name: flagArchived, Usage: loc.Get("shows archived tasks too")},
		&cli.StringSliceFlag{
			Name:  flagAssignee,
			Usage: loc.Get("only the tasks of this `member`, repeatable"),
		},
		&cli.StringSliceFlag{
			Name:  flagMilestone,
			Usage: loc.Get("only the tasks of this `milestone`, repeatable"),
		},
		&cli.StringSliceFlag{
			Name:  flagSprint,
			Usage: loc.Get("only the tasks of this `sprint`: a number, repeatable, or current"),
		},
		&cli.StringFlag{
			Name:  flagLabels,
			Usage: loc.Get("only the tasks matching this label `filter`: priority::high and not area::api"),
		},
	)
}

func boardCompletion(st *app.State) complete.Spec {
	return complete.Spec{
		Args: []complete.Func{refs.CompleteProjects(st), refs.CompleteBoards(st, refs.FirstArg)},
		Flags: map[string]complete.Func{
			flagStatus:    refs.CompleteStatuses(st, refs.FirstArg),
			flagAssignee:  refs.CompleteMembers(st),
			flagMilestone: refs.CompleteMilestones(st, refs.FirstArg),
			flagSprint:    refs.CompleteSprints(st, refs.FirstArg),
			flagLabels:    refs.CompleteLabels(st, refs.FirstArg),
		},
	}
}

// read reads the flags of cmd, resolving the statuses, members and
// milestones of p.
func (s *boardSettings) read(
	ctx context.Context, st *app.State, r *refs.Resolver, p *api.ProjectsProjectOutput, cmd *cli.Command,
) error {
	bools := []struct {
		flag string
		to   **bool
	}{
		{flagShared, &s.shared}, {flagTodo, &s.todo}, {flagCompleted, &s.completed}, {flagArchived, &s.archived},
	}
	for _, b := range bools {
		if cmd.IsSet(b.flag) {
			*b.to, s.changed = new(cmd.Bool(b.flag)), true
		}
	}
	if cmd.IsSet(flagLabels) {
		s.labels, s.changed = new(cmd.String(flagLabels)), true
	}
	var err error
	if s.statuses, err = s.ids(cmd, flagStatus, func(ref string) (uuid.UUID, error) {
		status, errStatus := r.Status(ctx, p.Id, ref)
		if errStatus != nil {
			return uuid.Nil, errStatus
		}
		return status.Id, nil
	}); err != nil {
		return err
	}
	if s.assignees, err = s.ids(cmd, flagAssignee, func(ref string) (uuid.UUID, error) {
		m, errMember := r.Member(ctx, ref)
		if errMember != nil {
			return uuid.Nil, errMember
		}
		return m.ID, nil
	}); err != nil {
		return err
	}
	if s.milestones, err = s.ids(cmd, flagMilestone, func(ref string) (uuid.UUID, error) {
		m, errMilestone := r.Milestone(ctx, p.Id, ref)
		if errMilestone != nil {
			return uuid.Nil, errMilestone
		}
		return m.Id, nil
	}); err != nil {
		return err
	}
	return s.readSprints(st, cmd)
}

// ids resolves the values of a list flag, none for an empty list; nil
// when the flag isn't given.
func (s *boardSettings) ids(
	cmd *cli.Command, flag string, resolve func(ref string) (uuid.UUID, error),
) (*[]uuid.UUID, error) {
	if !cmd.IsSet(flag) {
		return nil, nil
	}
	s.changed = true
	ids := []uuid.UUID{}
	for _, ref := range cmd.StringSlice(flag) {
		if ref == groupNone {
			continue
		}
		id, err := resolve(ref)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return &ids, nil
}

// readSprints reads --sprint: numbers, current or none.
func (s *boardSettings) readSprints(st *app.State, cmd *cli.Command) error {
	if !cmd.IsSet(flagSprint) {
		return nil
	}
	s.changed = true
	numbers := []int32{}
	current := false
	for _, ref := range cmd.StringSlice(flagSprint) {
		switch ref {
		case groupNone:
		case sprintCurrent:
			current = true
		default:
			n, err := strconv.ParseInt(strings.TrimPrefix(ref, "#"), 10, 32)
			if err != nil || n < 1 {
				return app.UsageError{Err: st.Locale.Errorf("--sprint takes sprint numbers, current or none")}
			}
			numbers = append(numbers, int32(n))
		}
	}
	if current && len(numbers) > 0 {
		return app.UsageError{Err: st.Locale.Errorf("--sprint takes either current or sprint numbers")}
	}
	s.sprints, s.current = &numbers, &current
	return nil
}

// boardsPage is a page of a project's boards.
func boardsPage(
	r *refs.Resolver, project uuid.UUID,
) func(ctx context.Context, rng string) (paging.Page[api.ProjectsBoardOutput], error) {
	return func(ctx context.Context, rng string) (paging.Page[api.ProjectsBoardOutput], error) {
		res, err := r.Client().ProjectsIdBoardsGetWithResponse(ctx, project, &api.ProjectsIdBoardsGetParams{
			XBusypeopleWorkspace: r.Workspace(), Range: &rng,
		})
		if err != nil {
			return paging.Page[api.ProjectsBoardOutput]{}, err
		}
		return paging.Page[api.ProjectsBoardOutput]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	}
}

// projectStatuses returns the task statuses of a project.
func projectStatuses(
	ctx context.Context, st *app.State, ws *session.Workspace, r *refs.Resolver, project uuid.UUID,
) ([]kanban.Status, error) {
	res, err := r.Client().ProjectsIdTaskStatusesGetWithResponse(
		ctx, project, &api.ProjectsIdTaskStatusesGetParams{XBusypeopleWorkspace: r.Workspace()})
	if err != nil {
		return nil, st.APIError(ws, err)
	}
	return res.JSON200.List, nil
}

// boardColumns names the columns of a board.
func boardColumns(st *app.State, statuses []kanban.Status, b *api.ProjectsBoardOutput) string {
	loc := st.Locale
	cols := kanban.Columns(
		statuses,
		b.Statuses,
		b.IncludeTodo,
		b.IncludeCompleted,
		loc.Get("Todo"),
		loc.Get("Completed"),
	)
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = c.Name
	}
	return strings.Join(names, ", ")
}

// boardFilters describes the filters of a board, - for none.
func boardFilters(st *app.State, b *api.ProjectsBoardOutput) string {
	loc := st.Locale
	var parts []string
	if n := len(b.Assignees); n > 0 {
		parts = append(parts, loc.GetN("%d assignee", "%d assignees", n, n))
	}
	if n := len(b.Milestones); n > 0 {
		parts = append(parts, loc.GetN("%d milestone", "%d milestones", n, n))
	}
	switch {
	case b.CurrentSprint:
		parts = append(parts, loc.Get("current sprint"))
	case len(b.Sprints) > 0:
		numbers := make([]string, len(b.Sprints))
		for i, n := range b.Sprints {
			numbers[i] = strconv.FormatInt(n, 10)
		}
		parts = append(parts, loc.Get("sprints %s", strings.Join(numbers, ", ")))
	}
	if b.Labels != "" {
		parts = append(parts, b.Labels)
	}
	if b.IncludeArchived {
		parts = append(parts, loc.Get("archived too"))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, "; ")
}

// assigneeName names an assignee, - for none.
func assigneeName(people map[uuid.UUID]string, id *uuid.UUID) string {
	if id == nil {
		return "-"
	}
	if name := people[*id]; name != "" {
		return name
	}
	return id.String()
}
