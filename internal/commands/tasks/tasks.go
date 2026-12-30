// Package tasks is bp tasks (t): the tasks of the projects, listed,
// searched, shown, created, changed, done, closed, archived, moved and
// deleted.
package tasks

import (
	"context"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command returns bp tasks.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "tasks",
		Aliases: []string{"t"},
		Usage:   loc.Get("Manage the tasks of the projects"),
		Description: loc.Get(
			"A task is named by its number in the workspace, # optional: #124 or 124. Commands about a project's tasks take --project, else the default-project preference.",
		),
		Commands: []*cli.Command{
			listCommand(st),
			mineCommand(st),
			searchCommand(st),
			showCommand(st),
			createCommand(st),
			updateCommand(st),
			batchCommand(st),
			toggleCommand(st, toggleDone),
			toggleCommand(st, toggleUndone),
			toggleCommand(st, toggleClose),
			toggleCommand(st, toggleReopen),
			toggleCommand(st, toggleArchive),
			toggleCommand(st, toggleUnarchive),
			moveCommand(st),
			deleteCommand(st),
			commentsCommand(st),
			commentCommand(st),
			pagesCommand(st),
		},
	}
}

// The flags of bp t.
const (
	flagAssignee = "assignee"
	flagStatus   = "status"
	flagMile     = "milestone"
	flagSprint   = "sprint"
	flagLabel    = "label"
	flagDue      = "due"
	flagParent   = "parent"
	flagName     = "name"
	flagAddLabel = "add-label"
	flagRmLabel  = "rm-label"
	flagAfter    = "after"
	flagBefore   = "before"
	flagWithSubs = "with-sub-tasks"
)

// The names of subcommands.
const (
	verbList = "list"
	verbShow = "show"
)

// The values of flags that name no object.
const (
	valueNone    = "none"
	valueTodo    = "todo"
	valueCurrent = "current"
)

// opened is the session of a command.
type opened struct {
	ws *session.Workspace
	r  *refs.Resolver
	// names of the projects' statuses, people and milestones, by
	// project then id, read once.
	statuses, people, milestones map[uuid.UUID]map[uuid.UUID]string
}

// row is what the task lists show of a task.
type row struct {
	number      int64
	name        string
	project     uuid.UUID
	status      *uuid.UUID
	assignee    *uuid.UUID
	due         *time.Time
	completedAt *time.Time
	archivedAt  *time.Time
	closed      *bool
}

// open opens the session of the current workspace.
func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{
		ws: ws, r: refs.New(st, ws, c),
		statuses: map[uuid.UUID]map[uuid.UUID]string{}, people: map[uuid.UUID]map[uuid.UUID]string{},
		milestones: map[uuid.UUID]map[uuid.UUID]string{},
	}, nil
}

func (o *opened) client() *api.ClientWithResponses {
	return o.r.Client()
}

// task resolves a task reference.
func (o *opened) task(ctx context.Context, ref string) (*api.ProjectsTaskOutput, error) {
	return o.r.Task(ctx, ref)
}

// statusName is the name of a status of project; to do without one, its
// id when the statuses can't be read.
func (o *opened) statusName(ctx context.Context, st *app.State, project uuid.UUID, id *uuid.UUID) string {
	if id == nil {
		return st.Locale.Get("to do")
	}
	names, ok := o.statuses[project]
	if !ok {
		names = map[uuid.UUID]string{}
		res, err := o.client().ProjectsIdTaskStatusesGetWithResponse(ctx, project,
			&api.ProjectsIdTaskStatusesGetParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err == nil {
			for _, s := range res.JSON200.List {
				names[s.Id] = s.Name
			}
		}
		o.statuses[project] = names
	}
	if name, found := names[*id]; found {
		return name
	}
	return id.String()
}

// personName is the name of a member of project, - for nobody.
func (o *opened) personName(ctx context.Context, project uuid.UUID, id *uuid.UUID) string {
	if id == nil {
		return "-"
	}
	names, ok := o.people[project]
	if !ok {
		names = o.r.ProjectPeople(ctx, project)
		o.people[project] = names
	}
	if name, found := names[*id]; found {
		return name
	}
	return id.String()
}

// milestoneName is the name of a milestone of project, - for none.
func (o *opened) milestoneName(ctx context.Context, project uuid.UUID, id *uuid.UUID) string {
	if id == nil {
		return "-"
	}
	names, ok := o.milestones[project]
	if !ok {
		names = map[uuid.UUID]string{}
		res, err := o.client().ProjectsIdMilestonesGetWithResponse(ctx, project,
			&api.ProjectsIdMilestonesGetParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err == nil {
			for _, m := range res.JSON200.List {
				names[m.Id] = m.Name
			}
		}
		o.milestones[project] = names
	}
	if name, found := names[*id]; found {
		return name
	}
	return id.String()
}

// state is where a row stands: its status, or archived, closed or done.
func (o *opened) state(ctx context.Context, st *app.State, t row) string {
	switch {
	case t.archivedAt != nil:
		return st.Locale.Get("archived")
	case t.closed != nil && *t.closed:
		return st.Locale.Get("closed")
	case t.completedAt != nil:
		return st.Locale.Get("done")
	}
	return o.statusName(ctx, st, t.project, t.status)
}

// number is a task's number as people write it: #124.
func number(n int64) string {
	return "#" + strconv.FormatInt(n, 10)
}

// numbers lists tasks' numbers: #1, #2.
func numbers(tasks []api.ProjectsTaskOutput) string {
	out := make([]string, len(tasks))
	for i, t := range tasks {
		out[i] = number(t.Number)
	}
	return strings.Join(out, ", ")
}

// day is the local day of t, - without one.
func day(loc i18n.Locale, t *time.Time) string {
	if t == nil {
		return "-"
	}
	return i18n.Day(loc, t.Local())
}

// printMarkdown prints markdown, with the pictures of the workspace's
// files drawn in the interactive mode; raw in JSON.
func (o *opened) printMarkdown(ctx context.Context, st *app.State, raw any, markdown string) error {
	return st.Printer.MarkdownPictures(ctx, raw, markdown, refs.PicturePrefixes, o.r.Picture)
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// taskCompletion completes the tasks of the arguments, and --project.
func taskCompletion(st *app.State) complete.Spec {
	return complete.Spec{
		Args:  []complete.Func{refs.CompleteTasks(st)},
		Rest:  refs.CompleteTasks(st),
		Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)},
	}
}

// projectFlag is --project, read by refs.ProjectOf.
func projectFlag(st *app.State) cli.Flag {
	return &cli.StringFlag{
		Name:  refs.FlagProject,
		Usage: st.Locale.Get("the `project`: its slug or id; the default-project preference otherwise"),
	}
}
