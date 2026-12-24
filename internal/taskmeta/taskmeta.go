// Package taskmeta is the task statuses and label categories of a
// project group or a project, as the subcommands bp pg and bp p share:
// statuses (st) and labels (lb); and the workspace's page label
// categories, the labels of bp d.
package taskmeta

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// The names of the subcommands of statuses and labels, and their aliases.
const (
	verbAdd    = "add"
	verbCreate = "create"
	verbUpdate = "update"
	verbEdit   = "edit"
	verbRm     = "rm"
	verbRemove = "remove"
	verbDelete = "delete"
)

// Store reads and changes the statuses and labels of one owner.
type Store interface {
	LabelStore

	Statuses(ctx context.Context) ([]api.StatusesrestTaskStatusOutput, error)
	CreateStatus(ctx context.Context, body api.StatusesrestStatusBody) (*api.StatusesrestTaskStatusOutput, error)
	UpdateStatus(
		ctx context.Context, id uuid.UUID, body api.StatusesrestStatusPatchBody,
	) (*api.StatusesrestTaskStatusOutput, error)
	DeleteStatus(ctx context.Context, id uuid.UUID) error
}

// LabelStore reads and changes the label categories of one owner.
type LabelStore interface {
	Labels(ctx context.Context) ([]api.LabelsrestLabelCategoryOutput, error)
	CreateLabel(ctx context.Context, body api.LabelsrestCategoryBody) (*api.LabelsrestLabelCategoryOutput, error)
	UpdateLabel(
		ctx context.Context, id uuid.UUID, body api.LabelsrestCategoryPatchBody,
	) (*api.LabelsrestLabelCategoryOutput, error)
	DeleteLabel(ctx context.Context, id uuid.UUID) error
	CreateValue(
		ctx context.Context, category uuid.UUID, body api.LabelsrestValueBody,
	) (*api.LabelsrestLabelValueOutput, error)
	UpdateValue(
		ctx context.Context, category, id uuid.UUID, body api.LabelsrestValuePatchBody,
	) (*api.LabelsrestLabelValueOutput, error)
	DeleteValue(ctx context.Context, category, id uuid.UUID) error
}

// Owner is what statuses and labels belong to: a project group or a
// project, the first argument of their subcommands; or the workspace's
// pages, which have labels only and no argument naming them.
type Owner struct {
	group    bool
	pages    bool
	complete complete.Func
	open     func(ctx context.Context, r *refs.Resolver, ref string) (Store, error)
	labels   func(ctx context.Context, r *refs.Resolver, ref string) (LabelStore, error)
}

// GroupOwner is a project group, by slug or id.
func GroupOwner(st *app.State) Owner {
	return withLabels(Owner{
		group:    true,
		complete: refs.CompleteProjectGroups(st),
		open: func(ctx context.Context, r *refs.Resolver, ref string) (Store, error) {
			g, err := r.ProjectGroup(ctx, ref)
			if err != nil {
				return nil, err
			}
			return &groupStore{c: r.Client(), ws: r.Workspace(), id: g.Id}, nil
		},
	})
}

// ProjectOwner is a project, by slug or id.
func ProjectOwner(st *app.State) Owner {
	return withLabels(Owner{
		complete: refs.CompleteProjects(st),
		open: func(ctx context.Context, r *refs.Resolver, ref string) (Store, error) {
			p, err := r.Project(ctx, ref)
			if err != nil {
				return nil, err
			}
			return &projectStore{c: r.Client(), ws: r.Workspace(), id: p.Id}, nil
		},
	})
}

// PagesOwner is the workspace's pages: LabelsCommand only, its
// subcommands without an argument naming the owner.
func PagesOwner() Owner {
	return Owner{
		pages: true,
		labels: func(_ context.Context, r *refs.Resolver, _ string) (LabelStore, error) {
			return &pageStore{c: r.Client(), ws: r.Workspace()}, nil
		},
	}
}

// opened is an owner's store, with what reports its errors.
type opened struct {
	Store

	st *app.State
	ws *session.Workspace
}

// apiError gives an error of the API its exit code and message.
func (o *opened) apiError(err error) error {
	return o.st.APIError(o.ws, err)
}

// openedLabels is an owner's label store, with what reports its errors.
type openedLabels struct {
	LabelStore

	st *app.State
	ws *session.Workspace
}

// apiError gives an error of the API its exit code and message.
func (o *openedLabels) apiError(err error) error {
	return o.st.APIError(o.ws, err)
}

// withLabels gives owner its label store: its store.
func withLabels(owner Owner) Owner {
	owner.labels = func(ctx context.Context, r *refs.Resolver, ref string) (LabelStore, error) {
		return owner.open(ctx, r, ref)
	}
	return owner
}

// open opens the store of the owner ref names, in the workspace's session.
func open(ctx context.Context, st *app.State, owner Owner, ref string) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	store, err := owner.open(ctx, refs.New(st, ws, c), ref)
	if err != nil {
		return nil, err
	}
	return &opened{Store: store, st: st, ws: ws}, nil
}

// openLabels opens the label store of the owner ref names, in the
// workspace's session; ref is unused for the pages.
func openLabels(ctx context.Context, st *app.State, owner Owner, ref string) (*openedLabels, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	store, err := owner.labels(ctx, refs.New(st, ws, c), ref)
	if err != nil {
		return nil, err
	}
	return &openedLabels{LabelStore: store, st: st, ws: ws}, nil
}

// noContent is an answer without a body: its error alone.
func noContent[R any](_ *R, err error) error {
	return err
}

// args returns the usage of the arguments for a group or a project.
func (o Owner) args(group, project string) string {
	if o.group {
		return group
	}
	return project
}

// labelArgs returns the usage of the arguments of a labels subcommand.
func (o Owner) labelArgs(group, project, pages string) string {
	if o.pages {
		return pages
	}
	return o.args(group, project)
}

// argc is the number of arguments naming the owner: none for the pages.
func (o Owner) argc() int {
	if o.pages {
		return 0
	}
	return 1
}

// arg returns the i-th argument of cmd after those naming the owner.
func (o Owner) arg(cmd *cli.Command, i int) string {
	return cmd.Args().Get(o.argc() + i)
}

// ref is the argument of cmd naming the owner, empty for the pages.
func (o Owner) ref(cmd *cli.Command) string {
	if o.pages {
		return ""
	}
	return cmd.Args().First()
}

// completions are the completions of the arguments of a labels
// subcommand: the owner's, then args.
func (o Owner) completions(args ...complete.Func) complete.Spec {
	if o.pages {
		return complete.Spec{Args: args}
	}
	return complete.Spec{Args: append([]complete.Func{o.complete}, args...)}
}

// key is the cache key of the kind of values of the owner of cmd's
// first argument.
func (o Owner) key(kind string, cmd *cli.Command) string {
	scope := "project"
	switch {
	case o.pages:
		return "pages " + kind
	case o.group:
		scope = "group"
	}
	return scope + " " + cmd.Args().First() + " " + kind
}

// openArg opens the owner of cmd's first argument, once cmd has n
// arguments.
func openArg(
	ctx context.Context,
	st *app.State,
	owner Owner,
	cmd *cli.Command,
	n int,
) (*opened, error) {
	return openArgs(ctx, st, owner, cmd, cmd.Args().Slice(), n)
}

// openArgs is openArg with the arguments of a form.
func openArgs(
	ctx context.Context,
	st *app.State,
	owner Owner,
	cmd *cli.Command,
	args []string,
	n int,
) (*opened, error) {
	if len(args) != n {
		return nil, app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
	}
	return open(ctx, st, owner, args[0])
}

// fields are the fields of the form of a labels subcommand run without
// arguments: the owner's, then more.
func (o Owner) fields(st *app.State, more ...app.Field) []app.Field {
	if o.pages {
		return more
	}
	return append([]app.Field{o.field(st)}, more...)
}

// field is the owner in the form of a command run without arguments.
func (o Owner) field(st *app.State) app.Field {
	title := st.Locale.Get("Project")
	if o.group {
		title = st.Locale.Get("Project group")
	}
	return app.Field{Title: title, Required: true, Complete: o.complete}
}

func yesNo(st *app.State, b bool) string {
	if b {
		return st.Locale.Get("yes")
	}
	return st.Locale.Get("no")
}

// pick returns tasks for a group or a project, pages for the pages.
func (o Owner) pick(tasks, pages string) string {
	if o.pages {
		return pages
	}
	return tasks
}
