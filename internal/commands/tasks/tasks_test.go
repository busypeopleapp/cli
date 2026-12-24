package tasks_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/tasks"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	storePath = "/projects/" + testhelpers.StoreID
	task1ID   = "0199b000-0000-7000-8000-000000000701"
	task2ID   = "0199b000-0000-7000-8000-000000000702"
	task3ID   = "0199b000-0000-7000-8000-000000000703"
	docID     = "0199b000-0000-7000-8000-000000000801"
	versionID = "0199b000-0000-7000-8000-000000000802"
)

// task is a task of store as the routes about one task give it.
func task(id string, n int, name string, fields map[string]any) map[string]any {
	out := map[string]any{
		"id": id, "number": n, "name": name, "project": testhelpers.StoreID, "position": 0,
		"comments_count": 0, "labels": []any{}, "created_at": "2026-12-01T10:00:00Z",
		"updated_at": "2026-12-01T10:00:00Z", "created_via_app": nil, "updated_via_app": nil,
	}
	maps.Copy(out, fields)
	return out
}

var writeNotes = task(task1ID, 1, "Write the notes", map[string]any{
	"assignee": testhelpers.UserID, "due_date": "2026-12-24T12:00:00Z", "milestone": testhelpers.MilestoneID,
	"sprint": 2, "description_document": docID, "comments_count": 2, "created_by": testhelpers.UserID,
	"labels": []any{map[string]any{
		"id":       testhelpers.HighID,
		"category": map[string]any{"id": testhelpers.PriorityID, "name": "priority", "short": "P"},
		"value":    map[string]any{"id": testhelpers.HighID, "name": "high"},
	}},
	"todo_pages": []any{map[string]any{"id": docID, "name": "Release notes"}},
})

// sent returns the bodies of the requests that had one.
func sent(f *testhelpers.SignedIn) []string {
	var out []string
	for _, b := range f.Bodies() {
		if b != "" {
			out = append(out, b)
		}
	}
	return out
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	return testhelpers.SignIn(t, tasks.Command)
}

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	run := func(args ...string) string {
		code, stdout, stderr := f.Run(t, append([]string{"t", "ls", "--project", "store"}, args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		return stdout
	}
	assert.Equal(t, "TASK\tNAME\tSTATUS\tASSIGNEE\tDUE\n"+
		"#1\tWrite the notes\tto do\tAda Lovelace\t2026-12-24\n"+
		"#2\tShip the cart\tTo do\t-\t-\n"+
		"#3\tPick a logo\tDoing\tBob Martin\t-\n", run())
	assert.Equal(t, "#3\n", strings.Join(strings.Fields(run("-q", "--status", "doing")), "\n")+"\n")
	assert.Equal(t, "#1\n", strings.Join(strings.Fields(run("-q", "--status", "todo")), "\n")+"\n")
	assert.Equal(t, "#1 #3", strings.Join(strings.Fields(run("-q", "--milestone", "M1 auth")), " "))
	assert.Contains(t, run("-c"), "#4\tSet up the shop\tdone\t-\t-\n")
	assert.Equal(t, "#1 #2 #3", strings.Join(strings.Fields(run("-q", "--sprint", "current")), " "))

	// The filters the fake doesn't apply: the query bp sends.
	f.Answer("GET "+storePath+"/tasks", http.StatusOK, map[string]any{"list": []any{}})
	run("--assignee", "none", "--label", "P::high", "--label", "size::high", "--due-before", "2026-12-31",
		"--sprint", "none", "--top-level", "--archived", "--sort", "due_date", "--desc")
	query := f.Calls()[0].Query
	for _, part := range []string{
		"assigned=false", "has_label_value=size%3A%3Ahigh", "with_sprint=false", "top_level_only=true",
		"archived=true", "order=due_date", "order_desc=true", "due_before=2026-12-31T23%3A59%3A59",
	} {
		assert.Contains(t, query, part)
	}

	code, _, stderr := f.Run(t, "t", "ls", "--project", "store", "--label", "high")
	assert.Equal(t, exitcode.Usage, code, "high is a value of two categories")
	assert.Contains(t, stderr, "high")
	code, _, _ = f.Run(t, "t", "ls", "--project", "store", "--sprint", "soon")
	assert.Equal(t, exitcode.Usage, code)
	code, _, _ = f.Run(t, "t", "ls")
	assert.Equal(t, exitcode.Usage, code)
}

// "Without" and other values of a filter list the tasks of both.
func TestListMixed(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "t", "ls", "--project", "store", "-q", "--status", "todo", "--status", "doing")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "#1\n#3\n", stdout)

	// Every flag sends both parameters. An empty list stays one request.
	f.Answer("GET "+storePath+"/tasks", http.StatusOK, map[string]any{"list": []any{}})
	for _, tc := range []struct{ flag, none, value, without, with string }{
		{"--assignee", "none", "me", "assigned=false", "assignee=" + testhelpers.UserID},
		{"--status", "todo", "doing", "with_status=false", "status="},
		{"--milestone", "none", "M1 auth", "with_milestone=false", "milestone=" + testhelpers.MilestoneID},
		{"--sprint", "none", "current", "with_sprint=false", "sprint=current"},
	} {
		before := len(f.Calls())
		code, stdout, stderr = f.Run(t, "t", "ls", "--project", "store", tc.flag, tc.value, tc.flag, tc.none)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Empty(t, stdout)
		var queries []string
		for _, c := range f.Calls()[before:] {
			if c.Path == storePath+"/tasks" {
				queries = append(queries, "&"+c.Query)
			}
		}
		require.Len(t, queries, 1)
		assert.Contains(t, queries[0], "&"+tc.without)
		assert.Contains(t, queries[0], "&"+tc.with)
	}
}

func TestMineAndSearch(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "t", "mine")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "TASK\tNAME\tPROJECT\tSTATUS\tDUE\n"+
		"#1\tWrite the notes\tstore\tto do\t-\n#2\tShip the cart\tstore\tto do\t-\n", stdout)
	code, stdout, stderr = f.Run(t, "t", "mine", "-L", "1", "-q")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "#1\n", stdout, "a part of the list, which the server answers with 206")
	code, stdout, stderr = f.Run(t, "t", "mine", "--project", "store", "-L", "1", "-q")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "#1\n", stdout)
	code, stdout, _ = f.Run(t, "t", "mine", "--project", "site", "-q")
	require.Equal(t, exitcode.OK, code)
	assert.Empty(t, stdout)

	found := task(task3ID, 3, "Pick a logo", map[string]any{
		"project":      map[string]any{"id": testhelpers.StoreID, "slug": "store", "name": "Store"},
		"completed_at": "2026-12-10T10:00:00Z", "excerpt": "a \u0002logo\u0003",
	})
	f.Answer("GET /projects/tasks/search", http.StatusOK, map[string]any{"list": []any{found}})
	code, stdout, stderr = f.Run(t, "t", "search", "logo", "pick", "--open")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "TASK\tNAME\tPROJECT\tSTATUS\n#3\tPick a logo\tstore\tdone\n", stdout)
	assert.Equal(t, "q=logo%20pick&open=true", f.Calls()[0].Query)
}

// TestCompletePartialList completes task numbers when there are more than
// one page of them: the server answers 206.
func TestCompletePartialList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /projects/tasks/mine", http.StatusPartialContent, map[string]any{"list": []any{
		task(task3ID, 3, "Pick a logo", map[string]any{
			"project": map[string]any{"id": testhelpers.StoreID, "slug": "store", "name": "Store"},
		}),
	}})
	code, stdout, stderr := f.Run(t, "t", "show", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "3:#3 Pick a logo (store)")
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /projects/tasks/by_number/1", http.StatusOK, writeNotes)
	f.Answer("GET /documents/"+docID+"/versions", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": versionID, "document": docID, "version": 3, "diff": map[string]any{}, "via_app": nil,
		"created_at": "2026-12-02T10:00:00Z",
	}}})
	f.Answer("GET /documents/"+docID+"/versions/"+versionID, http.StatusOK, map[string]any{
		"id": versionID, "document": docID, "version": 3, "diff": map[string]any{}, "via_app": nil,
		"created_at": "2026-12-02T10:00:00Z", "content": map[string]any{}, "markdown": "Every **note**.\n",
	})
	code, stdout, stderr := f.Run(t, "t", "show", "#1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "# #1 Write the notes\n\n"+
		"- **Project:** store\n"+
		"- **Status:** to do\n"+
		"- **Assignee:** Ada Lovelace\n"+
		"- **Due:** 2026-12-24\n"+
		"- **Milestone:** M1 auth\n"+
		"- **Sprint:** 2\n"+
		"- **Labels:** P::high\n"+
		"- **Comments:** 2\n"+
		"- **Created:** 2026-12-01 by Ada Lovelace\n"+
		"\n## Description\n\nEvery **note**.\n"+
		"\n## Pages\n\n- Release notes\n", stdout)
	assert.Equal(t, "markdown=true", f.Calls()[2].Query)

	code, stdout, stderr = f.Run(t, "t", "show", "1", "--jq", ".description")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"Every **note**.\\n\"\n", stdout)

	code, _, _ = f.Run(t, "t", "show", "#99")
	assert.Equal(t, exitcode.NotFound, code)
	code, _, _ = f.Run(t, "t", "show", "abc")
	assert.Equal(t, exitcode.Usage, code)
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	created := task(task1ID, 5, "Fix the cart", nil)
	f.Answer("POST "+storePath+"/tasks", http.StatusCreated, created)
	f.Sys.Stdin = "Steps to *reproduce*.\n"
	code, _, stderr := f.Run(t, "t", "create", "Fix", "the", "cart", "--project", "store", "-s", "Doing",
		"-a", "me", "-l", "P::high", "-l", "size::high", "--sprint", "current", "-F", "-")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "task #5 created: Fix the cart")
	assert.JSONEq(t, `{
		"name": "Fix the cart", "status": "`+testhelpers.DoingID+`", "assignee": "`+testhelpers.UserID+`",
		"labels": ["`+testhelpers.HighID+`", "`+testhelpers.SizeHighID+`"], "sprint": 2,
		"description_markdown": "Steps to *reproduce*.\n"
	}`, sent(f)[0])

	// A sub-task goes in its parent's project, without --project.
	f.Answer("GET /projects/tasks/by_number/2", http.StatusOK, task(task2ID, 2, "Ship the cart", nil))
	code, _, stderr = f.Run(t, "t", "create", "Pay", "--parent", "2", "--body", "")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t, `{"name": "Pay", "parent_task": "`+task2ID+`"}`, sent(f)[1])

	// The editor writes the description.
	f.Env["VISUAL"] = testhelpers.Editor(t, "Written in the editor.")
	code, _, stderr = f.Run(t, "t", "create", "Ship", "--project", "store", "-e")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, sent(f)[2], "Written in the editor.")

	// Its next weekday, in English or in French.
	for _, day := range []string{"friday", "vendredi"} {
		code, _, stderr = f.Run(t, "t", "create", "Ship", "--project", "store", "--body", "", "--due", day)
		require.Equal(t, exitcode.OK, code, stderr)
		var in struct {
			Due time.Time `json:"due_date"`
		}
		bodies := sent(f)
		require.NoError(t, json.Unmarshal([]byte(bodies[len(bodies)-1]), &in))
		assert.Equal(t, time.Friday, in.Due.Local().Weekday(), day)
		assert.True(t, in.Due.After(time.Now()))
	}

	for _, args := range [][]string{
		{"create", "--project", "store"},
		{"create", "X", "--project", "store", "-b", "a", "-e"},
		{"create", "X", "--project", "store", "--due", "someday"},
		{"create", "X", "--project", "store", "--due", "2s"},
		{"ls", "--project", "store", "--due-before", "2s"},
	} {
		code, _, _ = f.Run(t, append([]string{"t"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /projects/tasks/by_number/1", http.StatusOK, writeNotes)
	f.Answer("PATCH "+storePath+"/tasks/"+task1ID, http.StatusOK, writeNotes)
	f.Answer("GET /documents/"+docID+"/versions", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": versionID, "document": docID, "version": 3, "diff": map[string]any{}, "via_app": nil,
		"created_at": "2026-12-02T10:00:00Z",
	}}})
	f.Answer("GET /documents/"+docID+"/versions/"+versionID, http.StatusOK, map[string]any{
		"id": versionID, "document": docID, "version": 3, "diff": map[string]any{}, "via_app": nil,
		"created_at": "2026-12-02T10:00:00Z", "content": map[string]any{}, "markdown": "Old.\n",
	})
	f.Answer("POST /documents/"+docID+"/versions", http.StatusCreated, map[string]any{
		"id": versionID, "document": docID, "version": 4, "diff": map[string]any{}, "via_app": nil,
		"created_at": "2026-12-02T10:00:00Z",
	})
	code, _, stderr := f.Run(t, "t", "edit", "1", "-N", "Write the release notes", "-a", "none",
		"-s", "todo", "--add-label", "P::low", "--rm-label", "P::high", "--due", "none")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "task #1 changed")
	// Only the fields given, null for none and todo.
	assert.JSONEq(t, `{
		"name": "Write the release notes", "assignee": null, "status": null, "due_date": null,
		"labels": ["`+testhelpers.LowID+`"]
	}`, sent(f)[0])

	code, _, stderr = f.Run(t, "t", "edit", "1", "-b", "New.")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t, `{"markdown": "New.", "base_version": 3}`, sent(f)[1])

	// The editor, left as it was: nothing changes.
	f.Env["VISUAL"] = testhelpers.Editor(t, "")
	code, _, stderr = f.Run(t, "t", "edit", "1", "-e")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "task #1 unchanged")
	assert.Len(t, sent(f), 2)

	code, _, _ = f.Run(t, "t", "edit", "1")
	assert.Equal(t, exitcode.Usage, code)
}

func TestBatchAndToggles(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PUT "+storePath+"/tasks/"+task1ID+"/completed", http.StatusOK, task(task1ID, 1, "Write the notes", nil))
	f.Answer("PUT "+storePath+"/tasks/"+task2ID+"/completed", http.StatusOK, task(task2ID, 2, "Ship the cart", nil))
	f.Answer("PATCH "+storePath+"/tasks_batch", http.StatusOK, map[string]any{"list": []any{
		task(task1ID, 1, "Write the notes", nil), task(task3ID, 3, "Pick a logo", nil),
	}})
	code, _, stderr := f.Run(t, "t", "batch", "1", "#3", "--assignee", "bob@example.com", "--milestone", "none")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "2 tasks changed: #1, #3")
	assert.JSONEq(t, `{
		"task_ids": ["`+task1ID+`", "`+task3ID+`"], "assignee": "`+testhelpers.BobID+`", "milestone": null
	}`, sent(f)[0])

	code, _, stderr = f.Run(t, "t", "done", "1", "2", "--with-sub-tasks")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "tasks #1, #2 completed")
	assert.JSONEq(t, `{"completed": true, "with_sub_tasks": true}`, sent(f)[1])

	code, _, _ = f.Run(t, "t", "batch", "1")
	assert.Equal(t, exitcode.Usage, code)
	code, _, _ = f.Run(t, "t", "done")
	assert.Equal(t, exitcode.Usage, code)
}

func TestMoveAndDelete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /projects/tasks/by_number/1", http.StatusOK, writeNotes)
	f.Answer("GET /projects/tasks/by_number/3", http.StatusOK,
		task(task3ID, 3, "Pick a logo", map[string]any{"status": testhelpers.DoingID}))
	f.Answer("PUT "+storePath+"/tasks/"+task1ID+"/position", http.StatusOK, writeNotes)
	f.Answer("DELETE "+storePath+"/tasks/"+task1ID, http.StatusNoContent, nil)

	// Before #3, first of Doing: on top of Doing.
	code, _, stderr := f.Run(t, "t", "mv", "1", "--before", "3")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "task #1 moved")
	assert.JSONEq(t, `{"after": null, "status": "`+testhelpers.DoingID+`"}`, sent(f)[0])

	code, _, stderr = f.Run(t, "t", "mv", "1", "--after", "3", "--parent", "none")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t, `{"after": "`+task3ID+`", "status": "`+testhelpers.DoingID+`", "parent_task": null}`,
		sent(f)[1])

	code, _, stderr = f.Run(t, "t", "rm", "1")
	assert.Equal(t, exitcode.Usage, code, "plain mode asks for --yes")
	assert.Contains(t, stderr, "--yes")
	code, _, stderr = f.Run(t, "-y", "t", "rm", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "task #1 deleted")

	for _, args := range [][]string{
		{"mv", "1"},
		{"mv", "1", "--after", "3", "--before", "3"},
		{"mv", "1", "--after", "1"},
	} {
		code, _, _ = f.Run(t, append([]string{"t"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestComplete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	complete := func(args ...string) string {
		code, stdout, _ := f.Run(t, append(args, "--generate-shell-completion")...)
		require.Equal(t, exitcode.OK, code)
		return stdout
	}
	// The statuses of the task's project, without --project; a name with a
	// space completes as its id.
	assert.Equal(t, testhelpers.TodoID+":To do\nDoing\n", complete("t", "edit", "1", "--status"))
	assert.Contains(t, complete("t", "done"), "1:#1 Write the notes (store)\n")
}

func TestShowWeb(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	var opened []string
	f.Sys.OpenURL = func(link string) error {
		opened = append(opened, link)
		return nil
	}
	code, stdout, stderr := f.Run(t, "t", "show", "2", "--web")
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, opened, 1)
	assert.Contains(t, opened[0]+"|", "/tasks/2|", "the web page, not the card")
	assert.Empty(t, stdout)
}
