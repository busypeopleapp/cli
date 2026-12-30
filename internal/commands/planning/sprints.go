package planning

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// The flags and values of bp sp.
const (
	flagUpcoming    = "upcoming"
	sprintCurrent   = "current"
	defaultUpcoming = 3
	maxUpcoming     = 52
)

// Sprints returns bp sprints.
func Sprints(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "sprints",
		Aliases: []string{"sp"},
		Usage:   loc.Get("Show and close the sprints of a project"),
		Description: loc.Get(
			"Sprints are periods of the same length, numbered from 1, that follow each other from the project's sprint settings (bp p update --sprints). A sprint is named by its number, or current, in the project of --project or the default-project preference.",
		),
		Commands: []*cli.Command{sprintsListCommand(st), sprintShowCommand(st), sprintCloseCommand(st)},
	}
}

// sprintShown is bp sp show in JSON.
type sprintShown struct {
	api.ProjectsSprintOutput

	Tasks []shownTask `json:"tasks"`
}

func sprintsListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the sprints, oldest first, up to a few after the current one"),
		Flags: []cli.Flag{
			projectFlag(st),
			&cli.IntFlag{
				Name:  flagUpcoming,
				Value: defaultUpcoming,
				Usage: loc.Get("how many sprints after the current one to show, up to 52"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 0 {
				return usage(st, cmd)
			}
			upcoming := cmd.Int(flagUpcoming)
			if upcoming < 0 || upcoming > maxUpcoming {
				return app.UsageError{Err: loc.Errorf("--upcoming takes a number from 0 to 52")}
			}
			o, err := open(ctx, st, cmd)
			if err != nil {
				return err
			}
			w := st.Printer.List(loc.Get("SPRINT"), loc.Get("FROM"), loc.Get("TO"), loc.Get("DONE"), loc.Get("STATE")).
				Empty(loc.Get("No sprint: sprints are off in this project."))
			err = paging.Fetch(ctx, paging.Options{All: true},
				func(ctx context.Context, rng string) (paging.Page[api.ProjectsSprintOutput], error) {
					res, errList := o.r.Client().ProjectsIdSprintsGetWithResponse(ctx, o.project.Id,
						&api.ProjectsIdSprintsGetParams{
							XBusypeopleWorkspace: o.r.Workspace(), Upcoming: new(int32(upcoming)), Range: &rng,
						})
					if errList != nil {
						return paging.Page[api.ProjectsSprintOutput]{}, errList
					}
					return paging.Page[api.ProjectsSprintOutput]{
						Items:        paging.Body(res.JSON200, res.JSON206).List,
						ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
					}, nil
				},
				func(s api.ProjectsSprintOutput) error {
					return w.Add(
						s,
						strconv.FormatInt(s.Number, 10),
						i18n.ISODay(loc, s.StartDate),
						i18n.ISODay(loc, s.EndDate),
						progress(s),
						sprintState(st, s),
					)
				})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)}})
}

func sprintShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbShow,
		Usage:     loc.Get("Show a sprint and its tasks; the current one by default"),
		ArgsUsage: loc.Get("[sprint|current]"),
		Flags:     []cli.Flag{projectFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 1 {
				return usage(st, cmd)
			}
			ref := cmd.Args().First()
			if ref == "" {
				ref = sprintCurrent
			}
			if n, err := strconv.ParseInt(strings.TrimPrefix(ref, "#"), 10, 64); err == nil && n > 0 {
				ref = strconv.FormatInt(n, 10)
			} else if ref != sprintCurrent {
				return app.UsageError{Err: loc.Errorf("give a sprint number, or current")}
			}
			o, err := open(ctx, st, cmd)
			if err != nil {
				return err
			}
			s, err := o.sprint(ctx, st, ref)
			if err != nil {
				return err
			}
			params := o.params()
			params.Sprint = &[]string{strconv.FormatInt(s.Number, 10)}
			tasks, total, err := o.tasks(ctx, st, params)
			if err != nil {
				return err
			}
			fields := []output.Field{
				{Label: loc.Get("Sprint"), Value: strconv.FormatInt(s.Number, 10)},
				{Label: loc.Get("Project"), Value: o.project.Slug},
				{
					Label: loc.Get("Days"),
					Value: loc.Get("%s to %s", i18n.ISODay(loc, s.StartDate), i18n.ISODay(loc, s.EndDate)),
				},
				{Label: loc.Get("State"), Value: sprintState(st, *s)},
				{Label: loc.Get("Done"), Value: progress(*s)},
				{Label: loc.Get("Tasks"), Value: taskLines(st, tasks, total,
					fmt.Sprintf("bp t ls --sprint %d", s.Number))},
			}
			return st.Printer.Object(sprintShown{ProjectsSprintOutput: *s, Tasks: tasks}, fields)
		},
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteSprints(st)},
		Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)},
	})
}

func sprintCloseCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  "close",
		Usage: loc.Get("Close the current sprint: its open tasks move to the next one, which becomes current"),
		Flags: []cli.Flag{projectFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 0 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st, cmd)
			if err != nil {
				return err
			}
			s, err := o.sprint(ctx, st, sprintCurrent)
			if err != nil {
				return err
			}
			openTasks := s.TasksCount - s.DoneTasksCount
			question := loc.GetN(
				"Close sprint %d? Its %d open task moves to sprint %d.",
				"Close sprint %d? Its %d open tasks move to sprint %d.",
				int(openTasks), s.Number, openTasks, s.Number+1,
			)
			if err = st.Confirm(ctx, question); err != nil {
				return err
			}
			res, err := o.r.Client().ProjectsIdSprintsCurrentClosePostWithResponse(ctx, o.project.Id,
				&api.ProjectsIdSprintsCurrentClosePostParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			next := res.JSON200
			return st.Printer.Message(next, loc.Get("sprint %d closed; sprint %d is current, %s to %s",
				s.Number, next.Number, i18n.ISODay(loc, next.StartDate), i18n.ISODay(loc, next.EndDate)))
		},
	}, complete.Spec{Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)}})
}

// sprint returns the sprint ref names: a number, or current.
func (o *opened) sprint(ctx context.Context, st *app.State, ref string) (*api.ProjectsSprintOutput, error) {
	if !o.project.SprintsEnabled {
		return nil, exitcode.New(exitcode.NotFound, st.Locale.Errorf(
			"sprints are off in %s: bp p update %s --sprints turns them on", o.project.Slug, o.project.Slug,
		))
	}
	res, err := o.r.Client().ProjectsIdSprintsSprintGetWithResponse(ctx, o.project.Id, ref,
		&api.ProjectsIdSprintsSprintGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON200, nil
}

// progress is the done tasks of a sprint, of its tasks.
func progress(s api.ProjectsSprintOutput) string {
	return fmt.Sprintf("%d/%d", s.DoneTasksCount, s.TasksCount)
}

// sprintState says whether a sprint is closed, current or to come.
func sprintState(st *app.State, s api.ProjectsSprintOutput) string {
	switch {
	case s.Current:
		return st.Locale.Get("current")
	case s.Closed:
		return st.Locale.Get("closed")
	}
	return st.Locale.Get("to come")
}
