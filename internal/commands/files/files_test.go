package files_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/files"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	photoID  = "01a2935a-960c-7367-9495-69a09007c770"
	reportID = "01a2935a-960c-7367-9495-69a09007c771"
	twinID   = "01a2935a-960c-7367-9495-69a09007c772"
	scriptID = "01a2935a-960c-7367-9495-69a09007c773"
	goneID   = "01a2935a-960c-7367-9495-69a09007c774"
	newID    = "01a2935a-960c-7367-9495-69a09007c775"
	pageID   = "0199c000-0000-7000-8000-000000000001"
	verID    = "0199c000-0000-7000-8000-000000000002"

	report = "Cart: 3 items.\n"
	link   = "x-busypeople:file:example.com:0199a000-0000-7000-8000-000000000001:"
)

func file(id, name, mime, content string, widths ...int) map[string]any {
	sum := sha256.Sum256([]byte(content))
	variants := make([]any, 0, len(widths))
	for _, w := range widths {
		variants = append(variants, map[string]any{
			"kind": "thumbnail", "width": w, "height": w / 2, "mime_type": "image/webp", "size": 10,
		})
	}
	return map[string]any{
		"id": id, "name": name, "mime_type": mime, "size": len(content), "status": "ready",
		"created_at": "2026-12-01T10:00:00Z", "uploaded_at": "2026-12-01T10:00:00Z",
		"content_hash": hex.EncodeToString(sum[:]), "width": nil, "height": nil, "variants": variants,
	}
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, files.Command)
	f.Env["TZ"] = "UTC"
	all := []map[string]any{
		file(photoID, "photo.png", "image/png", "png", 200, 400),
		file(reportID, "report.txt", "text/plain", report),
		file(twinID, "Report.txt", "text/plain", report),
		file(scriptID, "run.command", "text/plain", "ls"),
	}
	f.Instance.Handle("GET /files", func(w http.ResponseWriter, r *http.Request) {
		var list []any
		for _, one := range all {
			name, _ := one["name"].(string)
			if strings.Contains(strings.ToLower(name), strings.ToLower(r.URL.Query().Get("name"))) {
				list = append(list, one)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"list": list})
	})
	for _, one := range all {
		id, _ := one["id"].(string)
		f.Answer("GET /files/"+id, http.StatusOK, one)
	}
	f.Instance.Handle("GET /files/"+reportID+"/content", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, report)
	})
	f.Instance.Handle("GET /files/"+twinID+"/content", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "not what was uploaded")
	})
	f.Instance.Handle("GET /files/"+photoID+"/variants/thumbnail/400", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "webp")
	})
	return f
}

// page serves a page whose latest version, 4, holds markdown.
func page(f *testhelpers.SignedIn, markdown string) {
	f.Answer("GET /documents/"+pageID, http.StatusOK, map[string]any{
		"id": pageID, "name": "Roadmap", "access": "edit",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-02T10:00:00Z",
	})
	f.Answer("GET /documents/"+pageID+"/versions", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": verID, "version": 4, "document": pageID},
	}})
	f.Answer("GET /documents/"+pageID+"/versions/"+verID, http.StatusOK, map[string]any{
		"id": verID, "version": 4, "markdown": markdown,
	})
}

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for _, args := range [][]string{{"f"}, {"files", "ls"}} {
		code, stdout, stderr := f.Run(t, args...)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, stdout, photoID+"\tphoto.png\timage/png\t3 B\t")
		assert.Contains(t, stdout, reportID+"\treport.txt\ttext/plain\t15 B\t")
	}
	code, stdout, stderr := f.Run(t, "-q", "f", "ls", "--name", "photo")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, photoID+"\n", stdout)
}

func TestListFilters(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, files.Command)
	f.Answer("GET /files", http.StatusOK, map[string]any{"list": []any{}})
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "status=ready"},
		{[]string{"--type", "image"}, "mime=image%2F&status=ready"},
		{[]string{"-t", "pdf", "--name", "q3"}, "mime=application%2Fpdf&name=q3&status=ready"},
		{[]string{"-t", "text/csv", "--sort", "created"}, "mime=text%2Fcsv&order_asc=true&status=ready"},
		{[]string{"--pending", "--sort", "created", "--desc"}, "status=pending"},
	} {
		code, _, stderr := f.Run(t, append([]string{"f", "ls"}, c.args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		calls := f.Calls()
		got, want := strings.Split(calls[len(calls)-1].Query, "&"), strings.Split(c.want, "&")
		assert.ElementsMatch(t, want, got)
	}
	code, _, _ := f.Run(t, "f", "ls", "--page", "Roadmap", "--type", "image")
	assert.Equal(t, exitcode.Usage, code)
}

func TestListPage(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	page(f, "# Roadmap\n\n[report.txt]("+link+reportID+")\n\n![gone]("+link+goneID+")\n\n![photo]("+
		link+photoID+"){width=320}\n\n![again]("+link+photoID+")\n")
	code, stdout, stderr := f.Run(t, "-q", "f", "ls", "--page", pageID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, reportID+"\n"+photoID+"\n", stdout, "in the page's order, each once, without the one gone")
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for _, ref := range []string{"PHOTO.png", photoID, link + photoID, "file:" + photoID} {
		code, stdout, stderr := f.Run(t, "f", "show", ref)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, stdout, "thumbnail 200, 400")
		assert.Contains(t, stdout, "![photo.png](file:"+photoID+")")
	}
	code, _, stderr := f.Run(t, "f", "show", "report.txt")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, twinID, "a name two files have")
	code, _, _ = f.Run(t, "f", "show", "nothing.txt")
	assert.Equal(t, exitcode.NotFound, code)
}

func TestShowOpen(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	var opened []string
	f.Sys.OpenFile = func(path string) error {
		opened = append(opened, path)
		return nil
	}
	code, _, stderr := f.Run(t, "f", "show", reportID, "--open")
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, opened, 1)
	assert.Equal(t, filepath.Join(f.Env["BP_CACHE_DIR"], "files", reportID, "report.txt"), opened[0])
	data, err := os.ReadFile(opened[0])
	require.NoError(t, err)
	assert.Equal(t, report, string(data))

	code, _, stderr = f.Run(t, "f", "show", "run.command", "--open")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "bp f download "+scriptID)
	assert.Len(t, opened, 1, "a script is never opened: the OS would run it")
}

func TestDownload(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "report.txt")

	code, stdout, stderr := f.Run(t, "--json", "f", "dl", reportID, "-o", dir)
	require.Equal(t, exitcode.OK, code, stderr)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &out))
	assert.Equal(t, path, out["path"])
	assert.Equal(t, reportID, out["id"])
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, report, string(data))

	require.NoError(t, os.WriteFile(path, []byte("mine"), 0o600))
	code, _, stderr = f.Run(t, "f", "dl", reportID, "-o", dir)
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "--yes")
	data, _ = os.ReadFile(path)
	assert.Equal(t, "mine", string(data), "left as it was")

	// What arrives isn't what the server's hash says: the file there stays.
	code, _, stderr = f.Run(t, "--yes", "f", "dl", twinID, "-o", path)
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "damaged")
	data, _ = os.ReadFile(path)
	assert.Equal(t, "mine", string(data))

	code, _, stderr = f.Run(t, "--yes", "f", "dl", reportID, "-o", path)
	require.Equal(t, exitcode.OK, code, stderr)
	data, _ = os.ReadFile(path)
	assert.Equal(t, report, string(data))

	code, stdout, stderr = f.Run(t, "f", "dl", reportID, "-o", "-")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, report, stdout)

	code, _, stderr = f.Run(t, "f", "dl", photoID, "--variant", "thumbnail", "-o", dir)
	require.Equal(t, exitcode.OK, code, stderr)
	data, err = os.ReadFile(filepath.Join(dir, "photo-thumbnail-400.webp"))
	require.NoError(t, err)
	assert.Equal(t, "webp", string(data))
	code, _, stderr = f.Run(t, "f", "dl", photoID, "--width", "300", "-o", dir)
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "thumbnail 200, 400")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 2, "no partial download left")
}

func TestDownloadUnsafeNames(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"../../evil.txt":                   "_._.._evil.txt",
		"/etc/passwd":                      "_etc_passwd",
		".zshrc":                           "_zshrc",
		"-rf":                              "_rf",
		"..":                               "file",
		"a\x1b[2Jb.txt":                    "a_[2Jb.txt",
		"fdp\u202egnp.exe":                 "fdp_gnp.exe",
		strings.Repeat("é", 200) + ".docx": strings.Repeat("é", 125) + ".docx",
	} {
		f := testhelpers.SignIn(t, files.Command)
		f.Answer("GET /files/"+reportID, http.StatusOK, file(reportID, name, "text/plain", report))
		f.Instance.Handle("GET /files/"+reportID+"/content", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, report)
		})
		dir := t.TempDir()
		code, _, stderr := f.Run(t, "f", "dl", reportID, "-o", dir)
		require.Equal(t, exitcode.OK, code, stderr)
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Len(t, entries, 1, name)
		assert.Equal(t, want, entries[0].Name())
	}
}

// uploads serves the registration and the content of a new file, and
// returns the content received.
func uploads(f *testhelpers.SignedIn, name, mime string, status int) *atomic.Value {
	var got atomic.Value
	f.Answer("POST /files", http.StatusCreated, file(newID, name, mime, ""))
	f.Instance.Handle("PUT /files/"+newID+"/content", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if r.ContentLength == int64(len(data)) {
			got.Store(string(data))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_ = json.NewEncoder(w).Encode(file(newID, name, mime, string(data)))
			return
		}
		_, _ = io.WriteString(w, `{"error":"UnsupportedMediaType"}`)
	})
	f.Answer("DELETE /files/"+newID, http.StatusNoContent, nil)
	return &got
}

func TestUpload(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	var picture bytes.Buffer
	require.NoError(t, png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 2, 2))))
	path := filepath.Join(t.TempDir(), "shot") // No extension: its bytes tell.
	require.NoError(t, os.WriteFile(path, picture.Bytes(), 0o600))
	got := uploads(f, "shot", "image/png", http.StatusOK)
	page(f, "# Roadmap\n")
	f.Answer("POST /documents/"+pageID+"/versions", http.StatusCreated, map[string]any{
		"id": verID, "version": 5, "document": pageID,
	})

	code, stdout, stderr := f.Run(t, "-q", "f", "up", path, "--page", pageID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, newID+"\n", stdout)
	assert.Equal(t, picture.String(), got.Load())
	var registered, saved map[string]any
	for _, call := range f.Calls() {
		switch call.Method + " " + call.Path {
		case "POST /files":
			registered = call.Body
		case "POST /documents/" + pageID + "/versions":
			saved = call.Body
		}
	}
	assert.Equal(t, map[string]any{
		"name": "shot", "mime_type": "image/png", "size": float64(picture.Len()),
	}, registered)
	assert.InDelta(t, 4, saved["base_version"], 0)
	assert.Equal(t, "# Roadmap\n\n![shot](file:"+newID+")\n\n", saved["markdown"])
}

func TestUploadStdin(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		args       []string
		name, mime string
	}{
		{nil, "stdin.txt", "text/plain"},
		{[]string{"-"}, "stdin.txt", "text/plain"},
		{[]string{"--name", "data.json"}, "data.json", "application/json"},
	} {
		f := signedIn(t)
		f.Sys.Stdin = "{}\n"
		got := uploads(f, c.name, c.mime, http.StatusOK)
		page(f, "# Roadmap\n")
		f.Answer("POST /documents/"+pageID+"/versions", http.StatusCreated, map[string]any{
			"id": verID, "version": 5, "document": pageID,
		})
		code, stdout, stderr := f.Run(t, append([]string{"-q", "f", "upload", "--page", pageID}, c.args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Equal(t, newID+"\n", stdout)
		assert.Equal(t, "{}\n", got.Load())
		calls := f.Calls()
		for _, call := range calls {
			if call.Method == http.MethodPost && call.Path == "/files" {
				assert.Equal(t, map[string]any{"name": c.name, "mime_type": c.mime, "size": 3.0}, call.Body)
			}
		}
		assert.Contains(t, calls[len(calls)-1].Body["markdown"], "["+c.name+"](file:"+newID+")")
	}

	f := signedIn(t)
	code, _, stderr := f.Run(t, "f", "upload")
	assert.Equal(t, exitcode.Usage, code, "stdin holds nothing")
	assert.Contains(t, stderr, "nothing to upload")
	assert.Empty(t, f.Calls())
}

func TestUploadRefused(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	path := filepath.Join(t.TempDir(), "notes.txt")
	require.NoError(t, os.WriteFile(path, []byte("hello"), 0o600))
	uploads(f, "notes.txt", "text/plain", http.StatusUnsupportedMediaType)

	code, _, stderr := f.Run(t, "f", "up", path, filepath.Join(t.TempDir(), "missing"))
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "missing")
	assert.Empty(t, f.Calls(), "nothing is sent when one path is wrong")

	code, _, stderr = f.Run(t, "f", "up", path)
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "text/plain")
	calls := f.Calls()
	assert.Equal(t, http.MethodDelete, calls[len(calls)-1].Method, "the file registered is deleted")
}

func TestDelete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("DELETE /files/"+photoID, http.StatusNoContent, nil)
	code, _, _ := f.Run(t, "f", "rm", "photo.png")
	assert.Equal(t, exitcode.Usage, code, "needs --yes")
	for _, call := range f.Calls() {
		assert.NotEqual(t, http.MethodDelete, call.Method)
	}
	code, _, stderr := f.Run(t, "--yes", "f", "rm", "photo.png")
	require.Equal(t, exitcode.OK, code, stderr)
	calls := f.Calls()
	assert.Equal(t, "/files/"+photoID, calls[len(calls)-1].Path)
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "f", "show", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "photo.png:image/png, 3 B")
	assert.Contains(t, stdout, reportID+":report.txt")
	assert.Contains(t, stdout, twinID+":Report.txt")
}
