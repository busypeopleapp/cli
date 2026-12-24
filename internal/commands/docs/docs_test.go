package docs_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/docs"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	specsID   = "0199b000-0000-7000-8000-000000000d01"
	welcomeID = "0199b000-0000-7000-8000-000000000d02"
	roadmapID = "0199b000-0000-7000-8000-000000000d03"
	versionID = "0199b000-0000-7000-8000-000000000d04"
	oldID     = "0199b000-0000-7000-8000-000000000d05"
	createdID = "0199b000-0000-7000-8000-000000000d06"
	trashedID = "0199b000-0000-7000-8000-000000000d07"
	storeID   = "0199b000-0000-7000-8000-000000000101"
)

// page is a page as the API answers it.
func page(id, name string) map[string]any {
	return map[string]any{
		"id": id, "name": name, "access": "manage", "profile": "page",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-05T10:00:00Z",
	}
}

// signedIn is bp (docs and folders) signed in to a workspace whose root holds the folder
// Specs and the page Welcome, and Specs the page Roadmap.
func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, docs.Command, docs.FoldersCommand)
	f.Instance.Handle("GET /documents/tree", func(w http.ResponseWriter, r *http.Request) {
		tree := map[string]any{
			"folders": []any{map[string]any{
				"id": specsID, "name": "Specs", "access": "manage",
				"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-02T10:00:00Z",
			}},
			"documents": []any{page(welcomeID, "Welcome")},
		}
		if r.URL.Query().Get("folder") == specsID {
			tree = map[string]any{"folders": []any{}, "documents": []any{page(roadmapID, "Roadmap")}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(tree)
	})
	roadmap := page(roadmapID, "Roadmap")
	roadmap["folder"] = specsID
	f.Answer("GET /documents/"+roadmapID, http.StatusOK, roadmap)
	f.Answer("GET /documents/"+welcomeID, http.StatusOK, page(welcomeID, "Welcome"))
	f.Answer("GET /documents/"+roadmapID+"/path", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": specsID, "name": "Specs"},
	}})
	f.Answer("GET /documents/"+roadmapID+"/versions", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": versionID, "version": 2, "document": roadmapID},
		map[string]any{"id": oldID, "version": 1, "document": roadmapID},
	}})
	f.Answer("GET /documents/"+roadmapID+"/versions/"+versionID, http.StatusOK, map[string]any{
		"id": versionID, "version": 2, "markdown": "# Roadmap\n\nShip the cart.\n",
	})
	f.Answer("GET /documents/"+roadmapID+"/versions/"+oldID, http.StatusOK, map[string]any{
		"id": oldID, "version": 1, "markdown": "# Roadmap\n",
	})
	return f
}

// sent is the body of the last request Answer recorded for method and path.
func sent(t *testing.T, f *testhelpers.SignedIn, method, path string) map[string]any {
	t.Helper()
	return called(t, f, method, path).Body
}

// called is the last request Answer recorded for method and path.
func called(t *testing.T, f *testhelpers.SignedIn, method, path string) testhelpers.Call {
	t.Helper()
	for _, call := range slices.Backward(f.Calls()) {
		if call.Method == method && call.Path == path {
			return call
		}
	}
	require.Failf(t, "no request", "%s %s", method, path)
	return testhelpers.Call{}
}

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	code, stdout, stderr := f.Run(t, "d", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, specsID+"\tfolder\tSpecs/\t")
	assert.Contains(t, stdout, welcomeID+"\tpage\tWelcome\t")
	assert.NotContains(t, stdout, "Roadmap", "without --tree, the folder alone")

	code, stdout, stderr = f.Run(t, "d", "ls", "--tree")
	require.Equal(t, exitcode.OK, code, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 4, stdout)
	assert.Contains(t, lines[1], "Specs/")
	assert.Contains(t, lines[2], "Specs/Roadmap", "each folder followed by its content")
	assert.Contains(t, lines[3], "Welcome")

	code, stdout, stderr = f.Run(t, "d", "ls", "specs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, roadmapID+"\tpage\tRoadmap\t")

	code, _, stderr = f.Run(t, "d", "ls", "Nothing")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no folder Nothing")
}

func TestListProject(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /documents", http.StatusOK, map[string]any{"list": []any{page(welcomeID, "Welcome")}})

	code, stdout, stderr := f.Run(t, "d", "ls", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, welcomeID+"\tWelcome\t")
	assert.Contains(t, f.Calls()[0].Query, "project="+storeID)
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	code, stdout, stderr := f.Run(t, "d", "show", "Specs/Roadmap")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "# Roadmap\n\nShip the cart.\n", stdout)

	code, stdout, stderr = f.Run(t, "d", "cat", roadmapID, "--version", "1", "--raw")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "# Roadmap\n", stdout)

	code, stdout, stderr = f.Run(t, "--json", "d", "show", "specs/roadmap")
	require.Equal(t, exitcode.OK, code, stderr)
	var shown map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &shown))
	assert.Equal(t, "Specs/Roadmap", shown["path"])
	assert.InDelta(t, 2, shown["version"], 0)

	code, _, stderr = f.Run(t, "d", "show", roadmapID, "-V", "7")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no version 7")

	code, _, _ = f.Run(t, "d", "show")
	assert.Equal(t, exitcode.Usage, code, "plain mode doesn't ask")
}

func TestExport(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Instance.Handle("GET /documents/"+roadmapID+"/export", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%%PDF %s", r.URL.Query().Get("format"))
	})

	code, stdout, stderr := f.Run(t, "d", "export", "Specs/Roadmap", "-f", "pdf")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "%PDF pdf", stdout, "plain mode writes to stdout")

	out := filepath.Join(t.TempDir(), "roadmap.docx")
	code, _, stderr = f.Run(t, "d", "export", roadmapID, "--format", "docx", "-o", out)
	require.Equal(t, exitcode.OK, code, stderr)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "%PDF docx", string(data))
	assert.Contains(t, stderr, "page Roadmap exported to "+out)

	code, _, _ = f.Run(t, "d", "export", roadmapID, "-f", "odt")
	assert.Equal(t, exitcode.Usage, code)
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	created := page(createdID, "Notes")
	created["folder"] = specsID
	f.Answer("POST /documents", http.StatusCreated, created)
	f.Answer(
		"POST /documents/"+createdID+"/versions",
		http.StatusCreated,
		map[string]any{"id": versionID, "version": 2},
	)
	f.Answer("PUT /documents/"+createdID+"/projects/"+storeID, http.StatusNoContent, nil)
	f.Answer("GET /documents/"+createdID+"/path", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": specsID, "name": "Specs"},
	}})

	code, _, stderr := f.Run(t, "d", "new", "Notes", "--folder", "Specs", "-b", "Hello", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Specs/Notes created ("+createdID+")")
	assert.Equal(t, map[string]any{"name": "Notes", "folder": specsID}, sent(t, f, "POST", "/documents"))
	assert.Equal(t, map[string]any{"markdown": "Hello"}, sent(t, f, "POST", "/documents/"+createdID+"/versions"),
		"written on the latest version")
	assert.Nil(t, sent(t, f, "PUT", "/documents/"+createdID+"/projects/"+storeID))

	code, _, stderr = f.Run(t, "d", "create", "Copy", "--template", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"name": "Copy", "template": welcomeID}, sent(t, f, "POST", "/documents"))

	code, _, _ = f.Run(t, "d", "create", "Copy", "--template", "Welcome", "-b", "x")
	assert.Equal(t, exitcode.Usage, code)
}

func TestImport(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /documents/import", http.StatusCreated, page(createdID, "Imported"))
	f.Answer("GET /documents/folders/"+specsID, http.StatusOK, map[string]any{"id": specsID, "name": "Specs"})
	dir := t.TempDir()
	md := filepath.Join(dir, "notes.md")
	html := filepath.Join(dir, "page.HTML")
	big := filepath.Join(dir, "big.md")
	require.NoError(t, os.WriteFile(md, []byte("Some text\n"), 0o600))
	require.NoError(t, os.WriteFile(html, []byte("<html><title>T</title></html>"), 0o600))
	require.NoError(t, os.WriteFile(big, []byte(strings.Repeat("x", 1<<20+1)), 0o600))

	code, _, stderr := f.Run(t, "d", "import", md, html, "--folder", specsID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, md+" imported as Imported")
	calls := f.Calls()
	require.Len(t, calls, 3)
	assert.Equal(t, map[string]any{
		"content": "Some text\n", "format": "markdown", "folder": specsID, "name": "notes",
	}, calls[1].Body, "named after the file without a heading")
	assert.Equal(t, "html", calls[2].Body["format"])
	assert.NotContains(t, calls[2].Body, "name", "HTML with a title")

	code, _, stderr = f.Run(t, "d", "import", big)
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, stderr, "larger than 1 MiB")
}

func TestEdit(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer(
		"POST /documents/"+roadmapID+"/versions",
		http.StatusCreated,
		map[string]any{"id": versionID, "version": 3},
	)

	code, _, stderr := f.Run(t, "d", "edit", "Specs/Roadmap", "-b", "# Roadmap\n\nShip it all.")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Roadmap saved (version 3)")
	assert.Equal(t, map[string]any{"markdown": "# Roadmap\n\nShip it all.", "base_version": float64(2)},
		sent(t, f, "POST", "/documents/"+roadmapID+"/versions"), "written on the version read")

	code, _, stderr = f.Run(t, "d", "edit", roadmapID, "-b", "# Roadmap\n\nShip the cart.")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Roadmap unchanged")

	code, _, _ = f.Run(t, "d", "edit", roadmapID)
	assert.Equal(t, exitcode.Usage, code, "no text in plain mode")
}

func TestEditConflict(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /documents/"+roadmapID+"/versions", http.StatusConflict,
		map[string]any{"code": "PageChanged", "message": "the page changed"})

	code, _, stderr := f.Run(t, "d", "edit", roadmapID, "-b", "new")
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, stderr, "the page changed since version 2")
}

func TestRenameAndMove(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PATCH /documents/"+welcomeID, http.StatusOK, page(welcomeID, "Hello"))
	f.Answer("POST /documents/"+welcomeID+"/move", http.StatusNoContent, nil)
	f.Answer("PUT /documents/"+welcomeID+"/folders/"+specsID, http.StatusNoContent, nil)
	f.Answer("DELETE /documents/"+welcomeID+"/folders/"+specsID, http.StatusNoContent, nil)

	code, _, stderr := f.Run(t, "d", "mv", "Welcome", "Hello")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome renamed Hello")
	assert.Equal(t, map[string]any{"name": "Hello"}, sent(t, f, "PATCH", "/documents/"+welcomeID))

	code, _, stderr = f.Run(t, "d", "move", "Welcome", "--to", "Specs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome moved to Specs")
	assert.Equal(t, map[string]any{"folder": specsID}, sent(t, f, "POST", "/documents/"+welcomeID+"/move"))

	code, _, stderr = f.Run(t, "d", "move", "Welcome", "--to", "/")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Nil(t, sent(t, f, "POST", "/documents/"+welcomeID+"/move"), "the root: no folder")

	code, _, stderr = f.Run(t, "d", "move", "Welcome", "--to", "Specs", "--link")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome linked into Specs")
	code, _, stderr = f.Run(t, "d", "move", "Welcome", "--unlink", "Specs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome unlinked from Specs")

	code, _, _ = f.Run(t, "d", "move", "Welcome")
	assert.Equal(t, exitcode.Usage, code)
	code, _, _ = f.Run(t, "d", "move", "Welcome", "--to", "/", "--link")
	assert.Equal(t, exitcode.Usage, code)
}

func TestTrash(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	trashed := page(trashedID, "Old notes")
	trashed["trashed_at"] = "2026-12-10T10:00:00Z"
	f.Answer("DELETE /documents/"+welcomeID, http.StatusNoContent, nil)
	f.Answer("GET /documents/trash", http.StatusOK, map[string]any{"documents": []any{trashed}, "folders": []any{}})
	f.Answer("POST /documents/"+trashedID+"/restore", http.StatusNoContent, nil)
	f.Answer("DELETE /documents/"+trashedID+"/purge", http.StatusNoContent, nil)
	f.Answer("POST /documents/trash/purge", http.StatusOK, map[string]any{})

	code, _, stderr := f.Run(t, "d", "rm", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome put in the trash")

	code, stdout, stderr := f.Run(t, "d", "trash", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, trashedID+"\tpage\tOld notes\t")

	code, _, stderr = f.Run(t, "d", "restore", "old notes")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Old notes restored")

	code, _, _ = f.Run(t, "d", "purge", trashedID)
	assert.Equal(t, exitcode.Usage, code, "plain mode asks for --yes")
	code, _, stderr = f.Run(t, "-y", "d", "purge", trashedID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Old notes deleted for good")

	code, _, stderr = f.Run(t, "-y", "d", "trash", "empty")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "trash emptied")
	assert.Equal(t, map[string]any{"all": true}, sent(t, f, "POST", "/documents/trash/purge"))

	code, _, stderr = f.Run(t, "d", "restore", "Welcome")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no page Welcome in the trash")
}

func TestLists(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	recent := page(roadmapID, "Roadmap")
	recent["opened_at"] = "2026-12-20T09:00:00Z"
	result := page(roadmapID, "Roadmap")
	result["excerpt"] = "Ship the \u0002cart\u0003, [@member](member:" + testhelpers.UserID + ")."
	f.Answer("POST /documents/resolve", http.StatusOK, map[string]any{
		"members": map[string]any{testhelpers.UserID: map[string]any{"first_name": "Ada", "last_name": "Lovelace"}},
	})
	f.Answer("GET /documents/recent", http.StatusOK, map[string]any{"list": []any{recent}})
	f.Answer("GET /documents/favorites", http.StatusOK, map[string]any{"list": []any{page(welcomeID, "Welcome")}})
	f.Answer("GET /documents/templates", http.StatusOK, map[string]any{"list": []any{}})
	f.Answer("GET /documents/shared", http.StatusOK, map[string]any{
		"documents": []any{page(trashedID, "Shared notes")}, "folders": []any{},
	})
	f.Answer("GET /documents/search", http.StatusOK, map[string]any{"list": []any{result}})

	code, stdout, stderr := f.Run(t, "d", "recent")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, roadmapID+"\tRoadmap\t")
	code, stdout, stderr = f.Run(t, "d", "fav")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, welcomeID+"\tWelcome\t")
	code, stdout, stderr = f.Run(t, "d", "shared")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, trashedID+"\tpage\tShared notes")
	code, stdout, stderr = f.Run(t, "d", "templates", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, stdout)

	code, stdout, stderr = f.Run(t, "d", "search", "ship", "cart", "--label", "status::draft")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, roadmapID+"\tRoadmap\tShip the cart, @Ada Lovelace.\n")
	calls := f.Calls()
	query := calls[len(calls)-2].Query
	assert.Contains(t, query, "q=ship%20cart")
	assert.Contains(t, query, "has_label_value=status%3A%3Adraft")
}

// TestSearchPartialList finds pages when there are more than asked for: the
// server answers 206.
func TestSearchPartialList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /documents/search", http.StatusPartialContent, map[string]any{"list": []any{
		page(roadmapID, "Roadmap"),
	}})
	code, stdout, stderr := f.Run(t, "d", "search", "ship", "-L", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, roadmapID+"\tRoadmap")
}

func TestFavoriteFollowTemplate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for _, route := range []string{
		"PUT /documents/" + welcomeID + "/favorite", "DELETE /documents/" + welcomeID + "/favorite",
		"PUT /documents/" + welcomeID + "/follow", "DELETE /documents/" + welcomeID + "/follow",
	} {
		f.Answer(route, http.StatusNoContent, nil)
	}
	f.Answer("PUT /documents/"+welcomeID+"/template", http.StatusNoContent, nil)

	for args, want := range map[string]string{
		"favorite":   "page Welcome added to my favorites",
		"unfavorite": "page Welcome taken out of my favorites",
		"follow":     "following page Welcome",
		"unfollow":   "no longer following page Welcome",
	} {
		code, _, stderr := f.Run(t, "d", args, "Welcome")
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, stderr, want)
	}

	code, _, stderr := f.Run(t, "d", "template", "Welcome", "on")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome is a template")
	assert.Equal(t, map[string]any{"template": true}, sent(t, f, "PUT", "/documents/"+welcomeID+"/template"))
	code, _, _ = f.Run(t, "d", "template", "Welcome", "maybe")
	assert.Equal(t, exitcode.Usage, code)
}

func TestCompletes(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "d", "show", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Specs/Roadmap:page\n")
	assert.Contains(t, stdout, "Welcome:page\n")
	assert.NotContains(t, stdout, "Specs:", "pages only")

	code, stdout, stderr = f.Run(t, "d", "ls", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "Specs:folder\n", stdout)
}

func TestDocsWithoutSubcommand(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	// The explorer is for the interactive mode; plain text gets the help.
	code, stdout, stderr := f.Run(t, "d")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "bp docs - Read and write the pages")
	assert.Empty(t, f.Calls(), "nothing read")
}

func TestShowRich(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	link := func(kind, id string) string {
		return "x-busypeople:" + kind + ":team.example.com:" + testhelpers.TeamID + ":" + id
	}
	const ada, task = "0199a000-0000-7000-8000-0000000000aa", "0199b000-0000-7000-8000-000000000701"
	md := "Ask [@member](" + link("member", ada) + ") about [$task](" + link("task", task) + ").\n\n" +
		"> [!TIP]\n> Read [@member](" + link("member", ada) + ").\n\n" +
		"[project.progress](" + link("project", storeID) + ")\n"
	f.Answer("GET /documents/"+welcomeID+"/versions", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": oldID, "version": 1, "document": welcomeID},
	}})
	f.Answer("GET /documents/"+welcomeID+"/versions/"+oldID, http.StatusOK, map[string]any{
		"id": oldID, "version": 1, "markdown": md,
		"content": map[string]any{"type": "doc", "content": []any{
			map[string]any{"type": "widget", "attrs": map[string]any{
				"kind": "project.progress", "target": storeID, "config": map[string]any{"by": "milestones"},
			}},
		}},
	})
	f.Answer("POST /documents/resolve", http.StatusOK, map[string]any{
		"members": map[string]any{ada: map[string]any{"first_name": "Ada", "last_name": "Lovelace"}},
		"tasks": map[string]any{task: map[string]any{
			"name": "Ship the cart", "number": 2, "project": storeID, "completed": false,
		}},
	})

	code, stdout, stderr := f.Run(t, "d", "show", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "Ask **@Ada Lovelace** about **#2 Ship the cart**.\n\n"+
		"> 💡 **Tip**\n> Read **@Ada Lovelace**.\n\n"+
		"`███████░░░░░░░░░░░░░` 1/3 milestones done (33 %)\n", stdout,
		"plain text: links named, the widget by its settings (by milestones)")
	refs := sent(t, f, http.MethodPost, "/documents/resolve")["references"]
	assert.Len(t, refs, 3, "one call for every reference, each once: Ada, the task, store")

	code, stdout, stderr = f.Run(t, "d", "show", "Welcome", "--raw")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, md, stdout, "--raw keeps the Markdown")

	code, stdout, stderr = f.Run(t, "--json", "d", "show", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, `x-busypeople:member:`, "JSON keeps the Markdown")
}

// The card of a message names the members the message mentions.
func TestShowMessage(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	const ada, message = "0199a000-0000-7000-8000-0000000000aa", "0199b000-0000-7000-8000-000000000702"
	f.Answer("GET /documents/"+welcomeID+"/versions", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": oldID, "version": 1, "document": welcomeID},
	}})
	f.Answer("GET /documents/"+welcomeID+"/versions/"+oldID, http.StatusOK, map[string]any{
		"id": oldID, "version": 1,
		"markdown": "[message](x-busypeople:message:team.example.com:" + testhelpers.TeamID + ":" + message + ")\n",
	})
	f.Answer("POST /documents/resolve", http.StatusOK, map[string]any{
		"messages": map[string]any{message: map[string]any{"author": ada, "body": "Ready, <@" + ada + ">?"}},
	})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": ada, "email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace"},
	}})

	code, stdout, stderr := f.Run(t, "d", "show", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "**Ada Lovelace**")
	assert.Contains(t, stdout, "> Ready, @Ada Lovelace?")
}
