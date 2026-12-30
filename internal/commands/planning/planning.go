// Package planning is bp milestones (ms) and bp sprints (sp): how a
// project's tasks are planned, by goal and by period.
package planning

import (
	"context"
	"fmt"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// shownTasks is how many tasks show and sprint show list.
const shownTasks = 20

// The names of subcommands and their aliases.
const (
	verbList = "list"
	verbShow = "show"
	verbRm   = "rm"
)

// opened is the session and project of a command.
type opened struct {
	ws      *session.Workspace
	r       *refs.Resolver
	project *api.ProjectsProjectOutput
}

// shownTask is a task of show, in JSON.
type shownTask struct {
	Number   int64      `json:"number"`
	Name     string     `json:"name"`
	Status   string     `json:"status"`
	Assignee string     `json:"assignee,omitempty"`
	Done     bool       `json:"done"`
	Due      *time.Time `json:"due_date,omitempty"`
}

// projectFlag is --project, read by refs.ProjectOf.
func projectFlag(st *app.State) cli.Flag {
	return &cli.StringFlag{
		Name:  refs.FlagProject,
		Usage: st.Locale.Get("the `project`: its slug or id; the default-project preference otherwise"),
	}
}

// open opens the session and resolves the project of cmd.
func open(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, error) {
	ref, err := refs.ProjectOf(st, cmd)
	if err != nil {
		return nil, err
	}
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	r := refs.New(st, ws, c)
	p, err := r.Project(ctx, ref)
	if err != nil {
		return nil, err
	}
	return &opened{ws: ws, r: r, project: p}, nil
}

func (o *opened) params() api.ProjectsIdTasksGetParams {
	return api.ProjectsIdTasksGetParams{XBusypeopleWorkspace: o.r.Workspace(), Completed: new(true)}
}

// tasks returns the first shownTasks tasks of params, by due date, and
// how many there are.
func (o *opened) tasks(
	ctx context.Context,
	st *app.State,
	params api.ProjectsIdTasksGetParams,
) ([]shownTask, int, error) {
	statuses := map[uuid.UUID]string{}
	res, err := o.r.Client().ProjectsIdTaskStatusesGetWithResponse(
		ctx, o.project.Id, &api.ProjectsIdTaskStatusesGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, 0, st.APIError(o.ws, err)
	}
	for _, s := range res.JSON200.List {
		statuses[s.Id] = s.Name
	}
	var people map[uuid.UUID]string
	var out []shownTask
	total := 0
	params.Order = new(api.ProjectsIdTasksGetParamsOrderDueDate)
	err = paging.Fetch(ctx, paging.Options{Limit: shownTasks},
		func(ctx context.Context, rng string) (paging.Page[api.ProjectsListedTaskOutput], error) {
			p := params
			p.Range = &rng
			list, errList := o.r.Client().ProjectsIdTasksGetWithResponse(ctx, o.project.Id, &p)
			if errList != nil {
				return paging.Page[api.ProjectsListedTaskOutput]{}, errList
			}
			header := list.HTTPResponse.Header.Get("Content-Range")
			total = len(paging.Body(list.JSON200, list.JSON206).List)
			if cr, ok := paging.ParseContentRange(header); ok && cr.Total > 0 {
				total = cr.Total
			}
			return paging.Page[api.ProjectsListedTaskOutput]{
				Items: paging.Body(list.JSON200, list.JSON206).List, ContentRange: header,
			}, nil
		},
		func(t api.ProjectsListedTaskOutput) error {
			s := shownTask{Number: t.Number, Name: t.Name, Done: t.CompletedAt != nil, Due: t.DueDate}
			s.Status = st.Locale.Get("to do")
			if t.Status != nil {
				s.Status = statuses[*t.Status]
			}
			if t.Assignee != nil {
				if people == nil {
					people = o.r.ProjectPeople(ctx, o.project.Id)
				}
				s.Assignee = people[*t.Assignee]
			}
			out = append(out, s)
			return nil
		})
	if err != nil {
		return nil, 0, st.APIError(o.ws, err)
	}
	return out, total, nil
}

// taskLines describes tasks, one per line: number, name, status,
// assignee, done; and a last line naming the command that lists them all
// when there are more.
func taskLines(st *app.State, tasks []shownTask, total int, more string) string {
	if len(tasks) == 0 {
		return "-"
	}
	lines := make([]string, 0, len(tasks)+1)
	for _, t := range tasks {
		parts := []string{fmt.Sprintf("#%d %s", t.Number, t.Name), t.Status}
		if t.Assignee != "" {
			parts = append(parts, t.Assignee)
		}
		if t.Done {
			parts = append(parts, st.Locale.Get("done"))
		}
		lines = append(lines, strings.Join(parts, " · "))
	}
	if total > len(tasks) {
		lines = append(lines, st.Locale.Get("… %d more: %s", total-len(tasks), more))
	}
	return strings.Join(lines, "\n")
}

// day is the local day of t, - without one.
func day(loc i18n.Locale, t *time.Time) string {
	if t == nil {
		return "-"
	}
	return i18n.Day(loc, t.Local())
}
