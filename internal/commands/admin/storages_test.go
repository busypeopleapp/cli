package admin_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	bucketID = "0199a000-0000-7000-8000-00000000a012"
	blobID   = "0199a000-0000-7000-8000-00000000a013"
)

// storage is a storage of the instance with settings.
func storage(id, name, kind string, settings object) object {
	data, err := json.Marshal(settings)
	if err != nil {
		panic(err)
	}
	return object{
		"id": id, "name": name, "type": kind, "is_default": false, "used_bytes": 0, "settings": string(data),
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
}

func bucket(secret string) object {
	return storage(bucketID, "bucket", "s3", object{
		"bucket": "team", "region": "", "endpoint": "https://s3.example.com", "access_key": "AK", "secret_key": secret,
		"use_path_style": true,
	})
}

func files() object {
	s := storage(storageID, "files", "local", object{"root_path": "/files", "file_mode": 0o644})
	maps.Copy(s, object{"is_default": true, "used_bytes": 3 << 20})
	return s
}

// storages runs bp admin storages, which must end with code, and returns
// its stdout and its messages.
func storages(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) (string, string) {
	t.Helper()
	got, stdout, stderr := f.Run(t, append([]string{"adm", "storages"}, args...)...)
	require.Equal(t, code, got, "%v: %s", args, stderr)
	assert.NotContains(t, stderr, "s3cret")
	return stdout, stderr
}

// withStorages is instance with the storages it reveals.
func withStorages(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := instance(t)
	f.Answer("GET /storages/"+storageID, 200, files())
	f.Answer("GET /storages/"+bucketID, 200, func(r *http.Request) any {
		if r.URL.Query().Get("sensitive") == "true" {
			return bucket("s3cret")
		}
		return bucket("")
	})
	return f
}

func TestStorages(t *testing.T) {
	t.Parallel()
	f := withStorages(t)
	stdout, _ := storages(t, f, exitcode.OK, "ls", "--type", "s3", "buck")
	assert.Contains(t, stdout, "files\tlocal\tdefault\t3.0 MB\t/files\n")
	assert.Contains(t, stdout, "bucket\ts3\t\t0 B\tteam https://s3.example.com\n")
	calls := f.Calls()
	assert.Equal(t, "name=buck&type=s3&order=name", calls[len(calls)-1].Query)
	storages(t, f, exitcode.Usage, "ls", "--type", "ftp")

	stdout, _ = storages(t, f, exitcode.OK, "show", "files")
	assert.Contains(t, stdout, "File mode: 644")
	assert.Contains(t, stdout, "Folder: /files")
	stdout, _ = storages(t, f, exitcode.OK, "show", bucketID)
	assert.Contains(t, stdout, "Path-style addresses: on")
	assert.Contains(t, stdout, "Secret key: (hidden, or none)")
	stdout, _ = storages(t, f, exitcode.OK, "show", "bucket", "--reveal")
	assert.Contains(t, stdout, "Secret key: s3cret")
	storages(t, f, exitcode.NotFound, "show", "nowhere")
	storages(t, f, exitcode.Usage, "show")
}

func TestStorageCreate(t *testing.T) {
	t.Parallel()
	f := withStorages(t)
	f.Answer("POST /storages/local", 201, files())
	f.Answer("POST /storages/s3", 201, bucket(""))
	f.Answer("POST /storages/azblob", 201, storage(blobID, "blobs", "azblob", object{}))
	f.Answer("PUT /storages/{id}/default", 204, nil)
	_, said := storages(t, f, exitcode.OK, "create", "local", "files", "--root-path", "/files", "--file-mode", "644")
	assert.Contains(t, said, "storage files created: the new workspaces use it")
	f.Sys.Stdin = "s3cret\n"
	storages(t, f, exitcode.OK, "add", "s3", "bucket", "--bucket", "team", "--endpoint", "https://s3.example.com",
		"--access-key", "AK", "--path-style", "--stdin", "--default")
	f.Sys.Stdin = `{"bucket": "team", "endpoint": "https://s3.example.com", "access_key": "AK", "secret_key": "s3cret",} // Mine`
	storages(t, f, exitcode.OK, "create", "s3", "bucket", "--file", "-", "--region", "eu-west-3")
	storages(
		t,
		f,
		exitcode.OK,
		"create",
		"azblob",
		"blobs",
		"--account-url",
		"https://a.example.com/",
		"--container",
		"team",
	)
	f.Sys.Stdin = `{"root_path": "/files", "file_mode": "0640"}`
	storages(t, f, exitcode.OK, "create", "local", "files", "-F", "-")
	got := sent(f, http.MethodPost)
	require.Len(t, got, 5)
	assert.JSONEq(t, `{"name":"files","settings":{"root_path":"/files","file_mode":420}}`, got[0])
	assert.JSONEq(t, `{"name":"bucket","settings":{"bucket":"team","endpoint":"https://s3.example.com",
		"access_key":"AK","secret_key":"s3cret","use_path_style":true}}`, got[1])
	assert.JSONEq(t, `{"name":"bucket","settings":{"bucket":"team","endpoint":"https://s3.example.com",
		"access_key":"AK","secret_key":"s3cret","use_path_style":false,"region":"eu-west-3"}}`, got[2])
	assert.JSONEq(t, `{"name":"blobs","settings":{"account_url":"https://a.example.com/","container":"team"}}`, got[3])
	assert.JSONEq(t, `{"name":"files","settings":{"root_path":"/files","file_mode":416}}`, got[4])
	assert.Contains(t, changes(f), "PUT /storages/"+bucketID+"/default")

	f.Sys.Stdin = ""
	s3 := []string{
		"create",
		"s3",
		"b",
		"--bucket",
		"team",
		"--endpoint",
		"https://s3.example.com",
		"--access-key",
		"AK",
	}
	for _, args := range [][]string{
		{"create"},
		{"create", "local"},
		{"create", "ftp", "files"},
		{"create", "local", "", "--root-path", "/files"},
		{"create", "local", "files"},
		{"create", "local", "files", "--root-path", "/files", "--file-mode", "999"},
		{"create", "local", "files", "--root-path", "/files", "--bucket", "team"},
		{"create", "local", "files", "--root-path", "/files", "--stdin"},
		{"create", "s3", "b", "--bucket", "team"},
		s3,
		append(s3, "--stdin"),
		append(s3, "--stdin", "--file", "-"),
	} {
		storages(t, f, exitcode.Usage, args...)
	}
	for _, body := range []string{"", "[]", `{"root_path": 3}`, `{"root_path": "/f", "folder": "/f"}`, `{"file_mode": "rw"}`} {
		f.Sys.Stdin = body
		storages(t, f, exitcode.Usage, "create", "local", "files", "--file", "-")
	}
	assert.Len(t, sent(f, http.MethodPost), 5)
}

func TestStorageValidate(t *testing.T) {
	t.Parallel()
	f := withStorages(t)
	f.Answer("POST /storages/validate", 204, nil)
	_, said := storages(t, f, exitcode.OK, "validate", "bucket")
	assert.Contains(t, said, "bucket works")
	storages(t, f, exitcode.OK, "validate", "bucket", "--bucket", "other")
	storages(t, f, exitcode.OK, "validate", "local", "--root-path", "/new")
	got := sent(f, http.MethodPost)
	require.Len(t, got, 3)
	assert.JSONEq(t, `{"type":"s3","settings":{"bucket":"team","region":"","endpoint":"https://s3.example.com",
		"access_key":"AK","secret_key":"s3cret","use_path_style":true}}`, got[0], "with its secret")
	assert.Contains(t, got[1], `"other"`)
	assert.JSONEq(t, `{"type":"local","settings":{"root_path":"/new"}}`, got[2])
	storages(t, f, exitcode.NotFound, "validate", "local")
	storages(t, f, exitcode.Usage, "validate")
}

func TestStorageValidateRefused(t *testing.T) {
	t.Parallel()
	f := withStorages(t)
	f.Answer("POST /storages/validate", 422, object{
		"type": "InvalidRequest", "message": "Request parameters are invalid",
		"details": []string{"invalid configuration: startup check: read-only file system"},
	})
	_, said := storages(t, f, exitcode.Failure, "validate", "files")
	assert.Contains(t, said, "read-only file system")
}

func TestStorageUpdate(t *testing.T) {
	t.Parallel()
	f := withStorages(t)
	f.Answer("PATCH /storages/{id}", 200, bucket(""))
	storages(t, f, exitcode.OK, "update", "bucket", "--name", "store")
	storages(t, f, exitcode.OK, "edit", "bucket", "--region", "eu-west-3", "--path-style=false")
	storages(t, f, exitcode.Usage, "update", "files", "--root-path", "/new")
	storages(t, f, exitcode.OK, "update", "files", "--root-path", "/new", "--file-mode", "", "--yes")
	f.Sys.Stdin = "new s3cret"
	storages(t, f, exitcode.OK, "update", "bucket", "--stdin")
	got := sent(f, http.MethodPatch)
	require.Len(t, got, 4, "moving files asks first")
	assert.JSONEq(t, `{"name":"store"}`, got[0])
	assert.JSONEq(t, `{"name":null,"settings":{"bucket":"team","region":"eu-west-3",
		"endpoint":"https://s3.example.com","access_key":"AK","secret_key":"s3cret","use_path_style":false}}`, got[1],
		"with what doesn't change")
	assert.JSONEq(t, `{"name":null,"settings":{"root_path":"/new"}}`, got[2])
	assert.Contains(t, got[3], `"new s3cret"`)

	stdout, said := storages(t, f, exitcode.OK, "update", "bucket", "--bucket", "team")
	assert.Contains(t, said, "nothing changed")
	assert.Empty(t, stdout)
	stdout, _ = storages(t, f, exitcode.OK, "update", "bucket", "--bucket", "team", "--json")
	assert.NotContains(t, stdout, "s3cret")
	storages(t, f, exitcode.Usage, "update", "bucket")
	storages(t, f, exitcode.Usage, "update", "bucket", "--name", "")
	storages(t, f, exitcode.Usage, "update", "bucket", "--bucket", "")
	storages(t, f, exitcode.Usage, "update", "bucket", "--root-path", "/files")
	assert.Len(t, sent(f, http.MethodPatch), 4)
}

func TestStorageDefaultDelete(t *testing.T) {
	t.Parallel()
	f := withStorages(t)
	f.Answer("PUT /storages/{id}/default", 204, nil)
	f.Answer("DELETE /storages/"+bucketID, 204, nil)
	f.Answer("DELETE /storages/"+storageID, 409, object{"type": "Conflict", "message": "This storage is in use"})
	_, said := storages(t, f, exitcode.OK, "default", "bucket")
	assert.Contains(t, said, "bucket is the default storage")
	storages(t, f, exitcode.OK, "default", "files")
	storages(t, f, exitcode.Usage, "rm", "bucket")
	storages(t, f, exitcode.NotFound, "rm", "bucket", "nowhere", "--yes")
	assert.Equal(t, []string{"PUT /storages/" + bucketID + "/default"}, changes(f), "files is the default one already")
	_, said = storages(t, f, exitcode.OK, "delete", "bucket", "--yes")
	assert.Contains(t, said, "storage bucket deleted")
	_, said = storages(t, f, exitcode.Conflict, "delete", "files", "--yes")
	assert.Contains(t, said, "This storage is in use")
}

func TestStorageCompletion(t *testing.T) {
	t.Parallel()
	f := withStorages(t)
	for want, args := range map[string][]string{
		"bucket:s3": {"show"},
		"azblob":    {"create"},
		"s3":        {"ls", "--type"},
	} {
		stdout, _ := storages(t, f, exitcode.OK, append(args, "--generate-shell-completion")...)
		assert.Contains(t, stdout, want, args)
	}
}
