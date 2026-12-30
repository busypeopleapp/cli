package tasks

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/kanban"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
)

// shownSubTasks is how many sub-tasks show lists.
const shownSubTasks = 50

// flagComments is --comments of bp t show.
const flagComments = "comments"

// shown is bp t show in JSON: the task, its description and its
// sub-tasks.
type shown struct {
	api.ProjectsTaskOutput

	Description string                         `json:"description"`
	SubTasks    []api.ProjectsListedTaskOutput `json:"sub_tasks,omitempty"`
	Comments    []api.ProjectsTaskThreadOutput `json:"comments,omitempty"`
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbShow,
		Aliases:   []string{"view"},
		Usage:     loc.Get("Show a task: its fields, description, sub-tasks and pages"),
		ArgsUsage: loc.Get("<task>"),
		Flags: []cli.Flag{&cli.BoolFlag{
			Name: flagComments, Aliases: []string{"c"}, Usage: loc.Get("adds the comment threads"),
		}, refs.WebFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return runShow(ctx, st, cmd)
		},
	}, taskCompletion(st))
}

// runShow is the action of bp t show.
func runShow(ctx context.Context, st *app.State, cmd *cli.Command) error {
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
	if cmd.Bool(refs.FlagWeb) {
		return refs.Browse(st, o.r.TaskLink(t.Number), false)
	}
	out, card, err := o.shown(ctx, st, cmd, t)
	if err != nil {
		return err
	}
	return st.Printer.EditableMarkdown(
		ctx,
		out,
		card,
		refs.PicturePrefixes,
		o.r.Picture,
		o.editTask(st, cmd, t.Number, out.Description),
	)
}

// editTask is how the reader edits the description of task n, shown: the
// latest one is changed, then saved as a new version on the one it read, and
// the task's card shows again.
func (o *opened) editTask(st *app.State, cmd *cli.Command, n int64, shown string) *output.Edit {
	return &output.Edit{
		Source:      shown,
		Editor:      func(ctx context.Context, md string) (string, error) { return richtext.Edit(ctx, st, md) },
		BlockEditor: richtext.BlockEditor(st),
		Change: func(ctx context.Context, change func(string) (string, error)) (output.Edited, error) {
			t, err := o.task(ctx, strconv.FormatInt(n, 10))
			if err != nil {
				return output.Edited{}, err
			}
			if t.DescriptionDocument == nil {
				return output.Edited{}, st.Locale.Errorf("task %s has no description to change", number(t.Number))
			}
			current, err := o.description(ctx, t)
			if err != nil {
				return output.Edited{}, err
			}
			text, err := change(current.Markdown)
			if err != nil {
				return output.Edited{}, err
			}
			if changed, errSave := o.saveDescription(ctx, st, t, current, text); errSave != nil || !changed {
				return output.Edited{}, errSave
			}
			out, card, err := o.shown(ctx, st, cmd, t)
			return output.Edited{Shown: card, Source: out.Description}, err
		},
	}
}

// shown is task t as bp t show prints it: its fields, description,
// sub-tasks and, with --comments, comments, and the Markdown card of them.
func (o *opened) shown(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	t *api.ProjectsTaskOutput,
) (shown, string, error) {
	d, err := o.description(ctx, t)
	if err != nil {
		return shown{}, "", err
	}
	out := shown{ProjectsTaskOutput: *t, Description: d.Markdown}
	if deref(t.SubTasksCount) > 0 {
		if out.SubTasks, err = o.subTasks(ctx, st, t); err != nil {
			return shown{}, "", err
		}
	}
	if cmd.Bool(flagComments) {
		if out.Comments, err = o.threads(ctx, st, t); err != nil {
			return shown{}, "", err
		}
	}
	card, err := o.card(ctx, st, out)
	if err != nil {
		return shown{}, "", err
	}
	if len(out.Comments) > 0 {
		comments := o.commentsText(ctx, st, t, out.Comments)
		card = fmt.Sprintf("%s\n## %s\n\n%s", card, st.Locale.Get("Comments"), comments)
	}
	return out, card, nil
}

// card is a task in Markdown: its name, fields, description, sub-tasks
// and pages.
func (o *opened) card(ctx context.Context, st *app.State, t shown) (string, error) {
	loc := st.Locale
	p, err := o.r.Project(ctx, t.Project.String())
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s %s\n\n", number(t.Number), t.Name)
	field := func(label, value string) {
		if value != "" && value != "-" {
			fmt.Fprintf(&b, "- **%s:** %s\n", label, value)
		}
	}
	field(loc.Get("Project"), p.Slug)
	if t.Parent != nil {
		field(loc.Get("Parent"), number(t.Parent.Number)+" "+t.Parent.Name)
	}
	r := row{
		project: t.Project, status: t.Status, completedAt: t.CompletedAt, archivedAt: t.ArchivedAt, closed: t.Closed,
	}
	field(loc.Get("Status"), o.state(ctx, st, r))
	field(loc.Get("Assignee"), o.personName(ctx, t.Project, t.Assignee))
	field(loc.Get("Due"), day(loc, t.DueDate))
	field(loc.Get("Milestone"), o.milestoneName(ctx, t.Project, t.Milestone))
	if t.Sprint != nil {
		field(loc.Get("Sprint"), strconv.FormatInt(*t.Sprint, 10))
	}
	labels := make([]string, 0, len(t.Labels))
	for _, l := range t.Labels {
		labels = append(labels, kanban.LabelName(l))
	}
	field(loc.Get("Labels"), strings.Join(labels, ", "))
	if t.CommentsCount > 0 {
		field(loc.Get("Comments"), strconv.FormatInt(t.CommentsCount, 10))
	}
	created := day(loc, &t.CreatedAt)
	if t.CreatedBy != nil {
		created = loc.Get("%s by %s", created, o.personName(ctx, t.Project, t.CreatedBy))
	}
	field(loc.Get("Created"), created)
	field(loc.Get("Done"), day(loc, t.CompletedAt))
	field(loc.Get("Archived"), day(loc, t.ArchivedAt))
	o.sections(ctx, st, &b, t)
	return b.String(), nil
}

// sections writes the description, sub-tasks and pages of a task's card.
func (o *opened) sections(ctx context.Context, st *app.State, b *strings.Builder, t shown) {
	loc := st.Locale
	if text := strings.TrimSpace(t.Description); text != "" {
		fmt.Fprintf(b, "\n## %s\n\n%s\n", loc.Get("Description"), text)
	}
	if len(t.SubTasks) > 0 {
		fmt.Fprintf(b, "\n## %s (%d/%d)\n\n", loc.Get("Sub-tasks"), deref(t.SubTasksDoneCount), deref(t.SubTasksCount))
		for _, s := range t.SubTasks {
			mark := " "
			if s.CompletedAt != nil {
				mark = "x"
			}
			sr := row{
				project:     s.Project,
				status:      s.Status,
				completedAt: s.CompletedAt,
				archivedAt:  s.ArchivedAt,
				closed:      s.Closed,
			}
			fmt.Fprintf(b, "- [%s] %s %s · %s", mark, number(s.Number), s.Name, o.state(ctx, st, sr))
			if s.Assignee != nil {
				fmt.Fprintf(b, " · %s", o.personName(ctx, s.Project, s.Assignee))
			}
			b.WriteString("\n")
		}
	}
	if pages := deref(t.TodoPages); len(pages) > 0 {
		fmt.Fprintf(b, "\n## %s\n\n", loc.Get("Pages"))
		for _, page := range pages {
			fmt.Fprintf(b, "- %s\n", page.Name)
		}
	}
}

// description reads the latest version of a task's description, in
// Markdown; empty when it has none.
func (o *opened) description(ctx context.Context, t *api.ProjectsTaskOutput) (refs.PageText, error) {
	if t.DescriptionDocument == nil {
		return refs.PageText{}, nil
	}
	return o.r.PageMarkdown(ctx, *t.DescriptionDocument)
}

// subTasks lists the first shownSubTasks sub-tasks of t, in their order.
func (o *opened) subTasks(
	ctx context.Context,
	st *app.State,
	t *api.ProjectsTaskOutput,
) ([]api.ProjectsListedTaskOutput, error) {
	rng := paging.Range(0, shownSubTasks)
	res, err := o.client().ProjectsIdTasksGetWithResponse(ctx, t.Project, &api.ProjectsIdTasksGetParams{
		XBusypeopleWorkspace: o.r.Workspace(), ParentTask: &t.Id, Completed: new(true),
		Order: new(api.ProjectsIdTasksGetParamsOrderPosition), Range: &rng,
	})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return paging.Body(res.JSON200, res.JSON206).List, nil
}

// deref is the value p points to, the zero value for nil.
func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
