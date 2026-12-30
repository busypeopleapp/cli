package refs

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
)

// MaxValues is how many values a completion asks the API for.
const MaxValues = 100

// CompleteProjectGroups completes project groups: their slugs.
func CompleteProjectGroups(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "project-groups" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			return groupValues(ctx, r)
		})
}

// CompleteProjects completes projects: their slugs.
func CompleteProjects(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "projects" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			return projectValues(ctx, r)
		})
}

// CompleteOpen completes what bp open takes: the user's open tasks, then
// projects, project groups and channels by bare name, then each with its
// prefix (p:, pg:, ch:), and the members as @ and their email.
func CompleteOpen(st *app.State) complete.Func {
	return complete.Union(CompleteTasks(st), Cached(st, func(*cli.Command) string { return "open names" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			var kinds [3][]complete.Value
			var err error
			if kinds[0], err = projectValues(ctx, r); err != nil {
				return nil, err
			}
			if kinds[1], err = groupValues(ctx, r); err != nil {
				return nil, err
			}
			if kinds[2], err = channelValues(ctx, r); err != nil {
				return nil, err
			}
			return openValues(kinds), nil
		}), prefixed(PrefixPerson, CompleteMembers(st)))
}

// CompletePages completes pages: their paths from the root (Specs/roadmap),
// or their ids when a path has spaces.
func CompletePages(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "pages" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			return walkValues(ctx, r, false)
		})
}

// CompleteFolders completes folders: their paths from the root, or their
// ids when a path has spaces.
func CompleteFolders(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "folders" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			return walkValues(ctx, r, true)
		})
}

// CompleteTasks completes tasks: the user's open tasks and, when the word
// typed is a number, the task of that number and those of the ten numbers
// that start with it and have one more digit (15: #15, #150 to #159),
// whoever they belong to. It gives their numbers, without the # a shell
// would take for a comment.
func CompleteTasks(st *app.State) complete.Func {
	mine := Cached(st, func(*cli.Command) string { return "tasks mine" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			rng := paging.Range(0, MaxValues)
			res, err := r.c.ProjectsTasksMineGetWithResponse(
				ctx, &api.ProjectsTasksMineGetParams{XBusypeopleWorkspace: r.id, Range: &rng},
			)
			if err != nil {
				return nil, err
			}
			body, err := paging.Raw(res.JSON200, res.Body) // 206 is not in the spec.
			if err != nil {
				return nil, err //nolint:wrapcheck // Says that the list is unreadable.
			}
			values := make([]complete.Value, 0, len(body.List))
			for _, t := range body.List {
				values = append(values, taskValue(t.Number, t.Name, t.Project.Slug))
			}
			return values, nil
		})
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		values, err := mine(ctx, cmd)
		n, ok := typedNumber(st)
		if !ok {
			return values, err
		}
		numbered, errNumbered := Cached(st,
			func(*cli.Command) string { return "tasks number " + strconv.FormatInt(n, 10) },
			func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
				return numberedValues(ctx, r, n), nil
			})(ctx, cmd)
		if errNumbered != nil {
			return values, err
		}
		return union(numbered, values), nil
	}
}

// CompleteMembers completes members: me, then their emails.
func CompleteMembers(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "members" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			rng := paging.Range(0, MaxValues)
			res, err := r.c.WorkspacesMembersGetWithResponse(
				ctx, &api.WorkspacesMembersGetParams{XBusypeopleWorkspace: r.id, Range: &rng},
			)
			if err != nil {
				return nil, err
			}
			values := []complete.Value{{Value: Me, Description: r.ws.Email}}
			for _, m := range paging.Body(res.JSON200, res.JSON206).List {
				if !m.Removed {
					values = append(values, complete.Value{Value: m.Email, Description: MemberName(m)})
				}
			}
			return values, nil
		})
}

// CompleteMilestones completes the milestones of the project of cmd
// (ProjectOf): their names.
func CompleteMilestones(st *app.State, from ...ProjectSource) complete.Func {
	return inProject(st, from, "milestones",
		func(ctx context.Context, r *Resolver, project uuid.UUID) ([]complete.Value, error) {
			res, err := r.c.ProjectsIdMilestonesGetWithResponse(
				ctx, project, &api.ProjectsIdMilestonesGetParams{XBusypeopleWorkspace: r.id},
			)
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, 0, len(res.JSON200.List))
			for _, m := range res.JSON200.List {
				if m.CompletedAt == nil {
					values = append(values, Named(m.Id, m.Name, ""))
				}
			}
			return values, nil
		})
}

// CompleteSprints completes the sprints of the project of cmd: current,
// then their numbers.
func CompleteSprints(st *app.State, from ...ProjectSource) complete.Func {
	return inProject(st, from, "sprints",
		func(ctx context.Context, r *Resolver, project uuid.UUID) ([]complete.Value, error) {
			upcoming := int32(3)
			res, err := r.c.ProjectsIdSprintsGetWithResponse(ctx, project, &api.ProjectsIdSprintsGetParams{
				XBusypeopleWorkspace: r.id, Upcoming: &upcoming,
			})
			if err != nil {
				return nil, err
			}
			values := []complete.Value{{Value: "current"}}
			for _, s := range paging.Body(res.JSON200, res.JSON206).List {
				if !s.Closed {
					values = append(values, complete.Value{
						Value:       strconv.FormatInt(s.Number, 10),
						Description: i18n.ISODay(st.Locale, s.StartDate) + " - " + i18n.ISODay(st.Locale, s.EndDate),
					})
				}
			}
			return values, nil
		})
}

// CompleteBoards completes the boards of the project of cmd: their slugs.
func CompleteBoards(st *app.State, from ...ProjectSource) complete.Func {
	return inProject(st, from, "boards",
		func(ctx context.Context, r *Resolver, project uuid.UUID) ([]complete.Value, error) {
			res, err := r.c.ProjectsIdBoardsGetWithResponse(
				ctx, project, &api.ProjectsIdBoardsGetParams{XBusypeopleWorkspace: r.id},
			)
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, 0, len(paging.Body(res.JSON200, res.JSON206).List))
			for _, b := range paging.Body(res.JSON200, res.JSON206).List {
				values = append(values, complete.Value{Value: b.Slug, Description: b.Name})
			}
			return values, nil
		})
}

// CompleteStatuses completes the task statuses of the project of cmd:
// their names.
func CompleteStatuses(st *app.State, from ...ProjectSource) complete.Func {
	return inProject(st, from, "statuses",
		func(ctx context.Context, r *Resolver, project uuid.UUID) ([]complete.Value, error) {
			res, err := r.c.ProjectsIdTaskStatusesGetWithResponse(
				ctx, project, &api.ProjectsIdTaskStatusesGetParams{XBusypeopleWorkspace: r.id},
			)
			if err != nil {
				return nil, err
			}
			values := make([]complete.Value, 0, len(res.JSON200.List))
			for _, s := range res.JSON200.List {
				values = append(values, Named(s.Id, s.Name, ""))
			}
			return values, nil
		})
}

// CompleteLabels completes the labels of the project of cmd:
// category::value.
func CompleteLabels(st *app.State, from ...ProjectSource) complete.Func {
	return inProject(st, from, "labels",
		func(ctx context.Context, r *Resolver, project uuid.UUID) ([]complete.Value, error) {
			res, err := r.c.ProjectsIdLabelsGetWithResponse(
				ctx, project, &api.ProjectsIdLabelsGetParams{XBusypeopleWorkspace: r.id},
			)
			if err != nil {
				return nil, err
			}
			var values []complete.Value
			for _, c := range res.JSON200.List {
				for _, v := range deref(c.Values) {
					values = append(values, Named(v.Id, c.Name+"::"+v.Name, c.Name))
				}
			}
			return values, nil
		})
}

// ProjectSource finds the project of a command line, for the completions
// of its milestones, sprints, boards, statuses and labels: ProjectOf (the
// default), FirstArg or TaskArg.
type ProjectSource func(st *app.State, cmd *cli.Command) (string, error)

// FirstArg is the ProjectSource of commands that take the project as
// their first argument, such as bp p boards create <project> <name>.
func FirstArg(st *app.State, cmd *cli.Command) (string, error) {
	if cmd.Args().Len() == 0 {
		return "", app.UsageError{Err: st.Locale.Errorf("give the project first")}
	}
	return cmd.Args().First(), nil
}

// TaskArg is the ProjectSource of commands about a task given first, such
// as bp t update <task>: the task's project, else ProjectOf's. It gives
// the task as #124, which the completions resolve to its project.
func TaskArg(st *app.State, cmd *cli.Command) (string, error) {
	if n, ok := TaskNumber(cmd.Args().First()); ok {
		return "#" + strconv.FormatInt(n, 10), nil
	}
	return ProjectOf(st, cmd)
}

// Named is the completion value of an object typed by its name: the
// name, or its id when the name has spaces, which the completion scripts
// would split.
func Named(id uuid.UUID, name, description string) complete.Value {
	if strings.ContainsFunc(name, func(r rune) bool { return r == ' ' || r == '\t' }) {
		return complete.Value{Value: id.String(), Description: name}
	}
	return complete.Value{Value: name, Description: description}
}

// Cached completes with fetch, through the workspace's session, cached a
// minute under key(cmd) for the workspace of the command.
func Cached(
	st *app.State,
	key func(cmd *cli.Command) string,
	fetch func(ctx context.Context, r *Resolver, cmd *cli.Command) ([]complete.Value, error),
) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		_, ws, err := st.FindWorkspace("")
		if err != nil {
			return nil, err
		}
		return st.Cache.Load(ctx, ws.Host, key(cmd), func(ctx context.Context) ([]complete.Value, error) {
			current, c, errSession := st.Session(ctx, "")
			if errSession != nil {
				return nil, errSession
			}
			return fetch(ctx, New(st, current, c), cmd)
		})
	}
}

// inProject completes with fetch the objects of the project of cmd: the
// one from finds, else ProjectOf's.
func inProject(
	st *app.State,
	from []ProjectSource,
	kind string,
	fetch func(ctx context.Context, r *Resolver, project uuid.UUID) ([]complete.Value, error),
) complete.Func {
	return Cached(st,
		func(cmd *cli.Command) string {
			project, _ := projectSource(from)(st, cmd)
			return kind + " " + project
		},
		func(ctx context.Context, r *Resolver, cmd *cli.Command) ([]complete.Value, error) {
			ref, err := projectSource(from)(st, cmd)
			if err != nil {
				return nil, err
			}
			if strings.HasPrefix(ref, "#") {
				t, errTask := r.Task(ctx, ref)
				if errTask != nil {
					return nil, errTask
				}
				return fetch(ctx, r, t.Project)
			}
			p, err := r.Project(ctx, ref)
			if err != nil {
				return nil, err
			}
			return fetch(ctx, r, p.Id)
		})
}

// projectSource is the first of from, else ProjectOf.
func projectSource(from []ProjectSource) ProjectSource {
	if len(from) > 0 {
		return from[0]
	}
	return ProjectOf
}

// projectValues are the projects' slugs, with their names.
func projectValues(ctx context.Context, r *Resolver) ([]complete.Value, error) {
	rng := paging.Range(0, MaxValues)
	res, err := r.c.ProjectsGetWithResponse(ctx, &api.ProjectsGetParams{XBusypeopleWorkspace: r.id, Range: &rng})
	if err != nil {
		return nil, err
	}
	values := make([]complete.Value, 0, len(paging.Body(res.JSON200, res.JSON206).List))
	for _, p := range paging.Body(res.JSON200, res.JSON206).List {
		values = append(values, complete.Value{Value: p.Slug, Description: p.Name})
	}
	return values, nil
}

// groupValues are the project groups' slugs, with their names.
func groupValues(ctx context.Context, r *Resolver) ([]complete.Value, error) {
	res, err := r.c.ProjectGroupsGetWithResponse(ctx, &api.ProjectGroupsGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, err
	}
	values := make([]complete.Value, 0, len(paging.Body(res.JSON200, res.JSON206).List))
	for _, g := range paging.Body(res.JSON200, res.JSON206).List {
		values = append(values, complete.Value{Value: g.Slug, Description: g.Name})
	}
	return values, nil
}

// channelValues are the channels' names without spaces, described as
// #name.
func channelValues(ctx context.Context, r *Resolver) ([]complete.Value, error) {
	res, err := r.c.ChatsGetWithResponse(ctx, &api.ChatsGetParams{
		XBusypeopleWorkspace: r.id, Kind: new(api.ChatsGetParamsKindChannel),
	})
	if err != nil {
		return nil, err
	}
	var values []complete.Value
	if res.JSON200 != nil {
		for _, c := range res.JSON200.List {
			if c.Name != nil && !strings.Contains(*c.Name, " ") {
				values = append(values, complete.Value{Value: *c.Name, Description: "#" + *c.Name})
			}
		}
	}
	return values, nil
}

// openValues are the projects, groups and channels of kinds (in the
// order of openPrefixes) by bare name, then each with its prefix, since
// the shells filter the values themselves by the word being typed (ch:g).
func openValues(kinds [3][]complete.Value) []complete.Value {
	var out []complete.Value
	for _, values := range kinds {
		out = append(out, values...)
	}
	for k, values := range kinds {
		for _, v := range values {
			out = append(out, complete.Value{Value: openPrefixes[k] + v.Value, Description: v.Description})
		}
	}
	return out
}

// prefixed completes the values of f with prefix before each.
func prefixed(prefix string, f complete.Func) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		values, err := f(ctx, cmd)
		if err != nil {
			return nil, err
		}
		out := make([]complete.Value, len(values))
		for i, v := range values {
			out[i] = complete.Value{Value: prefix + v.Value, Description: v.Description}
		}
		return out, nil
	}
}

// walkValues are the pages of the workspace, or its folders, by path.
func walkValues(ctx context.Context, r *Resolver, folders bool) ([]complete.Value, error) {
	entries, err := r.Walk(ctx, nil, -1)
	if err != nil {
		return nil, err
	}
	var values []complete.Value
	for _, e := range entries {
		switch {
		case folders && e.Folder != nil:
			values = append(values, Named(e.Folder.Id, e.Path, r.st.Locale.Get("folder")))
		case !folders && e.Page != nil:
			values = append(values, Named(e.Page.Id, e.Path, r.st.Locale.Get("page")))
		}
	}
	return values, nil
}

// typedNumber returns the task number the user is typing, in the word the
// completion scripts pass.
func typedNumber(st *app.State) (int64, bool) {
	if st.Getenv == nil {
		return 0, false
	}
	word := strings.TrimPrefix(st.Getenv(complete.WordEnv), "#")
	if word == "" || strings.HasPrefix(word, "0") {
		return 0, false
	}
	return TaskNumber(word)
}

// numberedValues returns the tasks numbered n, then n0 to n9, those that
// exist, asked for together.
func numberedValues(ctx context.Context, r *Resolver, n int64) []complete.Value {
	numbers := []int64{n}
	if n <= (math.MaxInt64-9)/10 {
		for digit := range int64(10) {
			numbers = append(numbers, n*10+digit)
		}
	}
	tasks := make([]*api.ProjectsTaskOutput, len(numbers))
	var wg sync.WaitGroup
	for i, number := range numbers {
		wg.Go(func() {
			res, err := r.c.ProjectsTasksByNumberNumberGetWithResponse(
				ctx, number, &api.ProjectsTasksByNumberNumberGetParams{XBusypeopleWorkspace: r.id},
			)
			if err == nil {
				tasks[i] = res.JSON200
			}
		})
	}
	wg.Wait()
	slugs := map[uuid.UUID]string{}
	var values []complete.Value
	for _, t := range tasks {
		if t == nil {
			continue
		}
		slug, known := slugs[t.Project]
		if !known {
			if p, err := r.Project(ctx, t.Project.String()); err == nil {
				slug = p.Slug
			}
			slugs[t.Project] = slug
		}
		values = append(values, taskValue(t.Number, t.Name, slug))
	}
	return values
}

// taskValue is the completion of a task: its number, described by its
// number, name and project.
func taskValue(number int64, name, project string) complete.Value {
	description := fmt.Sprintf("#%d %s", number, name)
	if project != "" {
		description = fmt.Sprintf("#%d %s (%s)", number, name, project)
	}
	return complete.Value{Value: strconv.FormatInt(number, 10), Description: description}
}

// union returns first, then the values of more that first does not hold.
func union(first, more []complete.Value) []complete.Value {
	seen := map[string]bool{}
	for _, v := range first {
		seen[v.Value] = true
	}
	for _, v := range more {
		if !seen[v.Value] {
			first = append(first, v)
		}
	}
	return first
}
