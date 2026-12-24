package api_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/api"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestRoutes(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := testhelpers.Run(t, nil, commands, "api", "routes", "POST", "projects", "--json")
	require.Equal(t, exitcode.OK, code, stderr)
	var routes []api.RouteItem
	require.NoError(t, json.Unmarshal([]byte(stdout), &routes))
	require.NotEmpty(t, routes)
	assert.Contains(t, routes, api.RouteItem{
		Method:  "POST",
		Path:    "/projects",
		Summary: "Create project",
		Tags:    []string{"projects"},
		Access:  "workspace_member",
	})
	for _, r := range routes {
		assert.Equal(t, "POST", r.Method)
		assert.Contains(t, strings.ToLower(r.Path+r.Summary), "project")
	}

	code, stdout, _ = testhelpers.Run(t, nil, commands, "api", "ls", "--tag", "storages", "--json")
	require.Equal(t, exitcode.OK, code)
	require.NoError(t, json.Unmarshal([]byte(stdout), &routes))
	require.NotEmpty(t, routes)
	for _, r := range routes {
		assert.Equal(t, "instance_admin", r.Access, r.Path)
	}

	// The managing service's routes are never listed.
	code, stdout, _ = testhelpers.Run(t, nil, commands, "api", "routes", "saas", "-n")
	require.Equal(t, exitcode.OK, code)
	assert.NotContains(t, stdout, "/saas/")
}

func TestDescribe(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := testhelpers.Run(t, nil, commands, "api", "desc", "post", "/projects", "--json")
	require.Equal(t, exitcode.OK, code, stderr)
	var d api.Description
	require.NoError(t, json.Unmarshal([]byte(stdout), &d))
	assert.Equal(t, "/projects", d.Path)
	assert.Equal(t, "workspace_member", d.Access)
	assert.Contains(t, d.Schemas, "projectsPostInput")
	assert.Contains(t, d.Schemas, "projectsProjectOutput")

	code, stdout, _ = testhelpers.Run(
		t,
		nil,
		commands,
		"api",
		"describe",
		"GET",
		"/projects/0199a000-0000-7000-8000-000000000001",
		"-n",
	)
	require.Equal(t, exitcode.OK, code)
	assert.True(t, strings.HasPrefix(stdout, "# GET /projects/{id}\n"), stdout)
	assert.Contains(t, stdout, "## Parameters")
	assert.Contains(t, stdout, "## Answers")
	assert.NotContains(t, stdout, "X-BusyPeople-Workspace")

	code, stdout, _ = testhelpers.Run(t, nil, commands, "api", "describe", "POST", "/projects", "-n")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "## Body (application/json)\n\n```jsonc\n{\n  // New project name.")

	code, _, stderr = testhelpers.Run(t, nil, commands, "api", "describe", "GET", "/nothing/here", "-n")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "not a route of the API")
}

// complete returns the completion values bp prints for args.
func (f *fixture) complete(t *testing.T, args ...string) []string {
	t.Helper()
	code, stdout, stderr := f.run(t, append(args, "--generate-shell-completion")...)
	require.Equal(t, exitcode.OK, code, stderr)
	return strings.Split(strings.TrimSpace(stdout), "\n")
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	first := f.complete(t, "api", "ws")
	assert.Contains(t, first, "GET")
	assert.Contains(t, first, "/projects:Gets projects")

	paths := f.complete(t, "api", "ws", "GET")
	assert.Contains(t, paths, "/projects/{id}:Get project by id")
	// The real projects, from the API.
	assert.Contains(t, paths, "/projects/p000:Project 0 · Get project by id")
	assert.Contains(t, paths, "/projects/p019/tasks:Project 19 · List tasks of a project")
	assert.NotContains(t, strings.Join(paths, "\n"), "/projects/p020", "the first 20 only")
	assert.Equal(t, "items=0-19", f.last.headers.Get("Range"))

	// Then from the cache: the API is asked once a minute.
	f.last.uri = ""
	f.complete(t, "api", "ws", "GET")
	assert.Empty(t, f.last.uri)

	// Instance admin routes are bp api admin's.
	assert.NotContains(t, strings.Join(f.complete(t, "api", "ws", "POST"), "\n"), "/storages/s3")
	assert.Contains(t, strings.Join(f.complete(t, "api", "adm", "POST"), "\n"), "/storages/s3")

	query := f.complete(t, "api", "ws", "GET", "/projects", "-Q")
	assert.Contains(t, strings.Join(query, "\n"), "name=:string. search projects by name")
	fields := strings.Join(f.complete(t, "api", "ws", "POST", "/projects", "-f"), "\n")
	assert.Contains(t, fields, "name=:string. New project name")
	assert.Contains(t, fields, "private\\:=:boolean.")

	tags := f.complete(t, "api", "routes", "--tag")
	assert.Contains(t, strings.Join(tags, "\n"), "projects:")
}

// Without a session, paths still complete, without real values.
func TestCompletionSignedOut(t *testing.T) {
	t.Parallel()
	code, stdout, _ := testhelpers.Run(t, nil, commands, "api", "ws", "GET", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "/projects/{id}:Get project by id")
	assert.NotContains(t, stdout, "/projects/p0")
}
