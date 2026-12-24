package tasks

import (
	"context"
	"slices"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// toggle is a change of state bp t makes to many tasks.
type toggle int

// The changes of state.
const (
	toggleDone toggle = iota
	toggleUndone
	toggleClose
	toggleReopen
	toggleArchive
	toggleUnarchive
)

// toggleCommand is bp t done, undone, close, reopen, archive or
// unarchive, of the tasks given.
func toggleCommand(st *app.State, kind toggle) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{ArgsUsage: loc.Get("<task...>")}
	subTasks := &cli.BoolFlag{Name: flagWithSubs, Usage: loc.Get("does the same to their open sub-tasks")}
	switch kind {
	case toggleDone:
		cmd.Name, cmd.Aliases, cmd.Usage = "done", []string{"complete"}, loc.Get("Mark tasks completed")
		cmd.Flags = []cli.Flag{subTasks}
	case toggleUndone:
		cmd.Name, cmd.Usage = "undone", loc.Get("Mark completed tasks not completed")
	case toggleClose:
		cmd.Name, cmd.Usage = "close", loc.Get("Close tasks: done without being completed")
		cmd.Flags = []cli.Flag{subTasks}
	case toggleReopen:
		cmd.Name, cmd.Usage = "reopen", loc.Get("Reopen closed tasks, in their status")
	case toggleArchive:
		cmd.Name, cmd.Usage = "archive", loc.Get("Archive tasks: they leave the lists")
	case toggleUnarchive:
		cmd.Name, cmd.Usage = "unarchive", loc.Get("Bring archived tasks back")
	}
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		if cmd.Args().Len() == 0 {
			return usage(st, cmd)
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		changed := make([]api.ProjectsTaskOutput, 0, cmd.Args().Len())
		for _, ref := range cmd.Args().Slice() {
			t, errTask := o.task(ctx, ref)
			if errTask != nil {
				return errTask
			}
			out, errSet := o.set(ctx, kind, t, cmd.Bool(flagWithSubs))
			if errSet != nil {
				return st.APIError(o.ws, errSet)
			}
			changed = append(changed, *out)
		}
		return st.Printer.Message(changed, toggled(st, kind, changed))
	}
	return complete.Set(cmd, complete.Spec{Rest: refs.CompleteTasks(st)})
}

// set makes the change of kind to t.
func (o *opened) set(
	ctx context.Context,
	kind toggle,
	t *api.ProjectsTaskOutput,
	withSubTasks bool,
) (*api.ProjectsTaskOutput, error) {
	ws := o.r.Workspace()
	switch kind {
	case toggleDone, toggleUndone:
		res, err := o.client().ProjectsIdTasksTaskIdCompletedPutWithResponse(ctx, t.Project, t.Id,
			&api.ProjectsIdTasksTaskIdCompletedPutParams{XBusypeopleWorkspace: ws},
			api.ProjectsPutTaskCompletedInput{Completed: kind == toggleDone, WithSubTasks: &withSubTasks})
		if err != nil {
			return nil, err
		}
		return res.JSON200, nil
	case toggleClose, toggleReopen:
		res, err := o.client().ProjectsIdTasksTaskIdClosedPutWithResponse(ctx, t.Project, t.Id,
			&api.ProjectsIdTasksTaskIdClosedPutParams{XBusypeopleWorkspace: ws},
			api.ProjectsPutTaskClosedInput{Closed: kind == toggleClose, WithSubTasks: &withSubTasks})
		if err != nil {
			return nil, err
		}
		return res.JSON200, nil
	case toggleArchive, toggleUnarchive:
	}
	res, err := o.client().ProjectsIdTasksTaskIdArchivedPutWithResponse(ctx, t.Project, t.Id,
		&api.ProjectsIdTasksTaskIdArchivedPutParams{XBusypeopleWorkspace: ws},
		api.ProjectsPutTaskArchivedInput{Archived: kind == toggleArchive})
	if err != nil {
		return nil, err
	}
	return res.JSON200, nil
}

// toggled says what a toggle did to tasks.
func toggled(st *app.State, kind toggle, tasks []api.ProjectsTaskOutput) string {
	loc, n, list := st.Locale, len(tasks), numbers(tasks)
	switch kind {
	case toggleDone:
		return loc.GetN("task %s completed", "tasks %s completed", n, list)
	case toggleUndone:
		return loc.GetN("task %s not completed anymore", "tasks %s not completed anymore", n, list)
	case toggleClose:
		return loc.GetN("task %s closed", "tasks %s closed", n, list)
	case toggleReopen:
		return loc.GetN("task %s reopened", "tasks %s reopened", n, list)
	case toggleArchive:
		return loc.GetN("task %s archived", "tasks %s archived", n, list)
	case toggleUnarchive:
	}
	return loc.GetN("task %s unarchived", "tasks %s unarchived", n, list)
}

func moveCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "move",
		Aliases:   []string{"mv"},
		Usage:     loc.Get("Move a task: in its column's order, to another status, or under another task"),
		ArgsUsage: loc.Get("<task>"),
		Description: loc.Get(
			"--after and --before place it next to a task, in that task's column or among its siblings; without them, it goes on top. A task moved under a parent leaves its milestone and sprint.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagAfter, Usage: loc.Get("puts it right after this `task`")},
			&cli.StringFlag{Name: flagBefore, Usage: loc.Get("puts it right before this `task`")},
			&cli.StringFlag{
				Name: flagStatus, Aliases: []string{"s"},
				Usage: loc.Get("moves it to this `status`: a name or an id; todo for none"),
			},
			&cli.StringFlag{
				Name: flagParent, Aliases: []string{"p"},
				Usage: loc.Get("makes it a sub-task of this `task`; none makes it a task of its own"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return usage(st, cmd)
			}
			if cmd.IsSet(flagAfter) && cmd.IsSet(flagBefore) {
				return app.UsageError{Err: loc.Errorf("give --after or --before, not both")}
			}
			if !cmd.IsSet(flagAfter) && !cmd.IsSet(flagBefore) && !cmd.IsSet(flagStatus) && !cmd.IsSet(flagParent) {
				return app.UsageError{Err: loc.Errorf("give --after, --before, --status or --parent")}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			t, err := o.task(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			body, err := o.positionBody(ctx, st, cmd, t)
			if err != nil {
				return err
			}
			data, err := jsonBody(body)
			if err != nil {
				return err
			}
			res, err := o.client().ProjectsIdTasksTaskIdPositionPutWithBodyWithResponse(ctx, t.Project, t.Id,
				&api.ProjectsIdTasksTaskIdPositionPutParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON, data)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(res.JSON200, loc.Get("task %s moved", number(t.Number)))
		},
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteTasks(st)},
		Flags: fieldCompletions(st, refs.TaskArg),
	})
}

// positionBody is the body of the position route for the flags of bp t
// move: only what changes, since null moves to todo or out of a parent.
func (o *opened) positionBody(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	t *api.ProjectsTaskOutput,
) (map[string]any, error) {
	body := map[string]any{}
	var anchor *api.ProjectsTaskOutput
	var err error
	switch {
	case cmd.IsSet(flagAfter):
		if anchor, err = o.task(ctx, cmd.String(flagAfter)); err != nil {
			return nil, err
		}
		body["after"] = anchor.Id.String()
	case cmd.IsSet(flagBefore):
		if anchor, err = o.task(ctx, cmd.String(flagBefore)); err != nil {
			return nil, err
		}
		previous, errPrevious := o.previous(ctx, st, t, anchor)
		if errPrevious != nil {
			return nil, errPrevious
		}
		body["after"] = previous
	}
	if anchor != nil {
		if anchor.Id == t.Id {
			return nil, app.UsageError{Err: st.Locale.Errorf("a task can't move next to itself")}
		}
		joinGroup(body, t, anchor)
	}
	return body, o.targetFields(ctx, cmd, t, body)
}

// targetFields sets the status and parent of --status and --parent in
// the body of bp t move.
func (o *opened) targetFields(
	ctx context.Context,
	cmd *cli.Command,
	t *api.ProjectsTaskOutput,
	body map[string]any,
) error {
	if cmd.IsSet(flagStatus) {
		body["status"] = nil
		if v := cmd.String(flagStatus); v != valueTodo {
			s, errStatus := o.r.Status(ctx, t.Project, v)
			if errStatus != nil {
				return errStatus
			}
			body["status"] = s.Id.String()
		}
	}
	if cmd.IsSet(flagParent) {
		body["parent_task"] = nil
		if v := cmd.String(flagParent); v != valueNone {
			parent, errParent := o.task(ctx, v)
			if errParent != nil {
				return errParent
			}
			body["parent_task"] = parent.Id.String()
		}
	}
	return nil
}

// previous is the task right before anchor in its column (or among its
// siblings), t left out: what the position route puts t after; nil when
// anchor is first.
func (o *opened) previous(
	ctx context.Context,
	st *app.State,
	t, anchor *api.ProjectsTaskOutput,
) (*string, error) {
	params := api.ProjectsIdTasksGetParams{
		XBusypeopleWorkspace: o.r.Workspace(), Completed: new(true),
		Order: new(api.ProjectsIdTasksGetParamsOrderPosition),
	}
	switch {
	case anchor.ParentTask != nil:
		params.ParentTask = anchor.ParentTask
	case anchor.Status != nil:
		params.TopLevelOnly, params.Status = new(true), &[]uuid.UUID{*anchor.Status}
	default:
		params.TopLevelOnly, params.WithStatus = new(true), new(false)
	}
	var group []uuid.UUID
	err := paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[api.ProjectsListedTaskOutput], error) {
			params.Range = &rng
			res, err := o.client().ProjectsIdTasksGetWithResponse(ctx, anchor.Project, &params)
			if err != nil {
				return paging.Page[api.ProjectsListedTaskOutput]{}, err
			}
			return paging.Page[api.ProjectsListedTaskOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(item api.ProjectsListedTaskOutput) error {
			if item.Id != t.Id {
				group = append(group, item.Id)
			}
			return nil
		})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	if i := slices.Index(group, anchor.Id); i > 0 {
		return new(group[i-1].String()), nil
	}
	return nil, nil
}

func deleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "delete",
		Aliases:   []string{"rm"},
		Usage:     loc.Get("Delete a task, with its sub-tasks"),
		ArgsUsage: loc.Get("<task>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 1 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			t, err := o.task(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			question := loc.Get("Delete the task %s %s?", number(t.Number), t.Name)
			if n := deref(t.SubTasksCount); n > 0 {
				question = loc.GetN("Delete the task %s %s and its %d sub-task?",
					"Delete the task %s %s and its %d sub-tasks?", int(n), number(t.Number), t.Name, n)
			}
			if err = st.Confirm(ctx, question); err != nil {
				return err
			}
			_, err = o.client().ProjectsIdTasksTaskIdDeleteWithResponse(ctx, t.Project, t.Id,
				&api.ProjectsIdTasksTaskIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Message(t, loc.Get("task %s deleted", number(t.Number)))
		},
	}, taskCompletion(st))
}

// joinGroup sets in body the parent and status that put t in the group
// of anchor: its siblings, or its column.
func joinGroup(body map[string]any, t, anchor *api.ProjectsTaskOutput) {
	if !sameID(anchor.ParentTask, t.ParentTask) {
		body["parent_task"] = idOrNil(anchor.ParentTask)
	}
	if anchor.ParentTask == nil && !sameID(anchor.Status, t.Status) {
		body["status"] = idOrNil(anchor.Status)
	}
}

// sameID tells whether two optional ids are the same.
func sameID(a, b *uuid.UUID) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// idOrNil is an optional id in a JSON body: its text, or null.
func idOrNil(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}
