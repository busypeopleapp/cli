package planning

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strconv"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

// The flags of bp ms.
const (
	flagCompleted   = "completed"
	flagName        = "name"
	flagDue         = "due"
	flagDescription = "description"
	dueNone         = "none"
	stdinName       = "-"
)

// Milestones returns bp milestones.
func Milestones(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "milestones",
		Aliases: []string{"ms"},
		Usage:   loc.Get("Manage the milestones of a project"),
		Description: loc.Get(
			"A milestone is a goal of the project that tasks work toward, with an optional due date. It is named by its name (case ignored) or id, in the project of --project or the default-project preference. Milestones must be turned on in the project (bp p update --milestones).",
		),
		Commands: []*cli.Command{
			milestonesListCommand(st),
			milestoneShowCommand(st),
			milestoneCreateCommand(st),
			milestoneUpdateCommand(st),
			milestoneCompleteCommand(st, true),
			milestoneCompleteCommand(st, false),
			milestoneDeleteCommand(st),
		},
	}
}

// milestoneShown is bp ms show in JSON.
type milestoneShown struct {
	api.ProjectsMilestoneOutput

	Tasks []shownTask `json:"tasks"`
}

func milestonesListCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the open milestones, by due date"),
		Flags: []cli.Flag{
			projectFlag(st),
			&cli.BoolFlag{
				Name:    flagCompleted,
				Aliases: []string{"c"},
				Usage:   loc.Get("shows the completed milestones too"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 0 {
				return usage(st, cmd)
			}
			o, err := open(ctx, st, cmd)
			if err != nil {
				return err
			}
			milestones, err := o.milestones(ctx, st)
			if err != nil {
				return err
			}
			all := cmd.Bool(flagCompleted)
			cols := []string{loc.Get("NAME"), loc.Get("DUE"), loc.Get("TASKS")}
			if all {
				cols = append(cols, loc.Get("COMPLETED"))
			}
			w := st.Printer.List(cols...).Empty(loc.Get("No milestone."))
			for _, m := range milestones {
				if m.CompletedAt != nil && !all {
					continue
				}
				cells := []string{m.Name, day(loc, m.DueDate), strconv.FormatInt(m.TasksCount, 10)}
				if all {
					cells = append(cells, day(loc, m.CompletedAt))
				}
				if err = w.Add(m, cells...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)}})
}

func milestoneShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return milestoneCommand(st, &cli.Command{
		Name:  verbShow,
		Usage: loc.Get("Show a milestone and its tasks"),
	}, func(ctx context.Context, _ *cli.Command, o *opened, m *api.ProjectsMilestoneOutput) error {
		params := o.params()
		params.Milestone = &[]uuid.UUID{m.Id}
		tasks, total, err := o.tasks(ctx, st, params)
		if err != nil {
			return err
		}
		fields := []output.Field{
			{Label: loc.Get("Name"), Value: m.Name},
			{Label: loc.Get("Project"), Value: o.project.Slug},
			{Label: loc.Get("Due"), Value: day(loc, m.DueDate)},
			{Label: loc.Get("Completed"), Value: day(loc, m.CompletedAt)},
			{Label: loc.Get("Tasks"), Value: taskLines(st, tasks, total,
				"bp t ls --milestone "+strconv.Quote(m.Name))},
		}
		return st.Printer.Object(milestoneShown{ProjectsMilestoneOutput: *m, Tasks: tasks}, fields)
	})
}

func milestoneCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "create",
		Aliases:   []string{"add"},
		Usage:     loc.Get("Create a milestone"),
		ArgsUsage: loc.Get("<name>"),
		Flags: []cli.Flag{
			projectFlag(st),
			dueFlag(st),
			&cli.StringFlag{
				Name:  flagDescription,
				Usage: loc.Get("its description, in Markdown; - reads it from stdin"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runMilestoneCreate(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)}})
}

// runMilestoneCreate is bp ms create.
func runMilestoneCreate(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd, milestoneForm(st)...)
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return usage(st, cmd)
	}
	body := api.ProjectsPostMilestoneInput{Name: args[0]}
	due, err := readDue(st, cmd)
	if err != nil {
		return err
	}
	if due != nil {
		body.DueDate = *due
	}
	if cmd.IsSet(flagDescription) {
		text := cmd.String(flagDescription)
		if text == stdinName {
			data, errRead := io.ReadAll(st.Stdin)
			if errRead != nil {
				return errRead
			}
			text = string(data)
		}
		body.DescriptionMarkdown = &text
	}
	o, err := open(ctx, st, cmd)
	if err != nil {
		return err
	}
	res, err := o.r.Client().ProjectsIdMilestonesPostWithResponse(
		ctx, o.project.Id, &api.ProjectsIdMilestonesPostParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(res.JSON201, loc.Get("milestone %s created", res.JSON201.Name))
}

// milestoneForm is the form of bp ms create run without arguments, in
// interactive mode: the project when none is known, name, due day and
// description.
func milestoneForm(st *app.State) []app.Field {
	loc := st.Locale
	return []app.Field{
		{
			Title: loc.Get("Project"), Flag: refs.FlagProject, Required: true,
			Complete: refs.CompleteProjects(st),
			Skip: func(cmd *cli.Command) bool {
				_, errProject := refs.ProjectOf(st, cmd)
				return errProject == nil
			},
		},
		{Title: loc.Get("Name"), Required: true},
		{Title: loc.Get("Due day (optional): 2026-12-31, +2w..."), Flag: flagDue},
		{Title: loc.Get("Description (optional, Markdown)"), Flag: flagDescription, Long: true},
	}
}

func milestoneUpdateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return milestoneCommand(st, &cli.Command{
		Name:    "update",
		Aliases: []string{"edit"},
		Usage:   loc.Get("Rename a milestone, or change its due date"),
		Description: loc.Get(
			"Only the flags given change; --due none removes the due date. Its description is a page: bp docs edits it.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagName, Usage: loc.Get("its new `name`, unique in the project")},
			dueFlag(st),
		},
	}, func(ctx context.Context, cmd *cli.Command, o *opened, m *api.ProjectsMilestoneOutput) error {
		// Only the fields given: the generated body sends null for a due
		// date not given, which removes it.
		body := map[string]any{}
		if cmd.IsSet(flagName) {
			body["name"] = cmd.String(flagName)
		}
		due, err := readDue(st, cmd)
		if err != nil {
			return err
		}
		if due != nil {
			body["due_date"] = *due
		}
		if len(body) == 0 {
			return app.UsageError{Err: loc.Errorf("nothing to change: give --name or --due")}
		}
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		res, err := o.r.Client().ProjectsIdMilestonesMilestoneIdPatchWithBodyWithResponse(ctx, o.project.Id, m.Id,
			&api.ProjectsIdMilestonesMilestoneIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()},
			"application/json", bytes.NewReader(data))
		if err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(res.JSON200, loc.Get("milestone %s changed", res.JSON200.Name))
	})
}

// milestoneCompleteCommand is bp ms complete, or reopen when done is
// false.
func milestoneCompleteCommand(st *app.State, done bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:    "complete",
		Aliases: []string{"done"},
		Usage:   loc.Get("Mark a milestone completed; its tasks don't change"),
	}
	if !done {
		cmd.Name, cmd.Aliases, cmd.Usage = "reopen", nil, loc.Get("Reopen a completed milestone")
	}
	return milestoneCommand(st, cmd,
		func(ctx context.Context, _ *cli.Command, o *opened, m *api.ProjectsMilestoneOutput) error {
			res, err := o.r.Client().ProjectsIdMilestonesMilestoneIdCompletedPutWithResponse(ctx, o.project.Id, m.Id,
				&api.ProjectsIdMilestonesMilestoneIdCompletedPutParams{XBusypeopleWorkspace: o.r.Workspace()},
				api.ProjectsPutMilestoneCompletedInput{Completed: done})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			if done {
				return st.Printer.Message(res.JSON200, loc.Get("milestone %s completed", m.Name))
			}
			return st.Printer.Message(res.JSON200, loc.Get("milestone %s reopened", m.Name))
		})
}

func milestoneDeleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return milestoneCommand(st, &cli.Command{
		Name:    "delete",
		Aliases: []string{verbRm},
		Usage:   loc.Get("Delete a milestone; its tasks stay, without a milestone"),
	}, func(ctx context.Context, _ *cli.Command, o *opened, m *api.ProjectsMilestoneOutput) error {
		question := loc.GetN(
			"Delete the milestone %s? Its %d task stays, without a milestone.",
			"Delete the milestone %s? Its %d tasks stay, without a milestone.",
			int(m.TasksCount), m.Name, m.TasksCount,
		)
		if err := st.Confirm(ctx, question); err != nil {
			return err
		}
		_, err := o.r.Client().ProjectsIdMilestonesMilestoneIdDeleteWithResponse(ctx, o.project.Id, m.Id,
			&api.ProjectsIdMilestonesMilestoneIdDeleteParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(m, loc.Get("milestone %s deleted", m.Name))
	})
}

// milestoneCommand completes cmd, a command about one milestone: its
// argument, --project, and an action that gets the milestone.
func milestoneCommand(
	st *app.State,
	cmd *cli.Command,
	run func(ctx context.Context, cmd *cli.Command, o *opened, m *api.ProjectsMilestoneOutput) error,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<milestone>")
	cmd.Flags = append([]cli.Flag{projectFlag(st)}, cmd.Flags...)
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		if cmd.Args().Len() != 1 {
			return usage(st, cmd)
		}
		o, err := open(ctx, st, cmd)
		if err != nil {
			return err
		}
		m, err := o.r.Milestone(ctx, o.project.Id, cmd.Args().First())
		if err != nil {
			return err
		}
		return run(ctx, cmd, o, m)
	}
	return complete.Set(cmd, complete.Spec{
		Args:  []complete.Func{refs.CompleteMilestones(st)},
		Flags: map[string]complete.Func{refs.FlagProject: refs.CompleteProjects(st)},
	})
}

func dueFlag(st *app.State) cli.Flag {
	return &cli.StringFlag{
		Name:  flagDue,
		Usage: st.Locale.Get("its due `day`: 2026-12-31, tomorrow, friday, +2w...; none removes it"),
	}
}

// readDue reads --due: nil when not given, a nil time for none.
func readDue(st *app.State, cmd *cli.Command) (**time.Time, error) {
	if !cmd.IsSet(flagDue) {
		return nil, nil
	}
	value := cmd.String(flagDue)
	if value == dueNone {
		return new((*time.Time)(nil)), nil
	}
	t, err := when.DueDay(value, time.Now())
	if err != nil {
		return nil, app.UsageError{
			Err: st.Locale.Errorf("--due takes a day, such as 2026-12-31, tomorrow, friday or +2w"),
		}
	}
	return new(&t), nil
}

func (o *opened) milestones(ctx context.Context, st *app.State) ([]api.ProjectsMilestoneOutput, error) {
	res, err := o.r.Client().ProjectsIdMilestonesGetWithResponse(
		ctx, o.project.Id, &api.ProjectsIdMilestonesGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return res.JSON200.List, nil
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}
