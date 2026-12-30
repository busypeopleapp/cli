package reminders_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	comment = "0199e000-0000-7000-8000-000000000030"
	thread  = "0199e000-0000-7000-8000-000000000031"
	task    = "0199e000-0000-7000-8000-000000000032"
)

// onDocument is a reminder of a date in a document without a name.
func onDocument(id string) map[string]any {
	return item(id, "mention", map[string]any{"user": me, "document": comment, "block": block})
}

// resolves answers what the document of onDocument is, beside the page
// Release plan and the task 42. It returns how many calls it had.
func resolves(f *testhelpers.SignedIn, document map[string]any) func() int {
	var mu sync.Mutex
	calls := 0
	f.Answer("POST /documents/resolve", http.StatusOK, func(*http.Request) any {
		mu.Lock()
		defer mu.Unlock()
		calls++
		empty := map[string]any{}
		return map[string]any{
			"documents": map[string]any{
				comment: document, page: map[string]any{"profile": "page", "name": "Release\x1b[2J plan"},
			},
			"tasks":  map[string]any{task: map[string]any{"number": 42, "name": "Ship it"}},
			"events": empty, "files": empty, "folders": empty, "groups": empty, "members": empty,
			"messages": empty, "projects": empty,
		}
	})
	return func() int {
		mu.Lock()
		defer mu.Unlock()
		return calls
	}
}

func commentOn(kind, id string) map[string]any {
	on := map[string]any{"document": nil, "task": nil, "thread": thread}
	on[kind] = id
	return map[string]any{"profile": "comment", "comment": on}
}

func TestShowPlaces(t *testing.T) {
	t.Parallel()
	opens := site + "/docs/" + comment + "/open"
	for name, tt := range map[string]struct {
		document        map[string]any
		kind, says, url string
		label           string
	}{
		"comment on a page": {
			commentOn("document", page), "comment", "A comment in Release plan",
			site + "/docs/" + page + "?thread=" + thread, "About",
		},
		"comment on a task": {
			commentOn("task", task), "comment", "A comment on #42 Ship it",
			site + "/tasks/42?thread=" + thread, "About",
		},
		"comment on a task that can't be read": {
			commentOn("task", other), "comment", "A comment", opens, "About",
		},
		"comment, older server": {map[string]any{"profile": "comment"}, "comment", "A comment", opens, "About"},
		"task": {
			map[string]any{"profile": "task_description"}, "task_description", "A task description",
			opens + "#block-" + block, "About",
		},
		"milestone": {
			map[string]any{"profile": "milestone_description"}, "milestone_description", "A milestone description",
			opens + "#block-" + block, "About",
		},
		"page without a name": {
			map[string]any{"profile": "page", "name": ""}, "page", "Untitled page", opens + "#block-" + block, "Page",
		},
		"not seen": {map[string]any{"restricted": true}, "page", "Untitled page", opens, "Page"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := signedIn(t, onDocument(reminder))
			resolves(f, tt.document)
			code, stdout, stderr := f.Run(t, "rem", "show", reminder)
			require.Equal(t, exitcode.OK, code, stderr)
			assert.Contains(t, stdout, "Title: "+tt.says+"\n")
			assert.Contains(t, stdout, tt.label+": "+tt.says+"\nLink: "+tt.url+"\n")
			code, stdout, stderr = f.Run(t, "rem", "show", reminder, "--jq", ".link")
			require.Equal(t, exitcode.OK, code, stderr)
			assert.JSONEq(t, `{"kind":"`+tt.kind+`","name":"`+tt.says+`","url":"`+tt.url+`"}`, stdout)
			var opened string
			f.Sys.OpenURL = func(link string) error { opened = link; return nil }
			code, _, stderr = f.Run(t, "rem", "show", reminder, "--web")
			require.Equal(t, exitcode.OK, code, stderr)
			assert.Equal(t, tt.url, opened)
		})
	}
}

func TestListPlaces(t *testing.T) {
	t.Parallel()
	f := signedIn(t, nil)
	calls := resolves(f, commentOn("document", page))
	f.Answer("GET /documents/reminders", http.StatusOK, map[string]any{"list": []any{
		onDocument(reminder), onDocument(other),
		item(page, "mention", map[string]any{"document": page, "document_name": "Specs"}),
	}})
	code, stdout, stderr := f.Run(t, "rem", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\tA comment in Release plan\tcomment\t")
	assert.Contains(t, stdout, "\tSpecs\tpage\t")
	assert.Equal(t, 2, calls(), "the comments, then their pages: none per row")

	// A server that can't resolve them: the list still shows.
	f.Answer("POST /documents/resolve", http.StatusNotFound, map[string]any{"type": "NotFound", "message": "no"})
	code, stdout, stderr = f.Run(t, "rem", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\tUntitled page\tpage\t")
}

// commentsShown stands in for bp docs and bp tasks: it says what it was given.
func commentsShown(name string) app.CommandFunc {
	return func(st *app.State) *cli.Command {
		return &cli.Command{Name: name, Commands: []*cli.Command{{
			Name: "comments", Commands: []*cli.Command{{
				Name: "list", Action: func(_ context.Context, cmd *cli.Command) error {
					return st.Printer.Message(nil, "Comments of "+name+" "+cmd.Args().First())
				},
			}},
		}}}
	}
}

func TestViewPlaces(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		document    map[string]any
		title, says string
	}{
		"page":         {commentOn("document", page), "A comment in Release plan", "Comments of docs " + page},
		"task":         {commentOn("task", task), "A comment on #42 Ship it", "Comments of tasks 42"},
		"older server": {map[string]any{"profile": "comment"}, "A comment", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testhelpers.SignIn(t, probe(t, func(u *user) {
				u.sees(tt.title, "comment")
				u.press(tea.KeyEnter)
				screen := u.sees("About", "w open on the web")
				if tt.says == "" {
					assert.NotContains(t, screen, "o open in bp", "where it is isn't known")
					return
				}
				u.press('o')
				u.sees(tt.says)
			}), commentsShown("docs"), commentsShown("tasks"))
			resolves(f, tt.document)
			f.Answer("GET /documents/reminders", http.StatusOK, map[string]any{"list": []any{onDocument(reminder)}})
			code, _, stderr := f.Run(t, "probe")
			require.Equal(t, exitcode.OK, code, stderr)
		})
	}
}

func TestViewGone(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	removed := false
	f := testhelpers.SignIn(t, probe(t, func(u *user) {
		u.sees("Call Ada")
		u.press(tea.KeyEnter)
		u.sees("d done")
		mu.Lock()
		removed = true
		mu.Unlock()
		u.press('d')
		screen := u.sees("no longer available", "Review")
		assert.NotContains(t, screen, "Call Ada", "the list is read again")
	}))
	f.Answer("GET /documents/reminders", http.StatusOK, func(*http.Request) any {
		mu.Lock()
		defer mu.Unlock()
		if removed {
			return map[string]any{"list": []any{item(other, "note", map[string]any{"user": me, "note": "Review"})}}
		}
		return map[string]any{"list": []any{mine("note", map[string]any{"note": "Call Ada"})}}
	})
	f.Answer("PATCH "+oneOf, http.StatusNotFound, map[string]any{"type": "NotFound", "message": "no"})
	code, _, stderr := f.Run(t, "probe")
	require.Equal(t, exitcode.OK, code, stderr)
}

func TestChangeGone(t *testing.T) {
	t.Parallel()
	f := signedIn(t, mine("note", map[string]any{"note": "Call Ada"}))
	f.Answer("PATCH "+oneOf, http.StatusNotFound, map[string]any{"type": "NotFound", "message": "no"})
	for _, args := range [][]string{
		{"rem", "done", reminder}, {"rem", "off", reminder}, {"rem", "edit", reminder, "--note", "Call Bob"},
	} {
		code, _, stderr := f.Run(t, args...)
		assert.Equal(t, exitcode.NotFound, code, args)
		assert.Contains(t, stderr, "no longer available", args)
	}
}
