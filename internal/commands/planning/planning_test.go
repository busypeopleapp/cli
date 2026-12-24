package planning_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/planning"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	storePath     = "/projects/" + testhelpers.StoreID
	milestonePath = storePath + "/milestones/" + testhelpers.MilestoneID
)

var milestone = map[string]any{
	"id": testhelpers.MilestoneID, "name": "M1 auth", "project": testhelpers.StoreID,
	"created_at": "2026-11-01T10:00:00Z", "updated_at": "2026-11-01T10:00:00Z",
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	return testhelpers.SignIn(t, planning.Milestones, planning.Sprints)
}

func TestMilestonesList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "ms", "ls", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "NAME\tDUE\tTASKS\nM1 auth\t2026-12-31\t2\nLaunch\t-\t0\n", stdout)

	code, stdout, stderr = f.Run(t, "ms", "ls", "--project", "store", "-c")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "COMPLETED\n")
	assert.Contains(t, stdout, "Beta\t2026-11-15\t1\t2026-11-20\n")

	// No project, and no default-project preference.
	code, _, stderr = f.Run(t, "ms", "ls")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "--project")
}

func TestMilestoneShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "ms", "show", "m1 AUTH", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Due: 2026-12-31\n")
	assert.Contains(
		t,
		stdout,
		"Tasks: #1 Write the notes · to do · Ada Lovelace\n#3 Pick a logo · Doing · Bob Martin\n",
	)

	code, stdout, stderr = f.Run(t, "ms", "show", "M1 auth", "--project", "store", "--jq", "[.tasks[].number]")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "[1,3]\n", strings.ReplaceAll(strings.ReplaceAll(stdout, " ", ""), "\n", "")+"\n")

	code, _, _ = f.Run(t, "ms", "show", "M9", "--project", "store")
	assert.Equal(t, exitcode.NotFound, code)
}

func TestMilestoneChanges(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST "+storePath+"/milestones", http.StatusCreated, milestone)
	f.Answer("PATCH "+milestonePath, http.StatusOK, milestone)
	f.Answer("PUT "+milestonePath+"/completed", http.StatusOK, milestone)
	f.Answer("DELETE "+milestonePath, http.StatusNoContent, nil)
	f.Sys.Stdin = "# Sign in\n\nEvery way to sign in.\n"
	code, _, stderr := f.Run(t, "ms", "create", "M1 auth", "--project", "store", "--due", "2026-12-31",
		"--description", "-")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "milestone M1 auth created")
	for _, args := range [][]string{
		{"edit", "M1 auth", "--name", "Auth"},
		{"edit", "M1 auth", "--due", "none"},
		{"done", "M1 auth"},
		{"reopen", "M1 auth"},
		{"rm", "M1 auth", "--yes"},
	} {
		code, _, stderr = f.Run(t, append(append([]string{"ms"}, args...), "--project", "store")...)
		require.Equal(t, exitcode.OK, code, stderr, args)
	}

	calls := f.Calls()
	require.Len(t, calls, 6)
	due, err := time.Parse(time.RFC3339, calls[0].Body["due_date"].(string))
	require.NoError(t, err)
	assert.Equal(t, "2026-12-31 00:00", due.Local().Format("2006-01-02 15:04"))
	assert.Equal(t, "# Sign in\n\nEvery way to sign in.\n", calls[0].Body["description_markdown"])
	// Only the fields given: a due date not given stays, none removes it.
	bodies := f.Bodies()
	assert.JSONEq(t, `{"name": "Auth"}`, bodies[1])
	assert.JSONEq(t, `{"due_date": null}`, bodies[2])
	assert.JSONEq(t, `{"completed": true}`, bodies[3])
	assert.JSONEq(t, `{"completed": false}`, bodies[4])
	assert.Equal(t, "DELETE", calls[5].Method)

	for _, args := range [][]string{
		{"edit", "M1 auth"},
		{"create", "X", "--due", "someday"},
		{"create", "X", "--due", "2s"},
		{"rm", "M1 auth"},
		{"create"},
	} {
		code, _, _ = f.Run(t, append(append([]string{"ms"}, args...), "--project", "store")...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestSprints(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "sp", "ls", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "SPRINT\tFROM\tTO\tDONE\tSTATE\n"+
		"1\t2026-11-30\t2026-12-13\t4/4\tclosed\n"+
		"2\t2026-12-14\t2026-12-27\t0/2\tcurrent\n"+
		"3\t2026-12-28\t2027-01-10\t0/0\tto come\n", stdout)

	code, stdout, stderr = f.Run(t, "sp", "show", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Sprint: 2\n")
	assert.Contains(t, stdout, "Days: 2026-12-14 to 2026-12-27\n")
	assert.Contains(t, stdout, "#2 Ship the cart · To do\n")
	code, stdout, _ = f.Run(t, "sp", "show", "3", "--project", "store")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "Tasks: -\n")

	code, _, _ = f.Run(t, "sp", "show", "soon", "--project", "store")
	assert.Equal(t, exitcode.Usage, code)
	code, _, stderr = f.Run(t, "sp", "show", "--project", "site")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "sprints are off in site")
	code, _, _ = f.Run(t, "sp", "ls", "--project", "store", "--upcoming", "60")
	assert.Equal(t, exitcode.Usage, code)
}

func TestSprintClose(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST "+storePath+"/sprints/current/close", http.StatusOK, map[string]any{
		"number": 3, "start_date": "2026-12-28", "end_date": "2027-01-10", "current": true,
	})
	code, _, stderr := f.Run(t, "sp", "close", "--project", "store")
	assert.Equal(t, exitcode.Usage, code, "plain mode asks for --yes")
	assert.Contains(t, stderr, "--yes")
	code, _, stderr = f.Run(t, "-y", "sp", "close", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "sprint 2 closed; sprint 3 is current, 2026-12-28 to 2027-01-10")
}

func TestComplete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	complete := func(args ...string) string {
		code, stdout, _ := f.Run(t, append(args, "--generate-shell-completion")...)
		require.Equal(t, exitcode.OK, code)
		return stdout
	}
	assert.Equal(t, testhelpers.MilestoneID+":M1 auth\nLaunch\n", complete("ms", "show", "--project", "store"))
	assert.Equal(t, "current\n2:2026-12-14 - 2026-12-27\n3:2026-12-28 - 2027-01-10\n",
		complete("sp", "show", "--project", "store"))
}
