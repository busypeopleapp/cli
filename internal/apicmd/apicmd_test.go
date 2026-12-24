package apicmd_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tailscale/hujson"

	"busypeople.tech/cli/internal/apicmd"
	"busypeople.tech/cli/internal/testhelpers"
)

// spec is a small API: POST /projects and GET /projects/{id}.
func spec() *apicmd.Spec {
	one, most := 1, 8
	low, high := 1.0, 365.0
	return &apicmd.Spec{
		Routes: []apicmd.Route{
			{Method: "GET", Path: "/projects/{id}", Summary: "Gets a project"},
			{Method: "GET", Path: "/projects/my", Summary: "Gets my projects"},
			{
				Method:      "POST",
				Path:        "/projects",
				Summary:     "Create project",
				Description: "Creates a project.",
				Body: &apicmd.Body{
					ContentType: "application/json",
					Required:    true,
					Schema:      &apicmd.Schema{Ref: "input"},
				},
			},
			{
				Method: "POST", Path: "/files", Summary: "Upload",
				Body: &apicmd.Body{ContentType: "multipart/form-data", Schema: &apicmd.Schema{Type: "object"}},
			},
		},
		Schemas: map[string]*apicmd.Schema{
			"input": {Type: "object", Required: []string{"name"}, Properties: []apicmd.Property{
				{Name: "private", Schema: &apicmd.Schema{Type: "boolean", Description: "Private project"}},
				{
					Name:   "name",
					Schema: &apicmd.Schema{Type: "string", Description: "Its name", MinLength: &one, MaxLength: &most},
				},
				{Name: "day", Schema: &apicmd.Schema{Type: "string", Enum: []any{"monday", "sunday"}}},
				{
					Name:   "length",
					Schema: &apicmd.Schema{Type: "integer", Minimum: &low, Maximum: &high, Nullable: true},
				},
				{Name: "group", Schema: &apicmd.Schema{Type: "string", Format: "uuid"}},
				{Name: "owner", Schema: &apicmd.Schema{Ref: "owner"}},
				{
					Name:   "members",
					Schema: &apicmd.Schema{Type: "array", Items: &apicmd.Schema{Type: "string", Format: "uuid"}},
				},
				{Name: "id", Schema: &apicmd.Schema{Type: "string", ReadOnly: true}},
			}},
			"owner": {Type: "object", Required: []string{"email"}, Properties: []apicmd.Property{
				{Name: "email", Schema: &apicmd.Schema{Type: "string"}},
				{Name: "boss", Schema: &apicmd.Schema{Ref: "owner"}},
			}},
		},
	}
}

func TestFind(t *testing.T) {
	t.Parallel()
	s := spec()
	assert.Equal(t, "/projects/my", s.Find("get", "/projects/my?x=1").Path, "literal segments win")
	assert.Equal(t, "/projects/{id}", s.Find("GET", "/projects/0199").Path)
	assert.Equal(t, "/projects/{id}", s.Find("GET", "/projects/{id}").Path)
	assert.Nil(t, s.Find("DELETE", "/projects/0199"))
	assert.Nil(t, s.Find("GET", "/projects/0199/tasks"))
	assert.True(t, s.Find("POST", "/projects").JSONBody())
	assert.False(t, s.Find("POST", "/files").JSONBody())
	assert.Equal(t, "object", s.Resolve(&apicmd.Schema{Ref: "owner"}).Type)
}

func TestTemplate(t *testing.T) {
	t.Parallel()
	s := spec()
	text := s.Template(testhelpers.Locale(t, "en_US"), s.Find("POST", "/projects"))
	assert.True(t, strings.HasPrefix(text, "// POST /projects: Create project\n//\n// Creates a project.\n"), text)
	// Required first, filled in; optional commented out; read-only left out.
	assert.Contains(
		t,
		text,
		"{\n  // Its name. string, at least 1 character, at most 8 characters, required\n  \"name\": \"\",\n",
	)
	assert.Contains(t, text, "  // Private project. boolean\n  // \"private\": false,\n")
	assert.Contains(t, text, "  // string, one of: monday, sunday\n  // \"day\": \"monday\",\n")
	assert.Contains(t, text, "  // integer, or null, from 1, up to 365\n  // \"length\": 1,\n")
	assert.Contains(t, text, "  // array of string (uuid)\n  // \"members\": [],\n")
	// An optional object is commented out whole; a schema within itself
	// stops there.
	assert.Contains(t, text, "  // \"owner\": {\n  //   // string, required\n  //   \"email\": \"\",\n")
	assert.Contains(t, text, "  //   // \"boss\": {},\n")
	assert.NotContains(t, text, `"id"`)

	value, err := hujson.Parse([]byte(text))
	require.NoError(t, err)
	value.Standardize()
	assert.JSONEq(t, `{"name":""}`, string(value.Pack()))
}

// Every JSON body of the embedded index gets a template that parses.
func TestEmbeddedTemplates(t *testing.T) {
	t.Parallel()
	s, err := apicmd.Load()
	require.NoError(t, err)
	require.NotEmpty(t, s.Module)
	require.Greater(t, len(s.Routes), 100)
	loc := testhelpers.Locale(t, "en_US")
	bodies := 0
	for i := range s.Routes {
		r := &s.Routes[i]
		if !r.JSONBody() {
			continue
		}
		bodies++
		text := s.Template(loc, r)
		_, err = hujson.Parse([]byte(text))
		require.NoError(t, err, "%s %s:\n%s", r.Method, r.Path, text)
	}
	assert.Greater(t, bodies, 50)
}

func TestValidate(t *testing.T) {
	t.Parallel()
	s := spec()
	loc := testhelpers.Locale(t, "en_US")
	schema := s.Find("POST", "/projects").Body.Schema
	check := func(body string) []string {
		decoder := json.NewDecoder(strings.NewReader(body))
		decoder.UseNumber()
		var v any
		require.NoError(t, decoder.Decode(&v))
		return s.Validate(loc, schema, v)
	}
	assert.Empty(
		t,
		check(`{"name":"Web","day":"sunday","length":null,"members":["0199a000-0000-7000-8000-000000000001"]}`),
	)
	assert.Equal(t, []string{"name: is required"}, check(`{}`))
	assert.ElementsMatch(t, []string{
		"name: must have at most 8 characters",
		"day: must be one of: monday, sunday",
		"length: must be a whole number",
		"group: must be an id (UUID)",
		"members[1]: must be a string",
		"owner.email: is required",
		"colour: is not a field of this body",
		"private: must be true or false",
	}, check(`{"name":"much too long","day":"friday","length":1.5,"group":"nope","members":["0199a000-0000-7000-8000-000000000001",3],"owner":{},"colour":"red","private":"yes"}`))
	assert.Equal(t, []string{"length: must be 365 or less"}, check(`{"name":"a","length":400}`))
	assert.Equal(t, []string{"must be an object"}, check(`[]`))
}

func TestEdit(t *testing.T) {
	t.Parallel()
	s := spec()
	loc := testhelpers.Locale(t, "en_US")
	route := s.Find("POST", "/projects")
	// The user's edits, one per time the editor opens; seen gets the file
	// as the editor found it.
	edits := []string{`{"name": "much too long"}`, "{\n  // fixed\n  \"name\": \"Web\", \"private\": true,\n}\n"}
	var seen []string
	body, err := apicmd.Edit(t.Context(), apicmd.Editing{
		Template: s.Template(loc, route),
		Dir:      t.TempDir(),
		Locale:   loc,
		Check:    func(v any) []string { return s.Validate(loc, route.Body.Schema, v) },
		Open: func(_ context.Context, path string) error {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			seen = append(seen, string(data))
			return os.WriteFile(path, []byte(edits[len(seen)-1]), 0o600)
		},
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"Web","private":true}`, string(body))
	assert.False(t, bytes.Contains(body, []byte("\n")), "compact")
	require.Len(t, seen, 2)
	assert.True(t, strings.HasPrefix(seen[0], "// POST /projects"))
	assert.Equal(t, "//! This body can't be sent yet:\n//!   - name: must have at most 8 characters\n"+
		"//! Fix it, then save and quit; empty the file to send nothing.\n"+`{"name": "much too long"}`, seen[1])
}

func TestEditNothing(t *testing.T) {
	t.Parallel()
	for _, content := range []string{"", "// only a comment\n", "//! This body can't be sent yet:\n"} {
		_, err := apicmd.Edit(t.Context(), apicmd.Editing{
			Template: "{}", Dir: t.TempDir(), Locale: testhelpers.Locale(t, "en_US"),
			Open: func(_ context.Context, path string) error { return os.WriteFile(path, []byte(content), 0o600) },
		})
		require.ErrorIs(t, err, apicmd.ErrNothingToSend, content)
	}
	// Broken JSON reopens the editor with the parser's error.
	opened := 0
	_, err := apicmd.Edit(t.Context(), apicmd.Editing{
		Template: "{}", Dir: t.TempDir(), Locale: testhelpers.Locale(t, "en_US"),
		Open: func(_ context.Context, path string) error {
			opened++
			if opened == 1 {
				return os.WriteFile(path, []byte(`{"a": }`), 0o600)
			}
			data, _ := os.ReadFile(path)
			assert.True(t, strings.HasPrefix(string(data), "//! This body can't be sent yet:\n//!   - "))
			return os.WriteFile(path, nil, 0o600)
		},
	})
	require.ErrorIs(t, err, apicmd.ErrNothingToSend)
	assert.Equal(t, 2, opened)
}
