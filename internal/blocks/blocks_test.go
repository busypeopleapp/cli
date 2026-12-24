package blocks_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/locales"
)

const ws = "01a25b43-0000-7000-8000-000000000001"

// link is a link of the workspace.
func link(kind, id string) string {
	return blocks.Scheme + kind + ":team.example.com:" + ws + ":" + id
}

// source answers from maps; settings are those of every text.
type source struct {
	names      map[string]string
	tasks      map[string]blocks.Task
	projects   map[string]blocks.Project
	files      map[string]blocks.File
	events     map[string]blocks.Event
	messages   map[string]blocks.Message
	prefetched []blocks.Ref
	list       []blocks.Task
	milestones []blocks.Milestone
	settings   []map[string]any
	queries    []blocks.Query
}

func (s *source) Target(l string) (string, string, bool) {
	rest, ok := strings.CutPrefix(l, blocks.Scheme)
	if !ok {
		return "", "", false
	}
	parts := strings.SplitN(rest, ":", 4)
	if len(parts) != 4 || parts[2] != ws {
		return "", "", false
	}
	return parts[0], parts[3], true
}

func (s *source) Prefetch(_ context.Context, refs []blocks.Ref) {
	s.prefetched = append(s.prefetched, refs...)
}

func (s *source) Message(_ context.Context, id string) (blocks.Message, bool) {
	m, ok := s.messages[id]
	return m, ok
}

func (s *source) Name(_ context.Context, kind, id string) (string, bool) {
	name, ok := s.names[kind+":"+id]
	return name, ok
}

func (s *source) Task(_ context.Context, id string) (blocks.Task, bool) {
	t, ok := s.tasks[id]
	return t, ok
}

func (s *source) Project(_ context.Context, id string) (blocks.Project, bool) {
	p, ok := s.projects[id]
	return p, ok
}

func (s *source) File(_ context.Context, id string) (blocks.File, bool) {
	f, ok := s.files[id]
	return f, ok
}

func (s *source) Event(_ context.Context, id string) (blocks.Event, bool) {
	e, ok := s.events[id]
	return e, ok
}

func (s *source) Tasks(_ context.Context, q blocks.Query) ([]blocks.Task, error) {
	s.queries = append(s.queries, q)
	if s.list == nil {
		return nil, errors.New("no list")
	}
	return s.list, nil
}

func (s *source) Milestones(context.Context, string) ([]blocks.Milestone, error) {
	return s.milestones, nil
}

func (s *source) Settings(string) []map[string]any {
	return s.settings
}

func english(t *testing.T) i18n.Locale {
	t.Helper()
	loc, err := i18n.Load(locales.Data, i18n.SourceLocale)
	require.NoError(t, err)
	return loc
}

func render(t *testing.T, src blocks.Source, markdown string) string {
	t.Helper()
	return blocks.Render(t.Context(), src, english(t), markdown)
}

func TestLinks(t *testing.T) {
	t.Parallel()
	src := &source{
		names: map[string]string{
			"member:ada": "Ada Lovelace", "group:devs": "devs", "page:plan": "Plan", "project:store": "Store",
		},
		tasks: map[string]blocks.Task{"t1": {ID: "t1", Number: 124, Name: "Ship the cart"}},
		files: map[string]blocks.File{"f1": {Name: "notes.pdf", Size: 1536}},
	}
	md := "Ask [@member](" + link("member", "ada") + ") and [@group](" + link("group", "devs") + ") about " +
		"[$task](" + link("task", "t1") + ") in [%project](" + link("project", "store") + "), see [the plan](" +
		link("page", "plan") + ").\n\n[notes.pdf](" + link("file", "f1") + ")\n"
	assert.Equal(t, "Ask **@Ada Lovelace** and **@devs** about **#124 Ship the cart** in **Store**, "+
		"see the plan (Plan).\n\n📎 notes.pdf (1.5 KB)\n", render(t, src, md))
}

func TestLinksLeftAlone(t *testing.T) {
	t.Parallel()
	other := blocks.Scheme + "member:other.example.com:01a25b43-0000-7000-8000-000000000002:ada"
	md := "![a chart](" + link("file", "f1") + "){width=320}\n\n" +
		"[@member](" + other + ") and [@member](" + link("member", "gone") + ")\n\n" +
		"`[@member](" + link("member", "ada") + ")`\n\n```\n[TOC] ==x==\n```\n"
	assert.Equal(t, "![a chart]("+link("file", "f1")+"){width=320}\n\n"+
		"[@member]("+other+") and **@member**\n\n"+
		"`[@member]("+link("member", "ada")+")`\n\n```\n[TOC] ==x==\n```\n",
		render(t, &source{}, md), "pictures, other workspaces, unknown targets, code")
}

func TestSyntax(t *testing.T) {
	t.Parallel()
	md := "# Plan\n\n[TOC]\n\n## Scope\n\n> [!WARNING]\n> Local only.\n\n> [!TIP] 🚀\n> Go.\n\n" +
		"<details>\n<summary>More</summary>\n\nHidden ==text== and <u>this</u>.\n\n</details>\n\n" +
		"| A | B |\n| --- | --- |\n| one<br>two | three |\n"
	assert.Equal(t, "# Plan\n\n- Plan\n  - Scope\n\n## Scope\n\n> ⚠️  **Warning**\n> Local only.\n\n"+
		"> 🚀 **Tip**\n> Go.\n\n\n**▸ More**\n\n\nHidden text and this.\n\n\n\n"+
		"| A | B |\n| --- | --- |\n| one / two | three |\n", render(t, &source{}, md))
}

func TestTodos(t *testing.T) {
	t.Parallel()
	src := &source{tasks: map[string]blocks.Task{
		"t1":  {ID: "t1", Number: 124, Done: true},
		"125": {ID: "t2", Number: 125},
	}}
	md := "- [ ] Write the notes {task=t1}\n- [x] Review {task=#125}\n- [ ] Gone {task=t9}\n- [ ] Plain \\{task=t1}\n"
	assert.Equal(t, "- [x] Write the notes (#124)\n- [ ] Review (#125)\n- [ ] Gone\n- [ ] Plain \\{task=t1}\n",
		render(t, src, md))
}

func TestTaskList(t *testing.T) {
	t.Parallel()
	due := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	src := &source{
		list: []blocks.Task{
			{Number: 124, Name: "Ship the cart", Status: "Doing", Assignee: "Ada", Due: &due},
			{Number: 125, Name: "Write | docs", Done: true},
			{Number: 126, Name: "Test"},
		},
		settings: []map[string]any{
			{"limit": float64(2), "columns": []any{"status", "milestone"}},
			{"groupBy": "assignee"},
		},
		tasks: map[string]blocks.Task{"t1": {ID: "t1", Number: 120, Name: "Epic"}},
	}
	md := "**Open work**\n\n[project.taskList](" + link("project", "store") + ")\n\n" +
		"[project.taskCounts](" + link("project", "store") + ")\n\n" +
		"[task.taskList](" + link("task", "t1") + ")\n"
	assert.Equal(t, "**Open work**\n\n"+
		"| # | NAME | STATUS | MILESTONE |\n| --- | --- | --- | --- |\n"+
		"| 124 | Ship the cart | Doing |  |\n| 125 | ~~Write \\| docs~~ |  |  |\n\n*and 1 more task*\n\n"+
		"| ASSIGNEE | TASKS |\n| --- | --- |\n| Ada | 1 |\n| (none) | 2 |\n\n"+
		"| # | NAME | STATUS | ASSIGNEE | DUE |\n| --- | --- | --- | --- | --- |\n"+
		"| 124 | Ship the cart | Doing | Ada | 2026-12-30 |\n| 125 | ~~Write \\| docs~~ |  |  |  |\n"+
		"| 126 | Test |  |  |  |\n", render(t, src, md))
	require.Len(t, src.queries, 3)
	assert.Equal(t, blocks.Query{Project: "store", Settings: src.settings[0]}, src.queries[0])
	assert.True(t, src.queries[1].All, "counts read every task")
	assert.Equal(t, "t1", src.queries[2].Parent, "a task's list lists its sub-tasks")
}

func TestProgressAndCards(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local)
	src := &source{
		list: []blocks.Task{{Done: true}, {Done: true}, {}, {}},
		milestones: []blocks.Milestone{
			{Name: "M1", Done: true}, {Name: "M2"},
		},
		settings: []map[string]any{nil, {"by": "milestones"}},
		tasks: map[string]blocks.Task{"t1": {
			ID:           "t1",
			Number:       124,
			Name:         "Ship the cart",
			Status:       "Doing",
			Assignee:     "Ada",
			SubTasks:     4,
			SubTasksDone: 1,
		}},
		projects: map[string]blocks.Project{"store": {
			Name: "Store", Slug: "store", Description: "The shop.\nMore.", OpenTasks: 12, Members: 1,
		}},
		events: map[string]blocks.Event{
			"e1": {Title: "Review", Location: "Room 1", Start: start, End: start.Add(time.Hour)},
		},
		messages: map[string]blocks.Message{
			"m1": {Author: "Ada", Chat: "#general", Body: "Ship it.\nToday.", At: start},
			"m2": {Private: true},
		},
	}
	md := "[project.progress](" + link("project", "store") + ")\n\n" +
		"[project.progress](" + link("project", "store") + ")\n\n" +
		"[task.progress](" + link("task", "t1") + ")\n\n" +
		"[task.card](" + link("task", "t1") + ")\n\n" +
		"[project.card](" + link("project", "store") + ")\n\n" +
		"[event](" + link("event", "e1") + ")\n\n" +
		"[message](" + link("message", "m1") + ")\n\n" +
		"[message](" + link("message", "m2") + ")\n\n" +
		"[message](" + link("message", "m3") + ")\n\n" +
		"[project.card](" + link("project", "gone") + ")\n"
	assert.Equal(t, "`██████████░░░░░░░░░░` 2/4 tasks done (50 %)\n\n"+
		"`██████████░░░░░░░░░░` 1/2 milestones done (50 %)\n\n"+
		"`█████░░░░░░░░░░░░░░░` 1/4 sub-tasks done (25 %)\n\n"+
		"> **#124 Ship the cart**  \n> Doing · Ada\n\n"+
		"> **Store** (store)  \n> The shop.  \n> 12 open tasks · 1 member\n\n"+
		"> 📅 **Review**  \n> 2026-12-22 09:00–10:00 · Room 1\n\n"+
		"> 💬 **Ada** in #general · 2026-12-22 09:00  \n> Ship it.  \n> Today.\n\n"+
		"> 💬 *A message of a private chat*\n\n"+
		"> 💬 *A message of a chat*\n\n"+
		"*[project]*\n", render(t, src, md))
	assert.Contains(t, src.prefetched, blocks.Ref{Kind: "message", ID: "m1"})
	assert.Len(t, src.prefetched, 7, "each target once: store, t1, e1, m1, m2, m3, gone")
}

func TestNothingToRender(t *testing.T) {
	t.Parallel()
	md := "# Title\n\nPlain text.\n"
	assert.Equal(t, md, blocks.Render(t.Context(), nil, english(t), md))
	assert.Equal(t, md, render(t, &source{}, md))
}
