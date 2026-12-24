package tasks

import (
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
)

// batchSize is how many tasks one call of tasks_batch changes.
const batchSize = 50

// contentJSON is the content type of the bodies bp marshals itself.
const contentJSON = "application/json"

// keyMarkdown is the key of the Markdown of the bodies bp marshals.
const keyMarkdown = "markdown"

// allFields are the fields create and update set.
var allFields = []string{flagAssignee, flagStatus, flagMile, flagSprint, flagLabel, flagDue}

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := append([]cli.Flag{projectFlag(st)}, fieldFlags(st, allFields...)...)
	flags = append(flags, &cli.StringFlag{
		Name: flagParent, Aliases: []string{"p"},
		Usage: loc.Get("makes it a sub-task of this `task`, in its project"),
	})
	return complete.Set(&cli.Command{
		Name:      "create",
		Aliases:   []string{"new"},
		Usage:     loc.Get("Create a task"),
		ArgsUsage: loc.Get("[name...]"),
		Description: loc.Get(
			"Creates the task in --project (else the default-project preference), or under --parent. Its description comes from --body, --body-file or the editor (-e), in Markdown. Without a name, a form asks for it in interactive mode, with its description, status and assignee.",
		),
		Flags:  append(flags, richtext.Flags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runCreate(ctx, st, cmd) },
	}, complete.Spec{Flags: fieldCompletions(st, refs.ProjectOf)})
}

// runCreate is bp t create.
func runCreate(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	args, err := st.Args(ctx, cmd, createForm(st)...)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(strings.Join(args, " "))
	if name == "" {
		return usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	project, parent, err := o.createProject(ctx, st, cmd)
	if err != nil {
		return err
	}
	body, err := o.readFields(ctx, st, cmd, project)
	if err != nil {
		return err
	}
	text, _, err := richtext.Read(ctx, st, cmd, "")
	if err != nil {
		return err
	}
	body["name"] = name
	if parent != nil {
		body["parent_task"] = parent.Id.String()
	}
	if strings.TrimSpace(text) != "" {
		body["description_markdown"] = text
	}
	data, err := jsonBody(body)
	if err != nil {
		return err
	}
	res, err := o.client().ProjectsIdTasksPostWithBodyWithResponse(ctx, project,
		&api.ProjectsIdTasksPostParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON, data)
	if err != nil {
		return st.APIError(o.ws, err)
	}
	return st.Printer.Message(res.JSON201, loc.Get("task %s created: %s", number(res.JSON201.Number), name))
}

// createProject is the project of bp t create: the parent's, else
// --project's.
func (o *opened) createProject(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
) (uuid.UUID, *api.ProjectsTaskOutput, error) {
	if cmd.IsSet(flagParent) {
		parent, err := o.task(ctx, cmd.String(flagParent))
		if err != nil {
			return uuid.Nil, nil, err
		}
		return parent.Project, parent, nil
	}
	ref, err := refs.ProjectOf(st, cmd)
	if err != nil {
		return uuid.Nil, nil, err
	}
	p, err := o.r.Project(ctx, ref)
	if err != nil {
		return uuid.Nil, nil, err
	}
	return p.Id, nil, nil
}

// createForm is the form of bp t create run without a name, in
// interactive mode: the project when none is known, then the name, the
// description, the status and the assignee no flag gave.
func createForm(st *app.State) []app.Field {
	loc := st.Locale
	return []app.Field{
		{
			Title: loc.Get("Project"), Flag: refs.FlagProject, Required: true, Complete: refs.CompleteProjects(st),
			Skip: func(cmd *cli.Command) bool {
				_, err := refs.ProjectOf(st, cmd)
				return err == nil || cmd.IsSet(flagParent)
			},
		},
		{Title: loc.Get("Name"), Required: true, NewPage: true},
		{
			Title: loc.Get("Description (optional, Markdown)"), Flag: richtext.FlagBody, Long: true,
			Skip: richtext.Given,
		},
		{Title: loc.Get("Status (optional)"), Flag: flagStatus, Complete: refs.CompleteStatuses(st)},
		{Title: loc.Get("Assignee (optional)"), Flag: flagAssignee, Complete: refs.CompleteMembers(st)},
	}
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := append([]cli.Flag{
		&cli.StringFlag{Name: flagName, Aliases: []string{"N"}, Usage: loc.Get("its new `name`")},
	}, fieldFlags(st, allFields...)...)
	flags = append(flags,
		&cli.StringSliceFlag{Name: flagAddLabel, Usage: loc.Get("adds this `label` (repeat it)")},
		&cli.StringSliceFlag{Name: flagRmLabel, Usage: loc.Get("removes this `label` (repeat it)")},
	)
	return complete.Set(&cli.Command{
		Name:      "update",
		Aliases:   []string{"edit"},
		Usage:     loc.Get("Change a task's fields or description"),
		ArgsUsage: loc.Get("<task>"),
		Description: loc.Get(
			"Only the flags given change. --label replaces every label, --add-label and --rm-label change some. --body, --body-file or the editor (-e, on the current description) write a new version of the description. bp t move changes its parent or place.",
		),
		Flags:  append(flags, richtext.Flags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runUpdate(ctx, st, cmd) },
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteTasks(st)},
		Flags: fieldCompletions(st, refs.TaskArg),
	})
}

// runUpdate is bp t update.
func runUpdate(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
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
	body, err := o.readFields(ctx, st, cmd, t.Project)
	if err != nil {
		return err
	}
	if cmd.IsSet(flagName) {
		body["name"] = cmd.String(flagName)
	}
	if err = o.changeLabels(ctx, cmd, t, body); err != nil {
		return err
	}
	if len(body) == 0 && !richtext.Given(cmd) {
		return app.UsageError{Err: loc.Errorf("nothing to change: give the flags of the fields to change")}
	}
	described, err := o.describe(ctx, st, cmd, t)
	if err != nil {
		return err
	}
	if len(body) == 0 && !described {
		return st.Printer.Message(t, loc.Get("task %s unchanged", number(t.Number)))
	}
	if len(body) > 0 {
		data, errBody := jsonBody(body)
		if errBody != nil {
			return errBody
		}
		res, errPatch := o.client().ProjectsIdTasksTaskIdPatchWithBodyWithResponse(ctx, t.Project, t.Id,
			&api.ProjectsIdTasksTaskIdPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON, data)
		if errPatch != nil {
			return st.APIError(o.ws, errPatch)
		}
		t = res.JSON200
	}
	return st.Printer.Message(t, loc.Get("task %s changed", number(t.Number)))
}

// changeLabels adds the labels of --add-label and removes those of
// --rm-label, from those of --label or the task's own.
func (o *opened) changeLabels(
	ctx context.Context,
	cmd *cli.Command,
	t *api.ProjectsTaskOutput,
	body map[string]any,
) error {
	if !cmd.IsSet(flagAddLabel) && !cmd.IsSet(flagRmLabel) {
		return nil
	}
	ids, ok := body["labels"].([]string)
	if !ok {
		for _, l := range t.Labels {
			ids = append(ids, l.Value.Id.String())
		}
	}
	added, err := o.labelIDs(ctx, t.Project, cmd.StringSlice(flagAddLabel))
	if err != nil {
		return err
	}
	removed, err := o.labelIDs(ctx, t.Project, cmd.StringSlice(flagRmLabel))
	if err != nil {
		return err
	}
	for _, id := range added {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	body["labels"] = slices.DeleteFunc(ids, func(id string) bool { return slices.Contains(removed, id) })
	return nil
}

// describe writes a new version of t's description from the rich text
// flags, and tells whether it did: not when none is given, or when the
// editor left it as it was.
func (o *opened) describe(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	t *api.ProjectsTaskOutput,
) (bool, error) {
	if !richtext.Given(cmd) {
		return false, nil
	}
	if t.DescriptionDocument == nil {
		return false, st.Locale.Errorf("task %s has no description to change", number(t.Number))
	}
	current, err := o.description(ctx, t)
	if err != nil {
		return false, err
	}
	text, _, err := richtext.Read(ctx, st, cmd, current.Markdown)
	if err != nil {
		return false, err
	}
	return o.saveDescription(ctx, st, t, current, text)
}

// saveDescription writes text as a new version of t's description, on
// current, and tells whether it did: not when text is current's.
func (o *opened) saveDescription(
	ctx context.Context,
	st *app.State,
	t *api.ProjectsTaskOutput,
	current refs.PageText,
	text string,
) (bool, error) {
	if strings.TrimSpace(text) == strings.TrimSpace(current.Markdown) {
		return false, nil
	}
	// Only the fields given: the generated body sends steps_version null.
	in := map[string]any{keyMarkdown: text}
	if current.Version > 0 {
		in["base_version"] = current.Version
	}
	data, err := jsonBody(in)
	if err != nil {
		return false, err
	}
	_, err = o.client().DocumentsDocumentIdVersionsPostWithBodyWithResponse(ctx, *t.DescriptionDocument,
		&api.DocumentsDocumentIdVersionsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON, data)
	if err != nil {
		return false, st.APIError(o.ws, err)
	}
	return true, nil
}

func batchCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "batch",
		Usage:     loc.Get("Change the assignee, due day, milestone or sprint of many tasks at once"),
		ArgsUsage: loc.Get("<task...>"),
		Description: loc.Get(
			"Every task gets the values given, in one change per project. bp t update changes the other fields, one task at a time; bp t done, close and archive take many tasks too.",
		),
		Flags:  fieldFlags(st, flagAssignee, flagDue, flagMile, flagSprint),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runBatch(ctx, st, cmd) },
	}, complete.Spec{Rest: refs.CompleteTasks(st), Flags: fieldCompletions(st, refs.TaskArg)})
}

// runBatch is bp t batch.
func runBatch(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() == 0 {
		return usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	groups, err := o.byProject(ctx, cmd.Args().Slice())
	if err != nil {
		return err
	}
	var changed []api.ProjectsTaskOutput
	for _, g := range groups {
		body, errFields := o.readFields(ctx, st, cmd, g.project)
		if errFields != nil {
			return errFields
		}
		if len(body) == 0 {
			return app.UsageError{Err: loc.Errorf(
				"nothing to change: give --assignee, --due, --milestone or --sprint",
			)}
		}
		for chunk := range slices.Chunk(g.tasks, batchSize) {
			ids := make([]string, len(chunk))
			for i, t := range chunk {
				ids[i] = t.Id.String()
			}
			body["task_ids"] = ids
			data, errBody := jsonBody(body)
			if errBody != nil {
				return errBody
			}
			res, errPatch := o.client().ProjectsIdTasksBatchPatchWithBodyWithResponse(ctx, g.project,
				&api.ProjectsIdTasksBatchPatchParams{XBusypeopleWorkspace: o.r.Workspace()}, contentJSON, data)
			if errPatch != nil {
				return st.APIError(o.ws, errPatch)
			}
			changed = append(changed, res.JSON200.List...)
		}
	}
	return st.Printer.Message(changed, loc.GetN(
		"%d task changed: %s", "%d tasks changed: %s", len(changed), len(changed), numbers(changed),
	))
}

// projectTasks are tasks of one project.
type projectTasks struct {
	project uuid.UUID
	tasks   []api.ProjectsTaskOutput
}

// byProject resolves task references, grouped by project in the order
// they come.
func (o *opened) byProject(ctx context.Context, refs []string) ([]projectTasks, error) {
	var groups []projectTasks
	for _, ref := range refs {
		t, err := o.task(ctx, ref)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(groups, func(g projectTasks) bool { return g.project == t.Project })
		if i < 0 {
			groups = append(groups, projectTasks{project: t.Project})
			i = len(groups) - 1
		}
		groups[i].tasks = append(groups[i].tasks, *t)
	}
	return groups, nil
}
