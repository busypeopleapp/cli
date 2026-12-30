// Package projects is bp projects (p): the workspace's projects, their
// members, activity, task statuses and labels, pages to read first and
// calendar.
package projects

import (
	"context"
	"strconv"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/taskmeta"
)

// Command returns bp projects.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	statuses := taskmeta.StatusesCommand(st, taskmeta.ProjectOwner(st))
	statuses.Commands = append(statuses.Commands, inheritCommand(st))
	return &cli.Command{
		Name:    "projects",
		Aliases: []string{"p"},
		Usage:   loc.Get("Manage the projects"),
		Description: loc.Get(
			"A project is named by its slug or id. Commands about one project's tasks, milestones or boards take --project, or the default-project preference.",
		),
		Commands: []*cli.Command{
			listCommand(st),
			showCommand(st),
			createCommand(st),
			updateCommand(st),
			deleteCommand(st),
			archiveCommand(st, true),
			archiveCommand(st, false),
			favoriteCommand(st, true),
			favoriteCommand(st, false),
			moveCommand(st),
			membersCommand(st),
			adminsCommand(st),
			activityCommand(st),
			boardsCommand(st),
			statuses,
			taskmeta.LabelsCommand(st, taskmeta.ProjectOwner(st)),
			readFirstCommand(st),
			calendarCommand(st),
			feedCommand(st),
		},
	}
}

// The names of subcommands and their aliases.
const (
	verbAdd    = "add"
	verbCreate = "create"
	verbRm     = "rm"
	verbRemove = "remove"
	verbShow   = "show"
	verbList   = "list"
)

// The flags of bp p ls.
const (
	flagMine      = "mine"
	flagFavorites = "favorites"
	flagGroup     = "group"
	flagArchived  = "archived"
	flagSearch    = "search"
	groupNone     = "none"
)

// The values of --archived.
const (
	archivedHide = "hide"
	archivedShow = "show"
	archivedOnly = "only"
)

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	flags := append(
		app.ListFlags(loc),
		&cli.BoolFlag{
			Name:    flagMine,
			Aliases: []string{"m"},
			Usage:   loc.Get("only my projects: favorites first, then the most recently active"),
		},
		&cli.BoolFlag{Name: flagFavorites, Aliases: []string{"f"}, Usage: loc.Get("only my favorite projects")},
		&cli.StringFlag{
			Name:    flagGroup,
			Aliases: []string{"g"},
			Usage:   loc.Get("only the projects of this `group`, or none for those in no group"),
		},
		&cli.StringFlag{
			Name:  flagArchived,
			Usage: loc.Get("archived projects: hide (the default), show or only"),
			Value: archivedHide,
		},
		&cli.StringFlag{
			Name:    flagSearch,
			Aliases: []string{"s"},
			Usage:   loc.Get("only the projects whose name holds these `words`"),
		},
	)
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the projects"),
		Flags:   flags,
		Action: func(ctx context.Context, cmd *cli.Command) error {
			opts, err := app.ListOptionsOf(loc, cmd)
			if err != nil {
				return err
			}
			archived := cmd.String(flagArchived)
			switch archived {
			case archivedHide, archivedShow, archivedOnly:
			default:
				return app.UsageError{Err: loc.Errorf("--archived takes hide, show or only")}
			}
			mine := cmd.Bool(flagMine) || cmd.Bool(flagFavorites)
			if mine && (cmd.IsSet(flagArchived) || cmd.IsSet(flagSearch)) {
				return app.UsageError{Err: loc.Errorf("--mine and --favorites take neither --archived nor --search")}
			}
			ws, r, err := open(ctx, st)
			if err != nil {
				return err
			}
			group, err := groupFilter(ctx, r, cmd.String(flagGroup))
			if err != nil {
				return err
			}
			if mine {
				return listMine(ctx, st, ws, r, opts, group, cmd.Bool(flagFavorites))
			}
			return listAll(ctx, st, ws, r, opts, group, archived, cmd.String(flagSearch))
		},
	}, complete.Spec{Flags: map[string]complete.Func{
		flagGroup:    refs.CompleteProjectGroups(st),
		flagArchived: complete.Words(archivedHide, archivedShow, archivedOnly),
	}})
}

// listAll lists the projects of the workspace.
func listAll(
	ctx context.Context, st *app.State, ws *session.Workspace, r *refs.Resolver, opts app.ListOptions,
	group *string, archived, search string,
) error {
	loc := st.Locale
	params := api.ProjectsGetParams{XBusypeopleWorkspace: r.Workspace(), Group: group}
	params.Archived = new(api.ProjectsGetParamsArchived(archived))
	if search != "" {
		params.Name = &search
	}
	cols := []string{
		loc.Get("SLUG"),
		loc.Get("NAME"),
		loc.Get("GROUP"),
		loc.Get("OPEN TASKS"),
		loc.Get("MEMBERS"),
	}
	if archived != archivedHide {
		cols = append(cols, loc.Get("ARCHIVED"))
	}
	w := st.Printer.List(cols...).Empty(loc.Get("No project."))
	err := paging.Fetch(ctx, opts.Options,
		func(ctx context.Context, rng string) (paging.Page[api.ProjectsProjectOutput], error) {
			p := params
			p.Range = &rng
			res, errList := r.Client().ProjectsGetWithResponse(ctx, &p)
			if errList != nil {
				return paging.Page[api.ProjectsProjectOutput]{}, errList
			}
			return paging.Page[api.ProjectsProjectOutput]{
				Items: paging.Body(
					res.JSON200,
					res.JSON206,
				).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(p api.ProjectsProjectOutput) error {
			cells := []string{
				p.Slug,
				p.Name,
				groupName(&p),
				count(p.OpenedTasksCount),
				count(p.MembersCount),
			}
			if archived != archivedHide {
				cells = append(cells, date(loc, p.ArchivedAt))
			}
			return w.Add(p, cells...)
		})
	if err != nil {
		return st.APIError(ws, err)
	}
	return w.Close(ctx)
}

// listMine lists my projects (GET /projects/my, not paginated), or my
// favorites.
func listMine(
	ctx context.Context, st *app.State, ws *session.Workspace, r *refs.Resolver, opts app.ListOptions,
	group *string, favorites bool,
) error {
	loc := st.Locale
	res, err := r.Client().ProjectsMyGetWithResponse(ctx, &api.ProjectsMyGetParams{
		XBusypeopleWorkspace: r.Workspace(), Group: group,
	})
	if err != nil {
		return st.APIError(ws, err)
	}
	w := st.Printer.List(loc.Get("SLUG"), loc.Get("NAME"), loc.Get("GROUP"), loc.Get("OPEN TASKS"),
		loc.Get("MEMBERS"), loc.Get("FAVORITE")).Empty(loc.Get("No project."))
	n := 0
	for _, p := range res.JSON200.List {
		if favorites && !p.Favorite {
			continue
		}
		if !opts.All && n >= opts.Limit {
			break
		}
		n++
		if err = w.Add(p, p.Slug, p.Name, myGroupName(&p), count(p.OpenedTasksCount),
			count(p.MembersCount), yesNo(st, p.Favorite)); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbShow,
		Usage:     loc.Get("Show a project: its details, members and sprints"),
		ArgsUsage: loc.Get("<project>"),
		Flags:     []cli.Flag{refs.WebFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			_, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			if cmd.Bool(refs.FlagWeb) {
				return refs.Browse(st, r.ProjectLink(p.Slug), false)
			}
			statuses := loc.Get("its own")
			if p.StatusesFromGroup {
				statuses = loc.Get("its group's")
			}
			fields := []output.Field{
				{Label: loc.Get("Name"), Value: p.Name},
				{Label: loc.Get("Slug"), Value: p.Slug},
				{Label: loc.Get("Description"), Value: deref(p.Description)},
				{Label: loc.Get("Group"), Value: groupName(p)},
				{Label: loc.Get("Private"), Value: yesNo(st, p.Private)},
				{Label: loc.Get("Archived"), Value: date(loc, p.ArchivedAt)},
				{Label: loc.Get("Members"), Value: loc.Get("%d, %d admins", p.MembersCount, p.AdminsCount)},
				{Label: loc.Get("Open tasks"), Value: count(p.OpenedTasksCount)},
				{Label: loc.Get("Task statuses"), Value: statuses},
				{Label: loc.Get("Milestones"), Value: onOff(st, p.MilestonesEnabled)},
				{Label: loc.Get("Sprints"), Value: sprints(st, p)},
			}
			return st.Printer.Object(p, fields)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

func deleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "delete",
		Aliases:   []string{verbRm},
		Usage:     loc.Get("Delete a project, its tasks, milestones and boards; workspace admins only"),
		ArgsUsage: loc.Get("<project>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			question := loc.GetN(
				"Delete the project %s and its %d open task?",
				"Delete the project %s and its %d open tasks?",
				int(p.OpenedTasksCount), p.Name, p.OpenedTasksCount,
			)
			if err = st.Confirm(ctx, question); err != nil {
				return err
			}
			_, err = r.Client().ProjectsIdDeleteWithResponse(
				ctx, p.Id, &api.ProjectsIdDeleteParams{XBusypeopleWorkspace: r.Workspace()},
			)
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(p, loc.Get("project %s deleted", p.Name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

// archiveCommand is bp p archive, or unarchive when archive is false.
func archiveCommand(st *app.State, archive bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:      "archive",
		Usage:     loc.Get("Archive a project: it becomes read-only and leaves the lists"),
		ArgsUsage: loc.Get("<project>"),
	}
	if !archive {
		cmd.Name, cmd.Usage = "unarchive", loc.Get("Bring an archived project back")
	}
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		ws, r, p, err := openProject(ctx, st, cmd, 1)
		if err != nil {
			return err
		}
		var out *api.ProjectsProjectOutput
		if archive {
			res, errArchive := r.Client().ProjectsIdArchivePostWithResponse(
				ctx, p.Id, &api.ProjectsIdArchivePostParams{XBusypeopleWorkspace: r.Workspace()})
			if errArchive != nil {
				return st.APIError(ws, errArchive)
			}
			out = res.JSON200
			return st.Printer.Message(out, loc.Get("project %s archived", p.Name))
		}
		res, err := r.Client().ProjectsIdUnarchivePostWithResponse(
			ctx, p.Id, &api.ProjectsIdUnarchivePostParams{XBusypeopleWorkspace: r.Workspace()})
		if err != nil {
			return st.APIError(ws, err)
		}
		out = res.JSON200
		return st.Printer.Message(out, loc.Get("project %s brought back", p.Name))
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

// favoriteCommand is bp p favorite, or unfavorite when add is false.
func favoriteCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:      "favorite",
		Aliases:   []string{"fav"},
		Usage:     loc.Get("Add a project to my favorites"),
		ArgsUsage: loc.Get("<project>"),
	}
	if !add {
		cmd.Name, cmd.Aliases, cmd.Usage = "unfavorite", []string{
			"unfav",
		}, loc.Get(
			"Remove a project from my favorites",
		)
	}
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		ws, r, p, err := openProject(ctx, st, cmd, 1)
		if err != nil {
			return err
		}
		if add {
			_, err = r.Client().ProjectsIdFavoritePutWithResponse(
				ctx, p.Id, &api.ProjectsIdFavoritePutParams{XBusypeopleWorkspace: r.Workspace()})
		} else {
			_, err = r.Client().ProjectsIdFavoriteDeleteWithResponse(
				ctx, p.Id, &api.ProjectsIdFavoriteDeleteParams{XBusypeopleWorkspace: r.Workspace()})
		}
		if err != nil {
			return st.APIError(ws, err)
		}
		if add {
			return st.Printer.Message(p, loc.Get("project %s is a favorite", p.Name))
		}
		return st.Printer.Message(p, loc.Get("project %s is no longer a favorite", p.Name))
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

// open opens the workspace's session.
func open(ctx context.Context, st *app.State) (*session.Workspace, *refs.Resolver, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, nil, err
	}
	return ws, refs.New(st, ws, c), nil
}

// openProject checks that cmd has n arguments, opens the session and
// resolves the project of its first one.
func openProject(
	ctx context.Context, st *app.State, cmd *cli.Command, n int,
) (*session.Workspace, *refs.Resolver, *api.ProjectsProjectOutput, error) {
	return openProjectOf(ctx, st, cmd, cmd.Args().Slice(), n)
}

// openProjectOf is openProject with the arguments of a form.
func openProjectOf(
	ctx context.Context, st *app.State, cmd *cli.Command, args []string, n int,
) (*session.Workspace, *refs.Resolver, *api.ProjectsProjectOutput, error) {
	if len(args) != n {
		return nil, nil, nil, usage(st, cmd)
	}
	ws, r, err := open(ctx, st)
	if err != nil {
		return nil, nil, nil, err
	}
	p, err := r.Project(ctx, args[0])
	if err != nil {
		return nil, nil, nil, err
	}
	return ws, r, p, nil
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// groupFilter is the group parameter of the lists: a group's id, none, or
// nil without one.
func groupFilter(ctx context.Context, r *refs.Resolver, ref string) (*string, error) {
	switch ref {
	case "":
		return nil, nil
	case groupNone:
		return new(groupNone), nil
	}
	g, err := r.ProjectGroup(ctx, ref)
	if err != nil {
		return nil, err
	}
	return new(g.Id.String()), nil
}

// groupName names a project's group: its slug, else its name (for a
// private group the caller can't see); - for none.
func groupName(p *api.ProjectsProjectOutput) string {
	if p.ProjectGroup == nil {
		return "-"
	}
	return slugOr(p.ProjectGroup.Slug, p.ProjectGroup.Name)
}

// myGroupName is groupName for my projects.
func myGroupName(p *api.ProjectsMyProjectOutput) string {
	if p.ProjectGroup == nil {
		return "-"
	}
	return slugOr(p.ProjectGroup.Slug, p.ProjectGroup.Name)
}

func slugOr(slug *string, name string) string {
	if slug != nil {
		return *slug
	}
	return name
}

// sprints describes the sprint settings of p.
func sprints(st *app.State, p *api.ProjectsProjectOutput) string {
	if !p.SprintsEnabled {
		return onOff(st, false)
	}
	return st.Locale.Get("%d days from %s, on %s; current: %d",
		deref(p.SprintLengthDays), deref(p.SprintBeginDate), deref(p.SprintStartDay), p.CurrentSprint)
}

func count(n int64) string {
	return strconv.FormatInt(n, 10)
}

// date is the day of t in local time, - without one.
func date(loc i18n.Locale, t *time.Time) string {
	if t == nil {
		return "-"
	}
	return i18n.Day(loc, t.Local())
}

func yesNo(st *app.State, b bool) string {
	if b {
		return st.Locale.Get("yes")
	}
	return st.Locale.Get("no")
}

func onOff(st *app.State, b bool) string {
	if b {
		return st.Locale.Get("on")
	}
	return st.Locale.Get("off")
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
