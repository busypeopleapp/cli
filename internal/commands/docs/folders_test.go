package docs_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	plansID   = "0199b000-0000-7000-8000-000000000f01"
	archiveID = "0199b000-0000-7000-8000-000000000f02"
)

// folder is a folder as the API answers it.
func folder(id, name string, parent string) map[string]any {
	f := map[string]any{
		"id": id, "name": name, "access": "manage",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-02T10:00:00Z",
	}
	if parent != "" {
		f["parent"] = parent
	}
	return f
}

// answerFolders answers for the folder Specs, at the root, and a new
// folder Plans in it.
func answerFolders(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := signedIn(t)
	f.Answer("GET /documents/folders/"+specsID, http.StatusOK, folder(specsID, "Specs", ""))
	f.Answer("GET /documents/folders/"+specsID+"/path", http.StatusOK, map[string]any{"list": []any{
		folder(specsID, "Specs", ""),
	}})
	f.Answer("GET /documents/folders/"+plansID+"/path", http.StatusOK, map[string]any{"list": []any{
		folder(specsID, "Specs", ""), folder(plansID, "Plans", specsID),
	}})
	f.Answer("POST /documents/folders", http.StatusCreated, folder(plansID, "Plans", specsID))
	return f
}

func TestFolderCreate(t *testing.T) {
	t.Parallel()
	f := answerFolders(t)

	code, _, stderr := f.Run(t, "fd", "mkdir", "specs/Plans")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "folder /Specs/Plans created")
	assert.Equal(
		t,
		map[string]any{"name": "Plans", "parent": specsID},
		sent(t, f, http.MethodPost, "/documents/folders"),
	)

	code, _, stderr = f.Run(t, "fd", "create", "Plans", "--parent", "Specs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(
		t,
		map[string]any{"name": "Plans", "parent": specsID},
		sent(t, f, http.MethodPost, "/documents/folders"),
	)

	code, _, stderr = f.Run(t, "fd", "mkdir", "specs")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "a folder specs is already there")

	code, _, stderr = f.Run(t, "fd", "mkdir", "Drafts/Plans")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "no folder Drafts: give --parents to create it")

	code, _, stderr = f.Run(t, "fd", "mkdir", "-p", "Drafts/Plans")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(
		t,
		map[string]any{"name": "Plans", "parent": plansID},
		sent(t, f, http.MethodPost, "/documents/folders"),
		"Drafts created first (the stand-in answers Plans), then Plans in it",
	)
}

func TestFolderRenameMovePath(t *testing.T) {
	t.Parallel()
	f := answerFolders(t)
	f.Answer("PATCH /documents/folders/"+specsID, http.StatusOK, folder(specsID, "Docs", ""))
	f.Answer("GET /documents/folders/"+archiveID, http.StatusOK, folder(archiveID, "Archive", ""))
	f.Answer("POST /documents/folders/"+specsID+"/move", http.StatusOK, folder(specsID, "Specs", ""))

	code, _, stderr := f.Run(t, "fd", "rename", "Specs", "Docs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "folder Specs renamed Docs")
	assert.Equal(t, map[string]any{"name": "Docs"}, sent(t, f, http.MethodPatch, "/documents/folders/"+specsID))

	code, _, stderr = f.Run(t, "fd", "mv", "Specs", "--to", archiveID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"parent": archiveID},
		sent(t, f, http.MethodPost, "/documents/folders/"+specsID+"/move"))

	code, _, stderr = f.Run(t, "fd", "mv", "Specs", "--after", archiveID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"after": archiveID},
		sent(t, f, http.MethodPost, "/documents/folders/"+specsID+"/move"), "stays at the root, where it is")

	code, _, stderr = f.Run(t, "fd", "mv", "Specs")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "give --to, --after or --before")

	code, stdout, stderr := f.Run(t, "fd", "path", specsID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "/Specs\n", stdout)

	code, _, stderr = f.Run(t, "fd", "rename", "/", "Top")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "the root is not a folder to change")
}

func TestFolderTrashRestore(t *testing.T) {
	t.Parallel()
	f := answerFolders(t)
	old := folder(archiveID, "Archive", "")
	old["trashed_at"] = "2026-12-10T10:00:00Z"
	f.Answer("DELETE /documents/folders/"+specsID, http.StatusNoContent, nil)
	f.Answer("GET /documents/trash", http.StatusOK, map[string]any{"documents": []any{}, "folders": []any{old}})
	f.Answer("POST /documents/folders/"+archiveID+"/restore", http.StatusOK, folder(archiveID, "Archive", ""))
	f.Answer("GET /documents/folders/"+archiveID+"/path", http.StatusOK, map[string]any{"list": []any{old}})

	code, _, stderr := f.Run(t, "fd", "rm", "Specs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "folder /Specs moved to the trash")
	called(t, f, http.MethodDelete, "/documents/folders/"+specsID)

	code, _, stderr = f.Run(t, "fd", "restore", "archive")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "folder /Archive restored")

	code, _, stderr = f.Run(t, "fd", "restore", "Specs")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no folder Specs in the trash")

	code, stdout, stderr := f.Run(t, "fd", "restore", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Archive:")
}

func TestFolderAccess(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerAccess(f) // the folder Specs and its path, the group design
	access := map[string]any{
		"restricted": false, "access": "manage",
		"entries": []any{
			map[string]any{"id": oldID, "principal": "workspace_members", "level": "view", "source": "folder",
				"created_at": "2026-12-01T10:00:00Z"},
		},
		"inherited": []any{},
	}
	f.Answer("GET /documents/folders/"+specsID+"/access", http.StatusOK, access)
	f.Answer("PUT /documents/folders/"+specsID+"/access", http.StatusOK, access)

	code, stdout, stderr := f.Run(t, "fd", "access", "get", "Specs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Workspace members: view\n")

	code, _, stderr = f.Run(t, "fd", "access", "set", "Specs", "--group", "design=edit", "--restricted")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "access of folder Specs changed")
	assert.Equal(t, map[string]any{
		"restricted": true,
		"entries": []any{
			map[string]any{"principal": "workspace_members", "principal_id": nil, "level": "view"},
			map[string]any{"principal": "group", "principal_id": designID, "level": "edit"},
		},
	}, sent(t, f, http.MethodPut, "/documents/folders/"+specsID+"/access"))
}

func TestFoldersWithoutSubcommand(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	// The view is for the interactive mode; plain text gets the help.
	code, stdout, stderr := f.Run(t, "fd")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "bp folders - Create and arrange the folders of the pages")
	assert.Empty(t, f.Calls(), "nothing read")
}

func TestProjectsFolders(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	projects := folder(archiveID, "projects", "")
	projects["system"] = "projects"
	store := folder(plansID, "store", archiveID)
	store["system"] = "project"
	f.Answer("GET /documents/folders/"+archiveID, http.StatusOK, projects)
	f.Answer("GET /documents/folders/"+plansID, http.StatusOK, store)

	for _, args := range [][]string{
		{"fd", "rename", plansID, "shop"},
		{"fd", "mv", plansID, "--to", "/"},
		{"fd", "rm", archiveID},
	} {
		code, _, stderr := f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
		assert.Contains(t, stderr, "is a folder of the projects: it can't be renamed, moved or trashed", args)
	}
	code, _, stderr := f.Run(t, "fd", "mkdir", "Notes", "--parent", archiveID)
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "nothing can be created in projects")
	for _, call := range f.Calls() {
		assert.Equal(t, http.MethodGet, call.Method, "nothing changed")
	}
}

func TestIntegrationsFolders(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	integrations := folder(archiveID, "integrations", "")
	integrations["system"] = "integrations"
	acme := folder(plansID, "Acme CI", archiveID)
	acme["system"] = "integration"
	f.Answer("GET /documents/folders/"+archiveID, http.StatusOK, integrations)
	f.Answer("GET /documents/folders/"+plansID, http.StatusOK, acme)
	f.Answer("POST /documents/folders", http.StatusCreated, folder(specsID, "Notes", plansID))
	f.Answer("GET /documents/folders/"+specsID+"/path", http.StatusOK, map[string]any{"list": []any{
		integrations, acme, folder(specsID, "Notes", plansID),
	}})

	for _, args := range [][]string{
		{"fd", "rename", plansID, "CI"},
		{"fd", "mv", plansID, "--to", "/"},
		{"fd", "rm", archiveID},
	} {
		code, _, stderr := f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
		assert.Contains(t, stderr, "is a folder of the integrations: it can't be renamed, moved or trashed", args)
	}
	code, _, stderr := f.Run(t, "fd", "mkdir", "Notes", "--parent", archiveID)
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "nothing can be created in integrations")
	for _, call := range f.Calls() {
		assert.Equal(t, http.MethodGet, call.Method, "nothing changed")
	}

	// The folder of an integration takes folders, as a project's does.
	code, _, stderr = f.Run(t, "fd", "mkdir", "Notes", "--parent", plansID)
	assert.Equal(t, exitcode.OK, code, stderr)
}

func TestTrashWithoutArguments(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	// The trash view is for the interactive mode: plain text wants arguments.
	for _, args := range [][]string{{"fd", "rm"}, {"d", "rm"}} {
		code, _, stderr := f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
		assert.Contains(t, stderr, "expected arguments", args)
	}
	assert.Empty(t, f.Calls(), "nothing read")
}
