package open_test

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/open"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	pageID  = "0199b000-0000-7000-8000-000000000c01"
	eventID = "0199b000-0000-7000-8000-000000000c02"
	chatID  = "0199b000-0000-7000-8000-000000000c03"
	calID   = "0199b000-0000-7000-8000-000000000c04"
	bobID   = "0199b000-0000-7000-8000-000000000601"
	storeCh = "0199b000-0000-7000-8000-000000000c06"
)

// browser records the links bp opens.
type browser struct {
	mu    sync.Mutex
	links []string
}

func (b *browser) open(link string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.links = append(b.links, link)
	return nil
}

func (b *browser) opened() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.links
}

func signedIn(t *testing.T) (*testhelpers.SignedIn, *browser) {
	t.Helper()
	f := testhelpers.SignIn(t, open.Command)
	b := &browser{}
	f.Sys.OpenURL = b.open
	f.Answer("GET /chats/", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": chatID, "kind": "channel", "name": "General"},
		map[string]any{"id": storeCh, "kind": "channel", "name": "store"},
	}})
	f.Answer("GET /documents/"+pageID, http.StatusOK, map[string]any{"id": pageID})
	f.Answer("GET /documents/"+eventID, http.StatusNotFound, map[string]any{"message": "not found"})
	f.Answer("GET /calendars/events/"+eventID, http.StatusOK, map[string]any{"id": eventID, "calendar": calID})
	f.Answer("GET /documents/"+chatID, http.StatusNotFound, map[string]any{"message": "not found"})
	f.Answer("GET /calendars/events/"+chatID, http.StatusNotFound, map[string]any{"message": "not found"})
	f.Answer("GET /chats/"+chatID, http.StatusOK, map[string]any{"id": chatID, "kind": "channel"})
	return f, b
}

func TestOpen(t *testing.T) {
	t.Parallel()
	f, b := signedIn(t)
	for _, tc := range []struct{ ref, path string }{
		{"", "/"},
		{"#2", "/tasks/2"},
		{"2", "/tasks/2"},
		{"store", "/projects/store"},
		{"engineering", "/project-groups/engineering"},
		{"#general", "/chats/" + chatID},
		{"general", "/chats/" + chatID},
		{"ch:general", "/chats/" + chatID},
		{"ch:store", "/chats/" + storeCh},
		{"p:store", "/projects/store"},
		{"pg:engineering", "/project-groups/engineering"},
		{"bob@example.com", "/chats/with/" + bobID},
		{"me", "/chats/with/" + testhelpers.UserID},
		{"@Bob Martin", "/chats/with/" + bobID},
		{"@bob martin", "/chats/with/" + bobID},
		{"@bob@example.com", "/chats/with/" + bobID},
		{"@me", "/chats/with/" + testhelpers.UserID},
		{pageID, "/docs/" + pageID + "/open"},
		{eventID, "/calendar?event=" + eventID + "&event_calendar=" + calID},
		{chatID, "/chats/" + chatID},
	} {
		args := []string{"open"}
		if tc.ref != "" {
			args = append(args, tc.ref)
		}
		code, stdout, stderr := f.Run(t, args...)
		require.Equal(t, exitcode.OK, code, "%s: %s", tc.ref, stderr)
		links := b.opened()
		require.NotEmpty(t, links)
		assert.True(t, strings.HasSuffix(links[len(links)-1], tc.path), "%s opens %s, not %s", tc.ref, tc.path, links)
		assert.Contains(t, stderr, "Opened ", tc.ref)
		assert.Empty(t, stdout, tc.ref)
	}
}

func TestOpenPrintsTheLink(t *testing.T) {
	t.Parallel()
	f, b := signedIn(t)
	code, stdout, stderr := f.Run(t, "o", "store", "--no-browser")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.True(t, strings.HasSuffix(stdout, "/projects/store\n"), stdout)
	assert.Empty(t, b.opened())

	code, stdout, stderr = f.Run(t, "o", "#2", "--jq", ".kind, .id")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"task\"\n\"2\"\n", stdout)

	f.Sys.OpenURL = func(string) error { return errors.New("no display") }
	code, stdout, stderr = f.Run(t, "o", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "no display")
	assert.True(t, strings.HasSuffix(stdout, "/projects/store\n"), "the link, when no browser opens")
}

func TestOpenCompletes(t *testing.T) {
	t.Parallel()
	f, _ := signedIn(t)
	code, stdout, stderr := f.Run(t, "open", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "store:")
	assert.Contains(t, stdout, "engineering:")
	assert.Contains(t, stdout, "General:#General\n", "a channel by its bare name")
	assert.Contains(t, stdout, "p\\:store:Store\n")
	assert.Contains(t, stdout, "ch\\:store:#store\n", "store is a project and a channel")
	assert.Contains(t, stdout, "pg\\:engineering:Engineering\n")
	assert.Contains(t, stdout, "ch\\:General:#General\n", "ch:g<tab> completes too")
	assert.Contains(t, stdout, "@bob@example.com:Bob Martin\n")
}

func TestOpenSaysWhatElseHasTheName(t *testing.T) {
	t.Parallel()
	f, b := signedIn(t)
	code, _, stderr := f.Run(t, "open", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.True(t, strings.HasSuffix(b.opened()[0], "/projects/store"), "the project first")
	assert.Contains(t, stderr, "store is also a channel (ch:store): add its prefix to open it")

	code, _, stderr = f.Run(t, "open", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.NotContains(t, stderr, "is also")
}

func TestOpenPagePath(t *testing.T) {
	t.Parallel()
	f, b := signedIn(t)
	// One answer for the root and for Specs: the walk picks Specs, then roadmap.
	f.Answer("GET /documents/tree", http.StatusOK, map[string]any{
		"folders":   []any{map[string]any{"id": calID, "name": "Specs"}},
		"documents": []any{map[string]any{"id": pageID, "name": "Roadmap"}},
	})

	code, _, stderr := f.Run(t, "o", "specs/roadmap")
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, b.opened(), 1)
	assert.True(t, strings.HasSuffix(b.opened()[0], "team.example.com/docs/"+pageID+"/open"), b.opened())
	calls := f.Calls()
	assert.Equal(t, "folder="+calID, calls[len(calls)-2].Query, "the page is looked for in Specs")
}

func TestOpenNotFound(t *testing.T) {
	t.Parallel()
	f, _ := signedIn(t)
	code, _, stderr := f.Run(t, "o", "nope")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "nothing named nope")

	code, _, _ = f.Run(t, "o", "#9")
	assert.Equal(t, exitcode.NotFound, code)

	code, _, _ = f.Run(t, "o", "pg:store")
	assert.Equal(t, exitcode.NotFound, code)

	code, _, _ = f.Run(t, "o", "ch:nope")
	assert.Equal(t, exitcode.NotFound, code)

	code, _, stderr = f.Run(t, "o", "@sam")
	assert.Equal(t, exitcode.Usage, code, "two members are called Sam")
	assert.Contains(t, stderr, "0199b000-0000-7000-8000-000000000602")

	code, _, _ = f.Run(t, "o", "@bob")
	assert.Equal(t, exitcode.NotFound, code, "a first name alone is not a name")

	code, _, stderr = f.Run(t, "o", "#random")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no channel #random")

	code, _, _ = f.Run(t, "o", "Specs/nothing")
	assert.Equal(t, exitcode.NotFound, code, "a path is a page's")

	code, _, _ = f.Run(t, "o", "a", "b")
	assert.Equal(t, exitcode.Usage, code)
}
