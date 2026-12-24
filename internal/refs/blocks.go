package refs

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/paging"
)

const (
	// resolveBatch is the most references POST /documents/resolve takes.
	resolveBatch = 100
	// listBound is the most tasks a task widget reads: a list shows fewer,
	// counts and progress count up to it.
	listBound = 500
)

// Render rewrites markdown for the terminal (blocks.Render): its links
// and widgets read from the workspace.
func (r *Resolver) Render(ctx context.Context, markdown string) string {
	return blocks.Render(ctx, r.src, r.st.Locale, markdown)
}

// Excerpts names what the excerpts of a search refer to (blocks.Excerpts).
func (r *Resolver) Excerpts(ctx context.Context, excerpts []string) []string {
	return blocks.Excerpts(ctx, r.src, excerpts)
}

// source is the blocks.Source of a Resolver, which keeps what it read
// for the command's run.
type source struct {
	r  *Resolver
	mu sync.Mutex
	// resolved holds what POST /documents/resolve answered.
	resolved api.DocumentsResolveOutput
	// asked are the references already asked for.
	asked    map[blocks.Ref]bool
	members  map[uuid.UUID]string
	statuses map[uuid.UUID]map[uuid.UUID]string
	mstones  map[uuid.UUID]map[uuid.UUID]string
	numbers  map[string]*api.ProjectsTaskOutput
	// settings are the settings of the widgets of the texts read, by text.
	settings map[string][]map[string]any
}

func newSource(r *Resolver) *source {
	return &source{
		r: r, asked: map[blocks.Ref]bool{}, members: map[uuid.UUID]string{},
		statuses: map[uuid.UUID]map[uuid.UUID]string{}, mstones: map[uuid.UUID]map[uuid.UUID]string{},
		numbers: map[string]*api.ProjectsTaskOutput{}, settings: map[string][]map[string]any{},
		resolved: api.DocumentsResolveOutput{
			Documents: map[string]api.DocumentsResolvedDocument{}, Events: map[string]api.DocumentsResolvedEvent{},
			Files: map[string]api.DocumentsResolvedFile{}, Folders: map[string]api.DocumentsResolvedFolder{},
			Groups: map[string]api.DocumentsResolvedGroup{}, Members: map[string]api.DocumentsResolvedMember{},
			Messages: map[string]api.DocumentsResolvedMessage{}, Projects: map[string]api.DocumentsResolvedProject{},
			Tasks: map[string]api.DocumentsResolvedTask{},
		},
	}
}

// Target reads a link of the workspace: x-busypeople:<kind>:<domain>:
// <workspace>:<id>, whatever the domain (a port holds a colon).
func (s *source) Target(link string) (string, string, bool) {
	rest, ok := strings.CutPrefix(link, blocks.Scheme)
	if !ok {
		return "", "", false
	}
	kind, rest, _ := strings.Cut(rest, ":")
	_, id, ok := strings.Cut(rest, ":"+s.r.id.String()+":")
	return kind, id, ok && kind != "" && id != ""
}

// Prefetch resolves refs, 100 at a time, then the members they name.
func (s *source) Prefetch(ctx context.Context, refs []blocks.Ref) {
	var inputs []api.DocumentsReferenceInput
	s.mu.Lock()
	for _, ref := range refs {
		if in, ok := referenceInput(ref); ok && !s.asked[ref] {
			s.asked[ref] = true
			inputs = append(inputs, in)
		}
	}
	s.mu.Unlock()
	for chunk := range slices.Chunk(inputs, resolveBatch) {
		res, err := s.r.c.DocumentsResolvePostWithResponse(ctx,
			&api.DocumentsResolvePostParams{XBusypeopleWorkspace: s.r.id},
			api.DocumentsResolveInput{References: chunk})
		if err != nil || res.JSON200 == nil {
			continue
		}
		s.mu.Lock()
		merge(&s.resolved, res.JSON200)
		s.mu.Unlock()
	}
	s.mu.Lock()
	var people []uuid.UUID
	for _, t := range s.resolved.Tasks {
		if t.Assignee != nil {
			people = append(people, *t.Assignee)
		}
	}
	for _, m := range s.resolved.Messages {
		if m.Author != nil {
			people = append(people, *m.Author)
		}
		people = append(people, MentionedIDs(deref(m.Body))...)
	}
	s.mu.Unlock()
	s.memberNames(ctx, people)
}

// referenceInput is the input of POST /documents/resolve for ref: its id,
// and an event's occurrence.
func referenceInput(ref blocks.Ref) (api.DocumentsReferenceInput, bool) {
	kind := ref.Kind
	if kind == blocks.KindPage {
		kind = "document"
	}
	idText, occurrence, _ := strings.Cut(ref.ID, "/")
	id, err := uuid.Parse(idText)
	if err != nil {
		return api.DocumentsReferenceInput{}, false
	}
	in := api.DocumentsReferenceInput{Id: id, Kind: api.DocumentsReferenceInputKind(kind)}
	if at, errTime := time.Parse(time.RFC3339, occurrence); errTime == nil {
		in.Occurrence = &at
	}
	return in, true
}

// merge adds what from holds to into.
func merge(into, from *api.DocumentsResolveOutput) {
	maps.Copy(into.Documents, from.Documents)
	maps.Copy(into.Events, from.Events)
	maps.Copy(into.Files, from.Files)
	maps.Copy(into.Groups, from.Groups)
	maps.Copy(into.Members, from.Members)
	maps.Copy(into.Messages, from.Messages)
	maps.Copy(into.Projects, from.Projects)
	maps.Copy(into.Tasks, from.Tasks)
}

// visible tells whether a resolved item can be shown: not gone, not
// hidden from the caller.
func visible(deleted, restricted *bool) bool {
	return !deref(deleted) && !deref(restricted)
}

// Name is the name of a member, group, page or project, once resolved.
func (s *source) Name(ctx context.Context, kind, id string) (string, bool) {
	s.Prefetch(ctx, []blocks.Ref{{Kind: kind, ID: id}})
	s.mu.Lock()
	defer s.mu.Unlock()
	switch kind {
	case blocks.KindMember:
		m, ok := s.resolved.Members[id]
		if !ok || deref(m.Deleted) {
			return "", false
		}
		return PersonName(m.FirstName, m.LastName, m.Nickname, ""), true
	case blocks.KindGroup:
		g, ok := s.resolved.Groups[id]
		return deref(g.Name), ok && !deref(g.Deleted) && g.Name != nil
	case blocks.KindPage:
		d, ok := s.resolved.Documents[id]
		return deref(d.Name), ok && visible(d.Deleted, d.Restricted) && d.Name != nil
	case blocks.KindProject:
		p, ok := s.resolved.Projects[id]
		return deref(p.Name), ok && visible(p.Deleted, p.Restricted) && p.Name != nil
	}
	return "", false
}

// Task is a task by id, or by number (124, #124).
func (s *source) Task(ctx context.Context, id string) (blocks.Task, bool) {
	if _, err := uuid.Parse(id); err != nil {
		return s.taskByNumber(ctx, id)
	}
	s.Prefetch(ctx, []blocks.Ref{{Kind: blocks.KindTask, ID: id}})
	s.mu.Lock()
	t, ok := s.resolved.Tasks[id]
	s.mu.Unlock()
	if !ok || !visible(t.Deleted, t.Restricted) || t.Name == nil {
		return blocks.Task{}, false
	}
	task := blocks.Task{
		ID: id, Number: deref(t.Number), Name: *t.Name, Due: t.DueDate, Done: deref(t.Completed),
		Assignee: s.memberName(ctx, t.Assignee),
	}
	if t.Project != nil && t.Status != nil {
		task.Status = s.statusNames(ctx, *t.Project)[*t.Status]
	}
	return task, true
}

// Project is a project, by id.
func (s *source) Project(ctx context.Context, id string) (blocks.Project, bool) {
	p, err := s.r.Project(ctx, id)
	if err != nil {
		return blocks.Project{}, false
	}
	return blocks.Project{
		Name: p.Name, Slug: p.Slug, Description: deref(p.Description),
		OpenTasks: p.OpenedTasksCount, Members: p.MembersCount,
	}, true
}

// File is an attached file, by id.
func (s *source) File(ctx context.Context, id string) (blocks.File, bool) {
	s.Prefetch(ctx, []blocks.Ref{{Kind: blocks.KindFile, ID: id}})
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.resolved.Files[id]
	if !ok || !visible(f.Deleted, f.Restricted) {
		return blocks.File{}, false
	}
	return blocks.File{Name: deref(f.Name), Size: deref(f.Size)}, true
}

// Event is an event, or an occurrence (id/start).
func (s *source) Event(ctx context.Context, id string) (blocks.Event, bool) {
	s.Prefetch(ctx, []blocks.Ref{{Kind: blocks.KindEvent, ID: id}})
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.resolved.Events[id]
	if !ok || !visible(e.Deleted, e.Restricted) || e.Start == nil || e.End == nil {
		return blocks.Event{}, false
	}
	title := deref(e.Title)
	if deref(e.Busy) {
		title = s.r.st.Locale.Get("Busy")
	}
	return blocks.Event{
		Title: title, Location: deref(e.Location), Start: *e.Start, End: *e.End, AllDay: deref(e.AllDay),
	}, true
}

// Message is a message of a chat, by id.
func (s *source) Message(ctx context.Context, id string) (blocks.Message, bool) {
	s.Prefetch(ctx, []blocks.Ref{{Kind: blocks.KindMessage, ID: id}})
	s.mu.Lock()
	m, ok := s.resolved.Messages[id]
	s.mu.Unlock()
	if !ok || !visible(m.Deleted, m.Restricted) {
		return blocks.Message{}, false
	}
	if deref(m.Private) {
		return blocks.Message{Private: true}, true
	}
	msg := blocks.Message{Author: s.memberName(ctx, m.Author), Body: s.named(deref(m.Body))}
	if m.CreatedAt != nil {
		msg.At = *m.CreatedAt
	}
	if m.Chat != nil {
		switch {
		case m.Chat.Name != nil && *m.Chat.Name != "":
			msg.Chat = "#" + *m.Chat.Name
		case m.Chat.Peer != nil:
			msg.Chat = s.r.st.Locale.Get("a direct chat")
		}
	}
	return msg, true
}

// Tasks lists the tasks of a widget, at most listBound.
func (s *source) Tasks(ctx context.Context, q blocks.Query) ([]blocks.Task, error) {
	params := taskParams(q.Settings)
	params.XBusypeopleWorkspace = s.r.id
	project, err := uuid.Parse(q.Project)
	if q.Parent != "" {
		parent, errParent := s.parent(ctx, q.Parent)
		if errParent != nil {
			return nil, errParent
		}
		project, err = parent.Project, nil
		params.ParentTask = &parent.Id
	}
	if err != nil {
		return nil, s.r.st.Locale.Errorf("no project %s", q.Project)
	}
	var tasks []blocks.Task
	err = paging.Fetch(ctx, paging.Options{Limit: listBound},
		func(ctx context.Context, rng string) (paging.Page[api.ProjectsListedTaskOutput], error) {
			p := params
			p.Range = &rng
			res, errList := s.r.c.ProjectsIdTasksGetWithResponse(ctx, project, &p)
			if errList != nil {
				return paging.Page[api.ProjectsListedTaskOutput]{}, errList
			}
			return paging.Page[api.ProjectsListedTaskOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(t api.ProjectsListedTaskOutput) error {
			tasks = append(tasks, s.task(ctx, api.ProjectsTaskOutput{
				Id: t.Id, Number: t.Number, Name: t.Name, Project: t.Project, Status: t.Status,
				Assignee: t.Assignee, Milestone: t.Milestone, Labels: t.Labels, DueDate: t.DueDate,
				CompletedAt: t.CompletedAt, SubTasksCount: t.SubTasksCount, SubTasksDoneCount: t.SubTasksDoneCount,
			}))
			return nil
		})
	if err != nil {
		return nil, s.r.st.APIError(s.r.ws, err)
	}
	return tasks, nil
}

// taskParams are the params of GET /projects/{id}/tasks a widget's
// settings give: its filter, order and direction.
func taskParams(settings map[string]any) api.ProjectsIdTasksGetParams {
	var p api.ProjectsIdTasksGetParams
	filter, _ := settings["filter"].(map[string]any)
	p.Status = uuids(filter["status"])
	p.Assignee = uuids(filter["assignee"])
	p.Milestone = uuids(filter["milestone"])
	if labels, ok := filter["labels"].(string); ok && strings.TrimSpace(labels) != "" {
		p.Labels = &labels
	}
	if tags := uuids(filter["tag"]); tags != nil {
		values := make([]string, len(*tags))
		for i, t := range *tags {
			values[i] = t.String()
		}
		p.HasLabelValue = &values
	}
	if sprints, ok := filter["sprint"].([]any); ok {
		var list []string
		for _, sp := range sprints {
			switch v := sp.(type) {
			case string:
				list = append(list, v)
			case float64:
				list = append(list, strconv.FormatInt(int64(v), 10))
			}
		}
		p.Sprint = &list
	}
	if assigned, ok := filter["assigned"].(bool); ok {
		p.Assigned = &assigned
	}
	switch due := filter["due"].(type) {
	case string:
		if due == "none" {
			p.WithDue = new(false)
		}
	case map[string]any:
		p.DueAfter = date(due["after"])
		p.DueBefore = date(due["before"])
	}
	switch filter["completed"] {
	case "show":
		p.Completed = new(true)
	case "only":
		p.CompletedOnly = new(true)
	}
	if order, ok := settings["order"].(string); ok {
		p.Order = new(api.ProjectsIdTasksGetParamsOrder(order))
	}
	if desc, ok := settings["orderDesc"].(bool); ok {
		p.OrderDesc = &desc
	}
	return p
}

// uuids reads a list of ids; nil for none.
func uuids(v any) *[]uuid.UUID {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, item := range list {
		if s, isString := item.(string); isString {
			if id, err := uuid.Parse(s); err == nil {
				ids = append(ids, id)
			}
		}
	}
	return &ids
}

// date reads a date (2006-01-02); nil for none.
func date(v any) *time.Time {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil
	}
	return &t
}

// Milestones lists the milestones of a project.
func (s *source) Milestones(ctx context.Context, project string) ([]blocks.Milestone, error) {
	id, err := uuid.Parse(project)
	if err != nil {
		return nil, s.r.st.Locale.Errorf("no project %s", project)
	}
	res, err := s.r.c.ProjectsIdMilestonesGetWithResponse(ctx, id,
		&api.ProjectsIdMilestonesGetParams{XBusypeopleWorkspace: s.r.id})
	if err != nil {
		return nil, s.r.st.APIError(s.r.ws, err)
	}
	if res.JSON200 == nil {
		return nil, s.r.st.Locale.Errorf("no project %s", project)
	}
	milestones := make([]blocks.Milestone, len(res.JSON200.List))
	for i, m := range res.JSON200.List {
		milestones[i] = blocks.Milestone{Name: m.Name, Done: m.CompletedAt != nil}
	}
	return milestones, nil
}

// Settings are the settings of the widgets of markdown, when it was read
// with them (VersionMarkdown).
func (s *source) Settings(markdown string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings[markdown]
}

// taskByNumber is a task by number, with its sub-task counts.
func (s *source) taskByNumber(ctx context.Context, ref string) (blocks.Task, bool) {
	s.mu.Lock()
	t, known := s.numbers[ref]
	s.mu.Unlock()
	if !known {
		var err error
		if t, err = s.r.Task(ctx, ref); err != nil {
			t = nil
		}
		s.mu.Lock()
		s.numbers[ref] = t
		s.mu.Unlock()
	}
	if t == nil {
		return blocks.Task{}, false
	}
	return s.task(ctx, *t), true
}

// task is a task the API listed, its references named.
func (s *source) task(ctx context.Context, t api.ProjectsTaskOutput) blocks.Task {
	task := blocks.Task{
		ID: t.Id.String(), Number: t.Number, Name: t.Name, Due: t.DueDate, Done: t.CompletedAt != nil,
		SubTasks: deref(t.SubTasksCount), SubTasksDone: deref(t.SubTasksDoneCount),
		Assignee: s.memberName(ctx, t.Assignee),
	}
	if t.Status != nil {
		task.Status = s.statusNames(ctx, t.Project)[*t.Status]
	}
	if t.Milestone != nil {
		task.Milestone = s.milestoneNames(ctx, t.Project)[*t.Milestone]
	}
	for _, l := range t.Labels {
		task.Labels = append(task.Labels, l.Category.Name+"::"+l.Value.Name)
	}
	return task
}

// parent is the task a task list lists the sub-tasks of, by id.
func (s *source) parent(ctx context.Context, id string) (*api.ProjectsTaskOutput, error) {
	s.Prefetch(ctx, []blocks.Ref{{Kind: blocks.KindTask, ID: id}})
	s.mu.Lock()
	t, ok := s.resolved.Tasks[id]
	s.mu.Unlock()
	taskID, err := uuid.Parse(id)
	if !ok || t.Project == nil || err != nil {
		return nil, s.r.st.Locale.Errorf("no task %s", id)
	}
	return &api.ProjectsTaskOutput{Id: taskID, Project: *t.Project}, nil
}

// keepSettings keeps the settings of the widgets of content, the
// ProseMirror document markdown was written from, in order.
func (s *source) keepSettings(markdown string, content map[string]any) {
	var settings []map[string]any
	var walk func(node map[string]any)
	walk = func(node map[string]any) {
		if node["type"] == "widget" {
			attrs, _ := node["attrs"].(map[string]any)
			config, _ := attrs["config"].(map[string]any)
			settings = append(settings, config)
		}
		children, _ := node["content"].([]any)
		for _, c := range children {
			if child, ok := c.(map[string]any); ok {
				walk(child)
			}
		}
	}
	walk(content)
	if len(settings) == 0 {
		return
	}
	s.mu.Lock()
	s.settings[markdown] = settings
	s.mu.Unlock()
}

// memberName is the name of a member; empty for none.
func (s *source) memberName(ctx context.Context, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	s.memberNames(ctx, []uuid.UUID{*id})
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.members[*id]
}

// named is text, the body of a message, with the names of the members it
// mentions, which Prefetch read.
func (s *source) named(text string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return MentionNames(text, s.members)
}

// memberNames reads the names of the members ids it doesn't know.
func (s *source) memberNames(ctx context.Context, ids []uuid.UUID) {
	s.mu.Lock()
	known := maps.Clone(s.members)
	s.mu.Unlock()
	names, _ := s.r.MemberNames(ctx, known, ids...)
	s.mu.Lock()
	maps.Copy(s.members, names)
	s.mu.Unlock()
}

// statusNames are the names of the statuses of project, by id.
func (s *source) statusNames(ctx context.Context, project uuid.UUID) map[uuid.UUID]string {
	s.mu.Lock()
	names, known := s.statuses[project]
	s.mu.Unlock()
	if known {
		return names
	}
	names = map[uuid.UUID]string{}
	res, err := s.r.c.ProjectsIdTaskStatusesGetWithResponse(ctx, project,
		&api.ProjectsIdTaskStatusesGetParams{XBusypeopleWorkspace: s.r.id})
	if err == nil && res.JSON200 != nil {
		for _, st := range res.JSON200.List {
			names[st.Id] = st.Name
		}
	}
	s.mu.Lock()
	s.statuses[project] = names
	s.mu.Unlock()
	return names
}

// milestoneNames are the names of the milestones of project, by id.
func (s *source) milestoneNames(ctx context.Context, project uuid.UUID) map[uuid.UUID]string {
	s.mu.Lock()
	names, known := s.mstones[project]
	s.mu.Unlock()
	if known {
		return names
	}
	names = map[uuid.UUID]string{}
	res, err := s.r.c.ProjectsIdMilestonesGetWithResponse(ctx, project,
		&api.ProjectsIdMilestonesGetParams{XBusypeopleWorkspace: s.r.id})
	if err == nil && res.JSON200 != nil {
		for _, m := range res.JSON200.List {
			names[m.Id] = m.Name
		}
	}
	s.mu.Lock()
	s.mstones[project] = names
	s.mu.Unlock()
	return names
}
