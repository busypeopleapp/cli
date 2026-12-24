package projectgroups_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/projectgroups"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	return testhelpers.SignIn(t, projectgroups.Command)
}

const groupPath = "/project-groups/" + testhelpers.GroupID

var group = map[string]any{
	"id": testhelpers.GroupID, "slug": "engineering", "name": "Engineering", "my_role": "admin",
	"created_at": "2026-01-05T10:00:00Z", "updated_at": "2026-01-05T10:00:00Z",
}

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "pg", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(
		t,
		"SLUG\tNAME\tPROJECTS\tMEMBERS\tMY ROLE\tPRIVATE\nengineering\tEngineering\t1\t2\tadmin\tno\n",
		stdout,
	)
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "pg", "show", "engineering")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "The engineering team")
	assert.Contains(t, stdout, "store (Store)")
	assert.Contains(t, stdout, "2, 1 admins")

	code, _, stderr = f.Run(t, "pg", "show", "nope")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no project group nope")
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /project-groups", http.StatusCreated, group)
	code, _, stderr := f.Run(t, "pg", "create", "Engineering", "--private", "--icon", "cpu")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "project group Engineering created (engineering)")
	assert.Equal(t, []testhelpers.Call{{Method: "POST", Path: "/project-groups", Body: map[string]any{
		"name": "Engineering", "private": true, "lucide_icon": "cpu",
	}}}, f.Calls())

	code, _, _ = f.Run(t, "pg", "create")
	assert.Equal(t, exitcode.Usage, code)
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PATCH "+groupPath, http.StatusOK, group)
	code, _, stderr := f.Run(t, "pg", "update", "engineering")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "nothing to change")

	code, _, stderr = f.Run(t, "pg", "edit", "engineering", "--slug", "eng", "--description", "", "--private=false")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, []testhelpers.Call{{Method: "PATCH", Path: groupPath, Body: map[string]any{
		"slug": "eng", "description": "", "private": false,
	}}}, f.Calls())
}

func TestDelete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("DELETE "+groupPath, http.StatusNoContent, nil)
	code, _, stderr := f.Run(t, "pg", "rm", "engineering")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "add --yes")
	assert.Empty(t, f.Calls())

	code, _, stderr = f.Run(t, "--yes", "pg", "rm", "engineering")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "project group Engineering deleted")
	assert.Equal(t, []testhelpers.Call{{Method: "DELETE", Path: groupPath}}, f.Calls())
}

func TestMembers(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "pg", "m", "ls", "engineering")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "EMAIL\tNAME\tADMIN\tSINCE\nada@example.com\tAda Lovelace\tyes\t2026-01-05\n"+
		"bob@example.com\tBob Martin\tno\t2026-02-01\n", stdout)

	code, stdout, stderr = f.Run(t, "pg", "m", "ls", "engineering", "--admins")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.NotContains(t, stdout, "bob")

	f.Answer("PUT "+groupPath+"/members/{user}", http.StatusNoContent, nil)
	f.Answer("DELETE "+groupPath+"/admins/{user}", http.StatusNoContent, nil)
	code, _, stderr = f.Run(t, "pg", "m", "add", "engineering", "bob@example.com", testhelpers.SamTwoID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "bob@example.com added to Engineering\n")
	assert.Contains(t, stderr, testhelpers.SamTwoID+" added to Engineering\n")

	code, _, stderr = f.Run(t, "pg", "admins", "rm", "engineering", "me")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "is no longer an admin of Engineering")
	assert.Equal(t, []testhelpers.Call{
		{Method: "PUT", Path: groupPath + "/members/" + testhelpers.BobID},
		{Method: "PUT", Path: groupPath + "/members/" + testhelpers.SamTwoID},
		{Method: "DELETE", Path: groupPath + "/admins/" + testhelpers.UserID},
	}, f.Calls())

	code, _, stderr = f.Run(t, "pg", "m", "add", "engineering", "sam")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "sam names several")
	code, _, _ = f.Run(t, "pg", "m", "add", "engineering")
	assert.Equal(t, exitcode.Usage, code)
}

func TestStatuses(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "pg", "st", "ls", "engineering")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, testhelpers.ReviewID+"\tReview\tno\tIn progress\tgroup\n")

	status := map[string]any{
		"id": testhelpers.ReviewID, "name": "Done", "scope": "group", "from_todo": false,
		"after_statuses": []string{testhelpers.ReviewID},
		"created_at":     "2026-01-05T10:00:00Z", "updated_at": "2026-01-05T10:00:00Z",
	}
	f.Answer("POST "+groupPath+"/task-statuses", http.StatusCreated, status)
	f.Answer("DELETE "+groupPath+"/task-statuses/{id}", http.StatusNoContent, nil)
	code, _, stderr = f.Run(t, "pg", "st", "add", "engineering", "Done", "--after", "review")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "status Done added")

	code, _, stderr = f.Run(t, "--yes", "pg", "st", "rm", "engineering", "in progress")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, []testhelpers.Call{
		{Method: "POST", Path: groupPath + "/task-statuses", Body: map[string]any{
			"name": "Done", "after_statuses": []any{testhelpers.ReviewID},
		}},
		{Method: "DELETE", Path: groupPath + "/task-statuses/" + testhelpers.InProgressID},
	}, f.Calls())

	code, _, stderr = f.Run(t, "pg", "st", "update", "engineering", "nope", "--name", "x")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no status nope")
}

func TestLabels(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "pg", "lb", "ls", "engineering")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "area\tA\tbackend, frontend\tyes\tgroup\n")

	value := map[string]any{
		"id": testhelpers.FrontendID, "category": testhelpers.AreaID, "name": "infra", "color": "#3b82f6",
		"position": 2, "created_at": "2026-01-05T10:00:00Z", "updated_at": "2026-01-05T10:00:00Z",
	}
	f.Answer("POST "+groupPath+"/labels/{category}/values", http.StatusCreated, value)
	code, _, stderr = f.Run(t, "pg", "lb", "v", "add", "engineering", "A", "infra")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(
		t,
		[]testhelpers.Call{
			{Method: "POST", Path: groupPath + "/labels/" + testhelpers.AreaID + "/values", Body: map[string]any{
				"name": "infra",
			}},
		},
		f.Calls(),
	)
}

func TestComplete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	complete := func(args ...string) string {
		code, stdout, _ := f.Run(t, append(args, "--generate-shell-completion")...)
		require.Equal(t, exitcode.OK, code)
		return stdout
	}
	assert.Equal(t, "engineering:Engineering\n", complete("pg", "show"))
	assert.Contains(t, complete("pg", "m", "add", "engineering"), "bob@example.com:Bob Martin\n")
	// A name with spaces is typed by its id.
	assert.Equal(t, "Review\n"+testhelpers.InProgressID+":In progress\n",
		complete("pg", "st", "rm", "engineering"))
	assert.Equal(t, "area\n", complete("pg", "lb", "v", "add", "engineering"))
}

func TestShowWeb(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	var opened []string
	f.Sys.OpenURL = func(link string) error {
		opened = append(opened, link)
		return nil
	}
	code, stdout, stderr := f.Run(t, "pg", "show", "engineering", "--web")
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, opened, 1)
	assert.Contains(t, opened[0]+"|", "/project-groups/engineering|", "the web page, not the card")
	assert.Empty(t, stdout)
}
