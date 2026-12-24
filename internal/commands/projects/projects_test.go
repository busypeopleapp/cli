package projects_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/projects"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	storePath = "/projects/" + testhelpers.StoreID
	welcomeID = "0199b000-0000-7000-8000-000000000a01"
	howID     = "0199b000-0000-7000-8000-000000000a02"
)

var store = map[string]any{
	"id": testhelpers.StoreID, "slug": "store", "name": "Store",
	"created_at": "2026-01-05T10:00:00Z", "updated_at": "2026-01-05T10:00:00Z",
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	return testhelpers.SignIn(t, projects.Command)
}

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "p", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(
		t,
		"SLUG\tNAME\tGROUP\tOPEN TASKS\tMEMBERS\nstore\tStore\tengineering\t3\t3\nsite\tWeb site\t-\t0\t1\n",
		stdout,
	)

	// A page of the list: the server answers 206.
	code, stdout, stderr = f.Run(t, "p", "ls", "-L", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "SLUG\tNAME\tGROUP\tOPEN TASKS\tMEMBERS\nstore\tStore\tengineering\t3\t3\n", stdout)

	code, stdout, stderr = f.Run(t, "p", "ls", "--mine")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "FAVORITE\nstore\tStore\tengineering\t3\t3\tyes\nsite\tWeb site\t-\t0\t1\tno\n")
	code, stdout, _ = f.Run(t, "p", "ls", "-f")
	require.Equal(t, exitcode.OK, code)
	assert.NotContains(t, stdout, "site")

	for _, args := range [][]string{{"--archived", "all"}, {"--mine", "--search", "sto"}} {
		code, _, _ = f.Run(t, append([]string{"p", "ls"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "p", "show", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "The online store")
	assert.Contains(t, stdout, "engineering")
	assert.Contains(t, stdout, "14 days from 2026-11-30, on monday; current: 2")
	assert.Contains(t, stdout, "3, 1 admins")
}

func TestCreateUpdate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /projects", http.StatusCreated, store)
	f.Answer("PATCH "+storePath, http.StatusOK, store)
	code, _, stderr := f.Run(
		t,
		"p",
		"create",
		"Store",
		"--group",
		"engineering",
		"--member",
		"bob@example.com",
		"--admin",
		"me",
		"--sprints",
		"--sprint-start-day",
		"monday",
		"--sprint-length",
		"14",
		"--sprint-begin",
		"2026-11-30",
	)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "project Store created (store)")

	code, _, stderr = f.Run(t, "p", "edit", "store", "--slug", "shop", "--milestones=false", "--description", "")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, []testhelpers.Call{
		{Method: "POST", Path: "/projects", Body: map[string]any{
			"name": "Store", "group": testhelpers.GroupID, "members": []any{testhelpers.BobID},
			"admins": []any{testhelpers.UserID}, "sprints_enabled": true, "sprint_start_day": "monday",
			"sprint_length_days": float64(14), "sprint_begin_date": "2026-11-30",
		}},
		{Method: "PATCH", Path: storePath, Body: map[string]any{
			"slug": "shop", "milestones_enabled": false, "description": "",
		}},
	}, f.Calls())

	for _, args := range [][]string{
		{"update", "store"},
		{"create", "X", "--sprint-start-day", "someday"},
		{"create", "X", "--sprint-length", "0"},
		{"create", "X", "--sprint-begin", "monday"},
	} {
		code, _, _ = f.Run(t, append([]string{"p"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestStateChanges(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("DELETE "+storePath, http.StatusNoContent, nil)
	f.Answer("POST "+storePath+"/archive", http.StatusOK, store)
	f.Answer("PUT "+storePath+"/favorite", http.StatusNoContent, nil)
	code, _, stderr := f.Run(t, "p", "rm", "store")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "add --yes")
	for _, args := range [][]string{{"--yes", "p", "rm", "store"}, {"p", "archive", "store"}, {"p", "fav", "store"}} {
		code, _, stderr = f.Run(t, args...)
		require.Equal(t, exitcode.OK, code, stderr)
	}
	assert.Contains(t, stderr, "project Store is a favorite")
	assert.Equal(t, []testhelpers.Call{
		{Method: "DELETE", Path: storePath},
		{Method: "POST", Path: storePath + "/archive"},
		{Method: "PUT", Path: storePath + "/favorite"},
	}, f.Calls())
}

func TestMove(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /projects/"+testhelpers.SiteID+"/move", http.StatusOK, map[string]any{
		"project":   store,
		"conflicts": []any{map[string]any{"code": "value_missing", "names": []string{"area::infra"}}},
	})
	code, _, stderr := f.Run(t, "p", "mv", "site", "engineering")
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, stderr, "the group's categories lack the values area::infra")

	f.Answer("POST "+storePath+"/move", http.StatusOK, map[string]any{
		"project":      store,
		"members_lost": []any{map[string]any{"user_id": testhelpers.BobID, "email": "bob@example.com"}},
		"categories":   []any{map[string]any{"id": testhelpers.AreaID, "name": "area", "action": "copied"}},
		"statuses":     map[string]any{"kind": "copied", "removed": []string{}},
	})
	code, _, stderr = f.Run(t, "p", "mv", "store", "none", "--dry-run")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(
		t,
		stderr,
		"- leave the project: bob@example.com\n- the label category area is copied into the project\n"+
			"- the project keeps a copy of its group's task statuses; no task changes",
	)
	code, _, _ = f.Run(t, "p", "mv", "store", "none")
	assert.Equal(t, exitcode.Usage, code)
	code, _, stderr = f.Run(t, "--yes", "p", "mv", "store", "none")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "project Store moved")

	calls := f.Calls()
	require.Len(t, calls, 5)
	assert.Equal(t, testhelpers.Call{
		Method: "POST", Path: "/projects/" + testhelpers.SiteID + "/move", Query: "dry_run=true",
		Body: map[string]any{"group": testhelpers.GroupID},
	}, calls[0])
	assert.Equal(t, "dry_run=false", calls[4].Query)
	assert.Nil(t, calls[4].Body) // group null: out of any group
}

func TestInherit(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PUT "+storePath+"/statuses-inheritance", http.StatusOK, map[string]any{
		"project": store,
		"statuses": map[string]any{
			"kind": "replaced", "removed": []string{"To do", "Doing"}, "tasks_reset": 2, "boards_reset": []any{},
		},
	})
	code, _, stderr := f.Run(t, "p", "st", "inherit", "store", "on", "--dry-run")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "- its own statuses go: To do, Doing\n- 2 tasks go back to to do")
	code, _, _ = f.Run(t, "p", "st", "inherit", "store", "on")
	assert.Equal(t, exitcode.Usage, code)
	code, _, _ = f.Run(t, "p", "st", "inherit", "store", "maybe")
	assert.Equal(t, exitcode.Usage, code)
	code, _, stderr = f.Run(t, "--yes", "p", "st", "inherit", "store", "on")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "project Store uses its group's task statuses")
	assert.Equal(t, map[string]any{"inherit": true}, f.Calls()[0].Body)
}

func TestMembers(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "p", "m", "ls", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "EMAIL\tNAME\tADMIN\tTHROUGH\tSINCE\n"+
		"ada@example.com\tAda Lovelace\tyes\tproject\t2026-01-05\n"+
		"bob@example.com\tBob Martin\tno\tgroup Engineering\t2026-02-01\n"+
		"sam@example.com\tSam\tno\tproject, group Engineering\t2026-03-01\n", stdout)
	code, stdout, _ = f.Run(t, "p", "m", "ls", "store", "-L", "2")
	require.Equal(t, exitcode.OK, code)
	assert.NotContains(t, stdout, "sam")
	code, _, _ = f.Run(t, "p", "m", "ls", "store", "--source", "both")
	assert.Equal(t, exitcode.Usage, code)

	f.Answer("PUT "+storePath+"/admins/{user}", http.StatusNoContent, nil)
	code, _, stderr = f.Run(t, "p", "admins", "add", "store", "bob@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "bob@example.com is an admin of Store")
	assert.Equal(t, []testhelpers.Call{{Method: "PUT", Path: storePath + "/admins/" + testhelpers.BobID}}, f.Calls())
}

func TestActivity(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "p", "act", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\tBob Martin\tupdate task\ttodo → Doing\n")
	assert.Contains(t, stdout, "\tAda Lovelace via Claude\tcreate task\t\n")
	assert.Contains(t, stdout, "\ta former member\tdelete milestone\t\n")
	code, _, _ = f.Run(t, "p", "act", "store", "--since", "last week")
	assert.Equal(t, exitcode.Usage, code)
}

func TestReadFirst(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "p", "rf", "ls", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(
		t,
		"ID\tNAME\tUPDATED\n"+welcomeID+"\tWelcome\t2026-12-01\n"+howID+"\tHow we work\t2026-12-02\n",
		stdout,
	)

	f.Answer("DELETE "+storePath+"/start-here/{page}", http.StatusNoContent, nil)
	f.Answer("PUT "+storePath+"/start-here/order", http.StatusNoContent, nil)
	f.Answer("PUT "+storePath+"/start-here/{page}", http.StatusNoContent, nil)
	for _, args := range [][]string{
		{"unpin", "store", "how we work"},
		{"order", "store", "how we work", welcomeID},
		{"pin", "store", testhelpers.BoardID},
	} {
		code, _, stderr = f.Run(t, append([]string{"p", "rf"}, args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
	}
	assert.Equal(t, []testhelpers.Call{
		{Method: "DELETE", Path: storePath + "/start-here/" + howID},
		{Method: "PUT", Path: storePath + "/start-here/order", Body: map[string]any{"ids": []any{howID, welcomeID}}},
		{Method: "PUT", Path: storePath + "/start-here/" + testhelpers.BoardID},
	}, f.Calls())

	code, _, _ = f.Run(t, "p", "rf", "pin", "store", "Welcome")
	assert.Equal(t, exitcode.Usage, code)
	code, _, _ = f.Run(t, "p", "rf", "unpin", "store", "nope")
	assert.Equal(t, exitcode.NotFound, code)
}

func TestCalendar(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /calendars/projects/{project}/events", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"kind": "sprint", "number": 2, "title": "", "start": "2026-12-14T00:00:00Z",
			"end": "2026-12-28T00:00:00Z", "all_day": true, "done": false},
		map[string]any{"kind": "task", "number": 2, "title": "Ship the cart", "id": testhelpers.StoreID,
			"start": "2026-12-20T09:00:00Z", "end": "2026-12-20T09:00:00Z", "done": true},
	}})
	code, stdout, stderr := f.Run(t, "p", "cal", "store", "--from", "2026-12-01", "--to", "+2w")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\tsprint\tSprint 2\tno\n")
	assert.Contains(t, stdout, "\ttask\t#2 Ship the cart\tyes\n")
	assert.Contains(t, f.Calls()[0].Query, "from=2026-12-01T00%3A00%3A00")
	code, _, _ = f.Run(t, "p", "cal", "store", "--from", "someday")
	assert.Equal(t, exitcode.Usage, code)
}

func TestFeed(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /calendars/projects/{project}/feed", http.StatusCreated, map[string]any{
		"created_at": "2026-12-20T10:00:00Z", "url": "https://api.example.com/feeds/secret.ics",
	})
	code, stdout, stderr := f.Run(t, "p", "feed", "create", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "https://api.example.com/feeds/secret.ics\n", stdout)
	code, _, _ = f.Run(t, "p", "feed", "revoke", "store")
	assert.Equal(t, exitcode.Usage, code)
}

func TestComplete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	complete := func(args ...string) string {
		code, stdout, _ := f.Run(t, append(args, "--generate-shell-completion")...)
		require.Equal(t, exitcode.OK, code)
		return stdout
	}
	assert.Equal(t, "store:Store\nsite:Web site\n", complete("p", "show"))
	assert.Equal(t, "none\nengineering:Engineering\n", complete("p", "mv", "store"))
	assert.Equal(t, "Welcome\n"+howID+":How we work\n", complete("p", "rf", "unpin", "store"))
	assert.Equal(t, "on\noff\n", complete("p", "st", "inherit", "store"))
	assert.Equal(t, "main:Main\nmy-work:My work\n", complete("p", "b", "show", "store"))
	assert.Equal(t, testhelpers.TodoID+":To do\nDoing\n", complete("p", "b", "create", "store", "X", "--status"))
}

func TestBoards(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "p", "b", "ls", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "SLUG\tNAME\tSHARED\tCOLUMNS\tFILTERS\n"+
		"main\tMain\tyes\tTodo, To do, Doing\t-\n"+
		"my-work\tMy work\tno\tDoing, Completed\t1 assignee; current sprint; priority::high\n", stdout)

	// Every task: Todo, the statuses in workflow order, Completed.
	code, stdout, stderr = f.Run(t, "p", "b", "show", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "COLUMN\tTASK\tNAME\tASSIGNEE\tDUE\n"+
		"Todo\t#1\tWrite the notes\tAda Lovelace\t2026-12-24\n"+
		"To do\t#2\tShip the cart\t-\t-\n"+
		"Doing\t#3\tPick a logo\tBob Martin\t-\n"+
		"Completed\t#4\tSet up the shop\t-\t-\n", stdout)

	code, stdout, stderr = f.Run(t, "p", "b", "show", "store", "my-work", "--jq", ".[].column")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"Doing\"\n\"Completed\"\n", stdout)

	code, _, stderr = f.Run(t, "p", "b", "show", "store", "nope")
	assert.Equal(t, exitcode.NotFound, code, stderr)
}

func TestBoardChanges(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	board := map[string]any{
		"id": testhelpers.BoardID, "name": "Main", "slug": "main", "project": testhelpers.StoreID,
		"created_at": "2026-01-05T10:00:00Z", "updated_at": "2026-01-05T10:00:00Z",
	}
	f.Answer("POST "+storePath+"/boards", http.StatusCreated, board)
	f.Answer("PATCH "+storePath+"/boards/{id}", http.StatusOK, board)
	f.Answer("DELETE "+storePath+"/boards/{id}", http.StatusNoContent, nil)
	code, _, stderr := f.Run(t, "p", "b", "create", "store", "Main", "--status", "doing", "--status", "To do",
		"--assignee", "me", "--sprint", "current", "--labels", "priority::high", "--todo=false", "--completed")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "board Main created (main)")
	code, _, stderr = f.Run(t, "p", "b", "edit", "store", "main", "--name", "Team", "--status", "none",
		"--sprint", "2", "--sprint", "3", "--milestone", "M1 auth")
	require.Equal(t, exitcode.OK, code, stderr)
	code, _, stderr = f.Run(t, "-y", "p", "b", "rm", "store", "main")
	require.Equal(t, exitcode.OK, code, stderr)
	boardPath := storePath + "/boards/" + testhelpers.BoardID
	assert.Equal(t, []testhelpers.Call{
		{Method: "POST", Path: storePath + "/boards", Body: map[string]any{
			"name": "Main", "statuses": []any{testhelpers.DoingID, testhelpers.TodoID},
			"assignees": []any{testhelpers.UserID}, "sprints": []any{}, "current_sprint": true,
			"labels": "priority::high", "include_todo": false, "include_completed": true,
		}},
		{Method: "PATCH", Path: boardPath, Body: map[string]any{
			"name": "Team", "statuses": []any{}, "sprints": []any{float64(2), float64(3)}, "current_sprint": false,
			"milestones": []any{testhelpers.MilestoneID},
		}},
		{Method: "DELETE", Path: boardPath},
	}, f.Calls())

	for _, args := range [][]string{
		{"edit", "store", "main"},
		{"create", "store", "X", "--sprint", "current", "--sprint", "2"},
		{"create", "store", "X", "--sprint", "soon"},
		{"rm", "store", "main"},
		{"show", "store", "main", "extra"},
	} {
		code, _, _ = f.Run(t, append([]string{"p", "b"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestShowWeb(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	var opened []string
	f.Sys.OpenURL = func(link string) error {
		opened = append(opened, link)
		return nil
	}
	code, stdout, stderr := f.Run(t, "p", "show", "store", "-W")
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, opened, 1)
	assert.Contains(t, opened[0]+"|", "/projects/store|", "the web page, not the card")
	assert.Empty(t, stdout)
}
