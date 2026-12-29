// Package refs turns the references a person types (a project's slug,
// #124, a milestone's name, an email, me) into the API's objects, and
// completes them. Every command that names an object takes them.
package refs

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/session"
)

// FlagProject is the flag of the project, read by ProjectOf.
const FlagProject = "project"

// Me is the reference of the user signed in, wherever a member goes.
const Me = "me"

// Member is a member a reference names.
type Member struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email,omitempty"`
	Name  string    `json:"name,omitempty"`
}

// Label is a label value a reference names, with its category.
type Label struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Category     uuid.UUID `json:"category"`
	CategoryName string    `json:"category_name"`
}

// Resolver finds the objects references name, in a workspace.
type Resolver struct {
	st  *app.State
	ws  *session.Workspace
	c   *api.ClientWithResponses
	id  uuid.UUID
	src *source
	// private opens the messages and the files of the private chats.
	private *private.Chats
	// profiles are those of the members whose names were read.
	profiles *profiles
}

// New returns the Resolver of the workspace ws, reached through c (from
// st.Session). The Markdown st.Printer shows is then rewritten with it
// (Render): names for links, tables for widgets.
func New(st *app.State, ws *session.Workspace, c *api.ClientWithResponses) *Resolver {
	id, _ := uuid.Parse(ws.ID)
	r := &Resolver{st: st, ws: ws, c: c, id: id, private: private.New(st, ws, c, id)}
	r.profiles = &profiles{list: map[uuid.UUID]Profile{}}
	r.src = newSource(r)
	if st.Printer != nil {
		st.Printer.Rewrite(r.Render)
	}
	return r
}

// Workspace returns the id of the workspace, for the params of the API's
// calls.
func (r *Resolver) Workspace() uuid.UUID {
	return r.id
}

// Client returns the client of the workspace's session.
func (r *Resolver) Client() *api.ClientWithResponses {
	return r.c
}

// Private is the private chats of the workspace, which messages are read
// through.
func (r *Resolver) Private() *private.Chats {
	return r.private
}

// APIError is an error of the client, with its exit code and what to do.
func (r *Resolver) APIError(err error) error {
	return r.st.APIError(r.ws, err)
}

// ProjectOf returns the project reference of cmd: --project, else the
// default-project preference, else a usage error.
func ProjectOf(st *app.State, cmd *cli.Command) (string, error) {
	if p := cmd.String(FlagProject); p != "" {
		return p, nil
	}
	if st.Config != nil && st.Config.DefaultProject != "" {
		return st.Config.DefaultProject, nil
	}
	return "", app.UsageError{Err: st.Locale.Errorf(
		"give the project with --project, or set one with bp config set default-project <slug>",
	)}
}

// ProjectGroup returns the project group of ref: its slug or id.
func (r *Resolver) ProjectGroup(
	ctx context.Context,
	ref string,
) (*api.ProjectgroupsProjectGroupWithProjectsOutput, error) {
	notFound := r.st.Locale.Errorf("no project group %s in %s: see bp pg ls", ref, r.ws.Host)
	if id, err := uuid.Parse(ref); err == nil {
		res, errGet := r.c.ProjectGroupsIdGetWithResponse(
			ctx,
			id,
			&api.ProjectGroupsIdGetParams{XBusypeopleWorkspace: r.id},
		)
		return found(r, errGet,
			jsonOf(res, func() *api.ProjectgroupsProjectGroupWithProjectsOutput { return res.JSON200 }), notFound)
	}
	res, err := r.c.ProjectGroupsBySlugSlugGetWithResponse(
		ctx, ref, &api.ProjectGroupsBySlugSlugGetParams{XBusypeopleWorkspace: r.id},
	)
	return found(r, err,
		jsonOf(res, func() *api.ProjectgroupsProjectGroupWithProjectsOutput { return res.JSON200 }), notFound)
}

// Project returns the project of ref: its slug or id.
func (r *Resolver) Project(ctx context.Context, ref string) (*api.ProjectsProjectOutput, error) {
	notFound := r.st.Locale.Errorf("no project %s in %s: see bp p ls", ref, r.ws.Host)
	if id, err := uuid.Parse(ref); err == nil {
		res, errGet := r.c.ProjectsIdGetWithResponse(ctx, id, &api.ProjectsIdGetParams{XBusypeopleWorkspace: r.id})
		return found(r, errGet, jsonOf(res, func() *api.ProjectsProjectOutput { return res.JSON200 }), notFound)
	}
	res, err := r.c.ProjectsBySlugSlugGetWithResponse(
		ctx,
		ref,
		&api.ProjectsBySlugSlugGetParams{XBusypeopleWorkspace: r.id},
	)
	return found(r, err, jsonOf(res, func() *api.ProjectsProjectOutput { return res.JSON200 }), notFound)
}

// TaskNumber returns the number of a task reference: 124 or #124.
func TaskNumber(ref string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimPrefix(ref, "#"), 10, 64)
	return n, err == nil && n > 0
}

// Task returns the task of ref: its number in the workspace, # optional.
func (r *Resolver) Task(ctx context.Context, ref string) (*api.ProjectsTaskOutput, error) {
	n, ok := TaskNumber(ref)
	if !ok {
		return nil, app.UsageError{Err: r.st.Locale.Errorf("%s is not a task number, such as #124", ref)}
	}
	res, err := r.c.ProjectsTasksByNumberNumberGetWithResponse(
		ctx, n, &api.ProjectsTasksByNumberNumberGetParams{XBusypeopleWorkspace: r.id},
	)
	return found(r, err, jsonOf(res, func() *api.ProjectsTaskOutput { return res.JSON200 }),
		r.st.Locale.Errorf("no task #%d in %s", n, r.ws.Host))
}

// Milestone returns the milestone of project that ref names: its name
// (case ignored) or id.
func (r *Resolver) Milestone(ctx context.Context, project uuid.UUID, ref string) (*api.ProjectsMilestoneOutput, error) {
	res, err := r.c.ProjectsIdMilestonesGetWithResponse(
		ctx, project, &api.ProjectsIdMilestonesGetParams{XBusypeopleWorkspace: r.id},
	)
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	return Pick(r.st.Locale, ref, res.JSON200.List,
		func(m api.ProjectsMilestoneOutput) (uuid.UUID, []string) { return m.Id, []string{m.Name} },
		r.st.Locale.Errorf("no milestone %s in this project: see bp ms ls", ref))
}

// Sprint returns the sprint of project that ref names: its number, or
// current.
func (r *Resolver) Sprint(ctx context.Context, project uuid.UUID, ref string) (*api.ProjectsSprintOutput, error) {
	upcoming := int32(52)
	sprints, err := all(ctx, func(ctx context.Context, rng string) (paging.Page[api.ProjectsSprintOutput], error) {
		res, err := r.c.ProjectsIdSprintsGetWithResponse(ctx, project, &api.ProjectsIdSprintsGetParams{
			XBusypeopleWorkspace: r.id, Upcoming: &upcoming, Range: &rng,
		})
		if err != nil {
			return paging.Page[api.ProjectsSprintOutput]{}, err
		}
		return paging.Page[api.ProjectsSprintOutput]{
			Items: paging.Body(
				res.JSON200,
				res.JSON206,
			).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	n, isNumber := TaskNumber(ref)
	for _, s := range sprints {
		if (ref == "current" && s.Current) || (isNumber && s.Number == n) {
			return &s, nil
		}
	}
	return nil, exitcode.New(exitcode.NotFound, r.st.Locale.Errorf(
		"no sprint %s in this project: give its number, or current", ref,
	))
}

// Board returns the board of project that ref names: its name, slug or
// id.
func (r *Resolver) Board(ctx context.Context, project uuid.UUID, ref string) (*api.ProjectsBoardOutput, error) {
	boards, err := all(ctx, func(ctx context.Context, rng string) (paging.Page[api.ProjectsBoardOutput], error) {
		res, err := r.c.ProjectsIdBoardsGetWithResponse(ctx, project, &api.ProjectsIdBoardsGetParams{
			XBusypeopleWorkspace: r.id, Range: &rng,
		})
		if err != nil {
			return paging.Page[api.ProjectsBoardOutput]{}, err
		}
		return paging.Page[api.ProjectsBoardOutput]{
			Items: paging.Body(
				res.JSON200,
				res.JSON206,
			).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	return Pick(r.st.Locale, ref, boards,
		func(b api.ProjectsBoardOutput) (uuid.UUID, []string) { return b.Id, []string{b.Name, b.Slug} },
		r.st.Locale.Errorf("no board %s in this project: see bp p boards", ref))
}

// Status returns the task status of project that ref names: its name or
// id.
func (r *Resolver) Status(
	ctx context.Context,
	project uuid.UUID,
	ref string,
) (*api.StatusesrestTaskStatusOutput, error) {
	res, err := r.c.ProjectsIdTaskStatusesGetWithResponse(
		ctx, project, &api.ProjectsIdTaskStatusesGetParams{XBusypeopleWorkspace: r.id},
	)
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	return Pick(r.st.Locale, ref, res.JSON200.List,
		func(s api.StatusesrestTaskStatusOutput) (uuid.UUID, []string) { return s.Id, []string{s.Name} },
		r.st.Locale.Errorf("no status %s in this project: see bp p statuses", ref))
}

// Label returns the label value of project that ref names: category::value,
// a value's name when only one category has it, or its id.
func (r *Resolver) Label(ctx context.Context, project uuid.UUID, ref string) (*Label, error) {
	res, err := r.c.ProjectsIdLabelsGetWithResponse(
		ctx,
		project,
		&api.ProjectsIdLabelsGetParams{XBusypeopleWorkspace: r.id},
	)
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	category, value, scoped := strings.Cut(ref, "::")
	if !scoped {
		category, value = "", ref
	}
	var labels []Label
	for _, c := range res.JSON200.List {
		if scoped && !strings.EqualFold(c.Name, category) &&
			(c.Short == nil || !strings.EqualFold(*c.Short, category)) {
			continue
		}
		for _, v := range deref(c.Values) {
			labels = append(labels, Label{ID: v.Id, Name: v.Name, Category: c.Id, CategoryName: c.Name})
		}
	}
	return Pick(r.st.Locale, value, labels,
		func(l Label) (uuid.UUID, []string) { return l.ID, []string{l.Name} },
		r.st.Locale.Errorf("no label %s in this project: see bp p labels", ref))
}

// Member returns the member ref names: me, an email, an id, or a name
// (first and last, or nickname) only one member has.
func (r *Resolver) Member(ctx context.Context, ref string) (*Member, error) {
	if ref == Me {
		return r.me(ctx)
	}
	if id, err := uuid.Parse(ref); err == nil {
		return &Member{ID: id}, nil
	}
	params := &api.WorkspacesMembersGetParams{XBusypeopleWorkspace: r.id}
	if strings.Contains(ref, "@") {
		params.Email = &ref
	} else {
		params.Text = &ref
	}
	res, err := r.c.WorkspacesMembersGetWithResponse(ctx, params)
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	members := make([]Member, 0, len(paging.Body(res.JSON200, res.JSON206).List))
	for _, m := range paging.Body(res.JSON200, res.JSON206).List {
		if !m.Removed {
			members = append(members, Member{ID: m.UserId, Email: m.Email, Name: MemberName(m)})
		}
	}
	return Pick(r.st.Locale, ref, members,
		func(m Member) (uuid.UUID, []string) { return m.ID, []string{m.Email, m.Name} },
		r.st.Locale.Errorf("no member %s in %s", ref, r.ws.Host))
}

// MembersNamed are the members, MaxValues at most, with a word of their
// name, nickname or email starting with text.
func (r *Resolver) MembersNamed(ctx context.Context, text string) ([]Member, error) {
	rng := paging.Range(0, MaxValues)
	params := &api.WorkspacesMembersGetParams{XBusypeopleWorkspace: r.id, Range: &rng}
	if len([]rune(text)) >= minMemberText {
		params.Text = &text
	}
	res, err := r.c.WorkspacesMembersGetWithResponse(ctx, params)
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	var members []Member
	for _, m := range paging.Body(res.JSON200, res.JSON206).List {
		name := MemberName(m)
		starts := func(word string) bool {
			return len(word) >= len(text) && strings.EqualFold(word[:len(text)], text)
		}
		// The server matches accents too: what it found is taken as it is.
		if !m.Removed && (params.Text != nil || starts(m.Email) || slices.ContainsFunc(strings.Fields(name), starts)) {
			members = append(members, Member{ID: m.UserId, Email: m.Email, Name: name})
		}
	}
	return members, nil
}

// minMemberText is the shortest text the server searches members with.
const minMemberText = 3

// ProjectPeople names the members of a project, by user id: first and
// last names, else nickname, else email. A failure leaves names out:
// callers show ids instead.
func (r *Resolver) ProjectPeople(ctx context.Context, project uuid.UUID) map[uuid.UUID]string {
	names := map[uuid.UUID]string{}
	_ = paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rng string) (paging.Page[api.ProjectsProjectMemberOutput], error) {
			res, err := r.c.ProjectsIdMembersGetWithResponse(ctx, project, &api.ProjectsIdMembersGetParams{
				XBusypeopleWorkspace: r.id, Range: &rng,
			})
			if err != nil {
				return paging.Page[api.ProjectsProjectMemberOutput]{}, err
			}
			return paging.Page[api.ProjectsProjectMemberOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(m api.ProjectsProjectMemberOutput) error {
			names[m.UserId] = PersonName(m.FirstName, m.LastName, m.Nickname, m.Email)
			return nil
		})
	return names
}

// MembersBatch is how many members one call of MemberNames reads: the
// server's most.
const MembersBatch = 50

// MemberNames names the members of ids, by user id, adding to names
// (which it returns, made when nil); members gone are left out.
func (r *Resolver) MemberNames(
	ctx context.Context,
	names map[uuid.UUID]string,
	ids ...uuid.UUID,
) (map[uuid.UUID]string, error) {
	if names == nil {
		names = map[uuid.UUID]string{}
	}
	var missing []uuid.UUID
	for _, id := range ids {
		if _, known := names[id]; !known && !slices.Contains(missing, id) {
			missing = append(missing, id)
		}
	}
	for chunk := range slices.Chunk(missing, MembersBatch) {
		res, err := r.c.WorkspacesMembersBatchGetWithResponse(ctx,
			&api.WorkspacesMembersBatchGetParams{XBusypeopleWorkspace: r.id, UserId: &chunk})
		if err != nil {
			return names, r.st.APIError(r.ws, err)
		}
		r.profiles.keep(res.JSON200.List)
		for _, m := range res.JSON200.List {
			names[m.UserId] = MemberName(m)
		}
	}
	return names, nil
}

// MemberName returns the name of a member: first and last names, else
// the nickname, else the email.
func MemberName(m api.WorkspacesWorkspaceMemberOutput) string {
	return PersonName(m.FirstName, m.LastName, m.Nickname, m.Email)
}

// PersonName returns the name of someone the API describes: first and
// last names, else the nickname, else the email.
func PersonName(first, last, nickname *string, email string) string {
	name := strings.TrimSpace(deref(first) + " " + deref(last))
	switch {
	case name != "":
		return name
	case deref(nickname) != "":
		return *nickname
	default:
		return email
	}
}

// Pick returns the item of items whose id is ref, else the only one with
// a name equal to ref (case ignored), as keys gives them. None is
// notFound, with exit code 4; several are a usage error naming their ids.
func Pick[T any](
	loc i18n.Locale,
	ref string,
	items []T,
	keys func(T) (uuid.UUID, []string),
	notFound error,
) (*T, error) {
	id, errID := uuid.Parse(ref)
	var matches []int
	for i, item := range items {
		itemID, names := keys(item)
		if errID == nil && itemID == id {
			return &items[i], nil
		}
		if slices.ContainsFunc(names, func(n string) bool { return n != "" && strings.EqualFold(n, ref) }) {
			matches = append(matches, i)
		}
	}
	switch len(matches) {
	case 0:
		return nil, exitcode.New(exitcode.NotFound, notFound)
	case 1:
		return &items[matches[0]], nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		itemID, _ := keys(items[m])
		ids[i] = itemID.String()
	}
	return nil, app.UsageError{Err: loc.Errorf(
		"%s names several: give one of their ids, %s", ref, strings.Join(ids, ", "),
	)}
}

// me is the user. BP_TOKEN alone doesn't say whose it is: the server does.
func (r *Resolver) me(ctx context.Context) (*Member, error) {
	if r.ws.UserID == "" {
		res, err := r.c.SessionsGetWithResponse(ctx)
		if err != nil {
			return nil, r.APIError(err)
		}
		if res.JSON200 != nil && res.JSON200.User != nil {
			r.ws.UserID, r.ws.Email = res.JSON200.User.Id.String(), string(res.JSON200.User.Email)
		}
	}
	id, err := uuid.Parse(r.ws.UserID)
	if err != nil {
		return nil, r.st.SignInAgain(r.ws)
	}
	return &Member{ID: id, Email: r.ws.Email}, nil
}

// found returns item, or the error of the call: notFound for a 404 or no
// answer, an API error otherwise.
func found[T any](r *Resolver, err error, item *T, notFound error) (*T, error) {
	switch {
	case err == nil && item != nil:
		return item, nil
	case err == nil || errors.Is(err, api.ErrNotFound):
		return nil, exitcode.New(exitcode.NotFound, notFound)
	default:
		return nil, r.st.APIError(r.ws, err)
	}
}

// jsonOf returns get() when res is there: a failed call has none.
func jsonOf[R any, T any](res *R, get func() *T) *T {
	if res == nil {
		return nil
	}
	return get()
}

// all fetches every page of a list.
func all[T any](ctx context.Context, fetch func(ctx context.Context, rng string) (paging.Page[T], error)) ([]T, error) {
	return collect(ctx, paging.Options{All: true}, fetch)
}

// collect fetches the items of a list opts asks for.
func collect[T any](
	ctx context.Context,
	opts paging.Options,
	fetch func(ctx context.Context, rng string) (paging.Page[T], error),
) ([]T, error) {
	var items []T
	err := paging.Fetch(ctx, opts, fetch, func(item T) error {
		items = append(items, item)
		return nil
	})
	return items, err
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
