package e2e_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// exportTimeout is how long an export may take: the server builds those
// that wait once a minute.
const exportTimeout = 90 * time.Second

// adminHost is the administration of the instance.
const adminHost = "https://admin.example.com"

// administrator is bp with the session of the administrator of the
// instance, given as a script would.
func (s *stack) administrator(t *testing.T) *machine {
	t.Helper()
	token, _ := s.signIn(t, "admin@example.com", "")
	return &machine{
		sys: testhelpers.System{Transport: s.http.Transport, Keyring: &testhelpers.Keyring{}},
		env: map[string]string{
			"BP_CONFIG_DIR": t.TempDir(), "BP_CACHE_DIR": t.TempDir(), "BP_TOKEN": token, "BP_WORKSPACE": adminHost,
		},
	}
}

// TestAdmin has the administrator of an instance make a workspace, manage
// who is in it, answer their data requests, then delete it and bring it
// back.
func TestAdmin(t *testing.T) {
	t.Parallel()
	if os.Getenv("BP_E2E") == "" {
		t.Skip("needs Docker: make e2e")
	}
	s := startStack(t, "Alice", "Bob")
	bp := s.administrator(t)

	var made struct {
		Slug    string  `json:"slug"`
		State   string  `json:"state"`
		Storage *string `json:"storage"`
		Locale  string  `json:"locale"`
	}
	read := func(out string) {
		t.Helper()
		made.Storage = nil
		require.NoError(t, json.Unmarshal([]byte(out), &made), out)
	}
	read(bp.run(t, "--json", "adm", "ws", "create", "Design team", "--owner", address("Alice"),
		"--locale", "fr_FR"))
	assert.Equal(t, "design-team", made.Slug)
	assert.Equal(t, "fr_FR", made.Locale)
	assert.Contains(t, bp.run(t, "adm", "ws", "ls", "design"), "design-team\tDesign team")
	bp.run(t, "adm", "ws", "members", "add", "design-team", address("Bob"))
	members := bp.run(t, "adm", "ws", "members", "ls", "design-team")
	assert.Contains(t, members, address("Alice")+"\tadmin")
	assert.Contains(t, members, address("Bob")+"\tmember")
	bp.run(t, "adm", "ws", "admins", "grant", "design-team", address("Bob"))
	assert.Contains(t, bp.run(t, "adm", "ws", "members", "ls", "design-team"), address("Bob")+"\tadmin")
	bp.run(t, "adm", "ws", "admins", "revoke", "design-team", address("Bob"))
	t.Log("a workspace is made, with its members")

	read(bp.run(t, "--json", "--yes", "adm", "ws", "update", "design-team", "--name", "Drawing", "--slug", "drawing",
		"--state", "read-only"))
	assert.Equal(t, "drawing", made.Slug)
	assert.Equal(t, "read_only", made.State)
	assert.Equal(t, "fr_FR", made.Locale, "another change leaves it")
	bp.run(t, "adm", "ws", "update", "drawing", "--state", "active", "--locale", "en_US")
	assert.Contains(t, bp.run(t, "adm", "ws", "show", "drawing"), "en_US")
	if made.Storage == nil {
		bp.run(t, "--yes", "adm", "ws", "update", "drawing", "--storage", "files")
	}
	assert.Contains(t, bp.run(t, "adm", "ws", "show", "drawing"), "files")
	bp.run(t, "adm", "ws", "update", "drawing", "--description", "Who draws")
	bp.run(t, "adm", "ws", "update", "drawing", "--name", "Drawing")
	assert.Contains(t, bp.run(t, "adm", "ws", "show", "drawing"), "Who draws", "another change leaves it")
	bp.run(t, "adm", "ws", "update", "drawing", "--description", "")
	assert.NotContains(t, bp.run(t, "adm", "ws", "show", "drawing"), "Who draws")
	t.Log("and changed")
	read(bp.run(t, "--json", "adm", "ws", "create", "No files", "--no-storage", "--owner", address("Alice")))
	assert.Nil(t, made.Storage)
	bp.run(t, "adm", "ws", "members", "add", "no-files", address("Bob"))
	bp.run(t, "--yes", "adm", "ws", "members", "rm", "no-files", address("Bob"))
	assert.NotContains(t, bp.run(t, "adm", "ws", "members", "ls", "no-files"), address("Bob"), "they left")
	read(bp.run(t, "--json", "--yes", "adm", "ws", "update", "no-files", "--storage", "files"))
	assert.NotNil(t, made.Storage)
	t.Log("one is made without a storage, and gets one later")
	nameDevice(t, bp, s.administrator(t))
	createUsers(t, s, bp)
	manageUsers(t, s, bp)
	managePlans(t, bp)
	manageSettings(t, bp)
	manageStorages(t, bp)
	manageProviders(t, bp)
	manageNodes(t, bp)

	var export struct {
		ID string `json:"id"`
	}
	out := bp.run(t, "--json", "--yes", "adm", "ws", "export-member", "drawing", address("Bob"))
	require.NoError(t, json.Unmarshal([]byte(out), &export), out)
	archive := filepath.Join(t.TempDir(), "bob.zip")
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		code, _, stderr := bp.try(t, "", "me", "export", "download", export.ID, "--output", archive)
		assert.Equal(c, exitcode.OK, code, stderr)
	}, exportTimeout, pollEvery)
	data, err := os.ReadFile(archive)
	require.NoError(t, err)
	assert.Equal(t, "PK", string(data[:min(2, len(data))]), "a ZIP archive")
	code, _, _ := bp.try(t, "", "--yes", "adm", "ws", "erase-member", "drawing", address("Alice"),
		"--confirm", address("Alice"))
	assert.Equal(t, exitcode.Conflict, code, "the last admin stays")
	bp.run(t, "--yes", "adm", "ws", "erase-member", "drawing", address("Bob"), "--confirm", address("Bob"))
	assert.NotContains(t, bp.run(t, "adm", "ws", "members", "ls", "drawing"), address("Bob"))
	t.Log("the data of a member is exported, then erased")

	bp.run(t, "--yes", "adm", "ws", "rm", "drawing")
	assert.NotContains(t, bp.run(t, "adm", "ws", "ls"), "drawing")
	assert.Contains(t, bp.run(t, "adm", "ws", "ls", "--deleted"), "drawing")
	bp.run(t, "adm", "ws", "restore", "drawing")
	assert.Contains(t, bp.run(t, "adm", "ws", "members", "ls", "drawing"), address("Alice")+"\tadmin")
	t.Log("it is deleted, and brought back")
}

// createUsers has the administrator create a user in two workspaces, who
// answers the invitation, and be refused others.
func createUsers(t *testing.T, s *stack, bp *machine) {
	t.Helper()
	carol := address("Carol")
	bp.run(t, "adm", "u", "create", "Carol Example <"+carol+">", "--workspace", "drawing", "--workspace", "no-files",
		"--nickname", "caro")
	assert.Contains(t, bp.run(t, "adm", "u", "ls", carol), carol+"\t\tinvited")
	in := bp.run(t, "adm", "u", "ws", carol)
	assert.Contains(t, in, "drawing\tDrawing\tmember")
	assert.Contains(t, in, "no-files\tNo files\tmember")
	assert.Regexp(t, `(?m)^Name: Carol Example \(caro\)$`, bp.run(t, "adm", "u", "show", carol))
	assert.Contains(t, bp.run(t, "--json", "adm", "ws", "members", "resend", "no-files", carol),
		`"activation_link": null`, "sent by mail")
	code, _, said := bp.try(t, "", "adm", "ws", "members", "resend", "no-files", carol)
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, said, "once an hour")
	activated, err := s.client(t, "", "").UsersActivatePatchWithResponse(t.Context(), nil,
		api.UsersActivatePatchJSONRequestBody{Password: password, Token: s.mailedToken(t, carol)})
	require.NoError(t, err)
	require.Less(t, activated.StatusCode(), http.StatusMultipleChoices, string(activated.Body))
	assert.Contains(t, bp.run(t, "adm", "u", "ls", carol), carol+"\t\tactive")

	code, _, said = bp.try(t, "", "adm", "ws", "members", "resend", "drawing", carol)
	assert.Equal(t, exitcode.Conflict, code, said)

	code, _, said = bp.try(t, "", "adm", "u", "create", "Carol Example <"+carol+">", "--workspace", "drawing")
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, said, "already has an account")
	bp.run(t, "adm", "plans", "create", "Full", "--users", "1")
	bp.run(t, "adm", "ws", "update", "no-files", "--plan", "Full")
	code, _, said = bp.try(t, "", "adm", "u", "create", "Dave Example <"+address("Dave")+">", "--workspace", "no-files")
	assert.Equal(t, exitcode.Forbidden, code, said)
	assert.Contains(t, said, "No files", "the server names the workspace")
	assert.NotContains(t, bp.run(t, "adm", "u", "ls"), address("Dave"), "nothing is left half made")
	bp.run(t, "adm", "ws", "update", "no-files", "--plan", "none")
	bp.run(t, "--yes", "adm", "plans", "rm", "Full")
	t.Log("a user is created, and answers the invitation")
}

// manageUsers has the administrator read a user, rename them in the
// instance and in the workspace drawing, sign them out, and disable them
// for a while.
func manageUsers(t *testing.T, s *stack, bp *machine) {
	t.Helper()
	bob := address("Bob")
	assert.Contains(t, bp.run(t, "adm", "u", "ls", "--sort", "role", "-L", "1"), "admin@example.com\tinstance admin")
	assert.Contains(t, bp.run(t, "adm", "u", "ws", bob), "drawing\tDrawing\tmember\tactive")
	bp.run(t, "adm", "u", "names", bob, "--first-name", "Robert", "--last-name", "Martin")
	bp.run(t, "adm", "u", "names", bob, "drawing", "--first-name", "Bobby")
	shown := bp.run(t, "adm", "u", "show", bob)
	assert.Regexp(t, `(?m)^Name: Robert Martin$`, shown, "the name in the instance")
	assert.Regexp(t, `(?m)^In Drawing: Bobby Example$`, shown, "their last name there stays")
	bp.run(t, "adm", "u", "names", bob, "--first-name", "", "--last-name", "")
	assert.NotContains(t, bp.run(t, "adm", "u", "show", bob), "Robert")
	var u struct {
		ID string `json:"id"`
	}
	shown = bp.run(t, "--json", "adm", "u", "show", bob)
	require.NoError(t, json.Unmarshal([]byte(shown), &u), shown)
	bp.run(t, "api", "admin", "PATCH", "/users/"+u.ID+"/names", "-d", `{"title":""}`)

	bp.run(t, "adm", "u", "update", bob, "--locale", "fr_FR", "--timezone", "Asia/Tokyo")
	shown = bp.run(t, "adm", "u", "show", bob)
	assert.Contains(t, shown, "fr_FR")
	assert.Contains(t, shown, "Asia/Tokyo")
	bp.run(t, "adm", "u", "update", bob, "--locale", "en_US", "--timezone", "")
	assert.NotContains(t, bp.run(t, "adm", "u", "show", bob), "Asia/Tokyo")

	s.signIn(t, bob, "")
	var ended []struct {
		Ended int `json:"ended"`
	}
	out := bp.run(t, "--json", "--yes", "adm", "u", "sign-out", bob)
	require.NoError(t, json.Unmarshal([]byte(out), &ended), out)
	require.Len(t, ended, 1)
	assert.Positive(t, ended[0].Ended)
	bp.run(t, "--yes", "adm", "u", "reset-mfa", bob)
	bp.run(t, "--yes", "adm", "u", "update", bob, "--disabled", "--instance-admin")
	assert.Contains(t, bp.run(t, "adm", "u", "ls", bob), bob+"\tinstance admin\tdisabled")
	assert.Contains(t, bp.run(t, "adm", "u", "ls", "--sort", "account", "-L", "1"), bob, "the disabled first")
	bp.run(t, "--yes", "adm", "u", "update", bob, "--disabled=false", "--instance-admin=false")
	assert.Contains(t, bp.run(t, "adm", "u", "ls", bob), bob+"\t\tactive")
	code, _, _ := bp.try(t, "", "--yes", "adm", "u", "update", "me", "--disabled")
	assert.Equal(t, exitcode.Forbidden, code, "not their own account")
	t.Log("a user is read, renamed, signed out and disabled for a while")
}

// managePlans has the administrator make a plan, give it to the workspace
// drawing, change it, copy it, then delete both.
func managePlans(t *testing.T, bp *machine) {
	t.Helper()
	assert.Contains(t, bp.run(t, "adm", "plans", "features"), "guests\t")
	var limits []struct {
		Key string `json:"key"`
	}
	out := bp.run(t, "--json", "adm", "plans", "limits")
	require.NoError(t, json.Unmarshal([]byte(out), &limits), out)
	require.NotEmpty(t, limits)
	limit := limits[0].Key

	bp.run(t, "adm", "plans", "create", "Small team", "--users", "5", "--storage", "1.5GB", "--call-participants", "4",
		"--feature", "all", "--limit", limit+"=7")
	bp.run(t, "adm", "ws", "update", "drawing", "--plan", "Small team")
	assert.Contains(t, bp.run(t, "adm", "plans", "ls", "small"), "Small team\t1\t5\t1.5 GB\tunlimited")
	shown := bp.run(t, "adm", "plans", "show", "Small team")
	assert.Contains(t, shown, "People in a call: 4")
	assert.Contains(t, shown, ": 7\n")

	file := filepath.Join(t.TempDir(), "plan.json")
	require.NoError(t, os.WriteFile(file, []byte(bp.run(t, "--json", "adm", "plans", "show", "Small team")), 0o600))
	bp.run(t, "adm", "plans", "create", "Copy", "--file", file, "--users", "6")
	assert.Contains(t, bp.run(t, "adm", "plans", "ls"), "Copy\t0\t6\t1.5 GB")

	bp.run(t, "adm", "plans", "update", "Small team", "--name", "Team", "--users", "unlimited", "--storage", "2GB",
		"--description", "For small ones", "--limit", limit+"=unlimited", "--remove-feature", "guests")
	var plan struct {
		Users       *int64           `json:"users"`
		Storage     *int64           `json:"storage"`
		Description string           `json:"description"`
		Features    []string         `json:"features"`
		Limits      map[string]int64 `json:"limits"`
	}
	out = bp.run(t, "--json", "adm", "plans", "show", "Team")
	require.NoError(t, json.Unmarshal([]byte(out), &plan), out)
	assert.Nil(t, plan.Users)
	assert.Equal(t, new(int64(2<<30)), plan.Storage)
	assert.Equal(t, "For small ones", plan.Description)
	assert.NotEmpty(t, plan.Features)
	assert.NotContains(t, plan.Features, "guests")
	assert.Empty(t, plan.Limits)
	bp.run(t, "adm", "plans", "update", "Team", "--description", "")
	assert.NotContains(t, bp.run(t, "adm", "plans", "show", "Team"), "For small ones")
	code, _, _ := bp.try(t, "", "adm", "plans", "create", "Team")
	assert.Equal(t, exitcode.Conflict, code, "a plan has that name")

	// Drawing has one: it is taken off it.
	bp.run(t, "--yes", "adm", "plans", "rm", "Team", "Copy")
	assert.NotContains(t, bp.run(t, "adm", "plans", "ls"), "Team")
	assert.Contains(t, bp.run(t, "adm", "ws", "show", "drawing"), "none, so no limit")
	t.Log("a plan is made, given to a workspace, changed, copied and deleted")
}

// manageSettings has the administrator read all the settings, and change
// some, a secret included.
func manageSettings(t *testing.T, bp *machine) {
	t.Helper()
	type setting struct {
		Key       string `json:"key"`
		Type      string `json:"type"`
		Value     string `json:"value"`
		Default   string `json:"default"`
		Sensitive bool   `json:"sensitive"`
	}
	var all []setting
	out := bp.run(t, "--json", "adm", "settings", "ls")
	require.NoError(t, json.Unmarshal([]byte(out), &all), out)
	require.Greater(t, len(all), 50, "all the pages")

	// What bp shows of a value, it takes back as the same one.
	tried := map[string]bool{}
	for _, s := range all {
		if s.Sensitive || s.Value != s.Default || tried[s.Type] {
			continue
		}
		tried[s.Type] = true
		shown := strings.TrimSuffix(bp.run(t, "adm", "settings", "get", s.Key), "\n")
		var now setting
		out = bp.run(t, "--json", "--yes", "adm", "settings", "set", s.Key, shown)
		require.NoError(t, json.Unmarshal([]byte(out), &now), out)
		assert.Equal(t, s.Value, now.Value, s.Key)
	}
	assert.True(t, tried["bool"] && tried["string"] && tried["duration"], tried)

	const purge = "workspaces.workspaces.purge_days"
	bp.run(t, "--yes", "adm", "settings", "set", purge, "12")
	assert.Contains(t, bp.run(t, "adm", "settings", "ls", "--category", "workspaces", "--changed"),
		purge+"\t12\t30")
	bp.run(t, "--yes", "adm", "settings", "set", purge, "--default")
	assert.NotContains(t, bp.run(t, "adm", "settings", "ls", "--changed"), purge)

	const secret = "metrics.token"
	require.True(t, slices.ContainsFunc(all, func(s setting) bool { return s.Key == secret && s.Sensitive }))
	code, _, said := bp.try(t, "p?ss>w~rd é 0123456789", "--yes", "adm", "settings", "set", secret, "--stdin")
	require.Equal(t, exitcode.OK, code, said)
	assert.Equal(t, "p?ss>w~rd é 0123456789\n", bp.run(t, "adm", "settings", "get", secret, "--reveal"))
	assert.NotContains(t, bp.run(t, "adm", "settings", "ls"), "p?ss")
	bp.run(t, "--yes", "adm", "settings", "set", secret, "--default")
	code, _, said = bp.try(t, "", "--yes", "adm", "settings", "set", "auth.mfa_required_for_instance_admins", "on")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, said, "you have no second factor")
	t.Log("settings are read, changed and given back their defaults")
}

// manageStorages has the administrator check and make a storage beside
// files, the one of the instance, change it, make it the default one for a
// while, then delete it.
func manageStorages(t *testing.T, bp *machine) {
	t.Helper()
	assert.Contains(t, bp.run(t, "adm", "storages", "ls"), "files\tlocal\tdefault\t")
	bp.run(t, "adm", "storages", "validate", "files")
	code, _, said := bp.try(t, "", "adm", "storages", "validate", "local", "--root-path", "/proc/nowhere")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, said, "/proc/nowhere", "the server says what fails")

	bp.run(t, "adm", "storages", "create", "local", "second", "--root-path", "/files/second", "--file-mode", "640")
	shown := bp.run(t, "adm", "storages", "show", "second")
	assert.Contains(t, shown, "/files/second")
	assert.Contains(t, shown, "640")
	code, _, _ = bp.try(t, "", "adm", "storages", "create", "local", "second", "--root-path", "/files/third")
	assert.Equal(t, exitcode.Conflict, code, "a storage has that name")
	bp.run(t, "adm", "storages", "update", "second", "--name", "other", "--root-path", "/files/other")
	assert.Contains(t, bp.run(t, "adm", "storages", "ls", "oth"), "other\tlocal\t\t0 B\t/files/other")
	bp.run(t, "adm", "storages", "default", "other")
	assert.Contains(t, bp.run(t, "adm", "storages", "ls"), "files\tlocal\t\t")
	bp.run(t, "adm", "storages", "default", "files")
	bp.run(t, "--yes", "adm", "storages", "rm", "other")
	assert.NotContains(t, bp.run(t, "adm", "storages", "ls"), "other")
	code, _, said = bp.try(t, "", "--yes", "adm", "storages", "rm", "files")
	assert.Equal(t, exitcode.Conflict, code, said)
	assert.Contains(t, bp.run(t, "adm", "storages", "ls"), "files\tlocal\tdefault\t", "workspaces use it")
	t.Log("a storage is checked, made, changed, made the default one and deleted")
}

// manageProviders has the administrator give a sign-in provider its
// credentials, then offer it for a while.
func manageProviders(t *testing.T, bp *machine) {
	t.Helper()
	assert.Contains(t, bp.run(t, "adm", "providers", "ls"), "github\toff\tnone\thttps://")
	code, _, said := bp.try(t, "", "adm", "providers", "on", "github")
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, said, "bp adm providers set github")
	code, _, said = bp.try(t, "the secret\n", "adm", "providers", "set", "github", "--client-id", "app", "--stdin")
	require.Equal(t, exitcode.OK, code, said)
	assert.Contains(t, bp.run(t, "adm", "providers", "ls"), "github\toff\tset\t")
	bp.run(t, "adm", "providers", "on", "github")
	assert.Contains(t, bp.run(t, "adm", "providers", "ls"), "github\ton\tset\t")
	assert.Equal(t, "the secret\n", bp.run(t, "adm", "settings", "get", "auth.github.client_secret", "--reveal"))
	bp.run(t, "--yes", "adm", "providers", "off", "github")
	assert.Contains(t, bp.run(t, "adm", "providers", "ls"), "github\toff\tset\t")

	key := "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----"
	code, _, said = bp.try(t, key, "adm", "providers", "set", "apple", "--client-id", "tech.example",
		"--team-id", "TEAM", "--key-id", "KEY", "--stdin")
	require.Equal(t, exitcode.OK, code, said)
	assert.Contains(t, bp.run(t, "adm", "providers", "ls"), "apple\toff\tset\t")
	assert.Equal(t, key, strings.TrimSpace(bp.run(t, "adm", "settings", "get", "auth.apple.private_key", "--reveal")))
	t.Log("a sign-in provider gets its credentials, is offered, then isn't")
}

// nameDevice has the session of other, a second bp of the same user, named
// after its machine at a refresh.
func nameDevice(t *testing.T, bp, other *machine) {
	t.Helper()
	assert.NotContains(t, bp.run(t, "me", "sessions", "ls"), "Ada’s laptop")
	other.run(t, "--device-name", "Ada’s laptop", "api", "admin", "GET", "/sessions/refresh")
	assert.Contains(t, bp.run(t, "me", "sessions", "ls"), "\tAda’s laptop\t")
	t.Log("a session has the name of its machine")
}

// manageNodes has the administrator register the servers of the calls,
// change them, drain them, then delete them. None is started: the state of
// one that is connected is for the tests of the server.
func manageNodes(t *testing.T, bp *machine) {
	t.Helper()
	code, _, said := bp.try(t, "", "adm", "nodes", "ls")
	if code == exitcode.ServerTooOld {
		t.Log("nodes skipped, the server has none: ", said)
		return
	}
	require.Equal(t, exitcode.OK, code, said)
	made := bp.run(
		t,
		"adm",
		"nodes",
		"create",
		"sfu",
		"calls-1",
		"--url",
		"wss://sfu.example.com/",
		"--capacity",
		"100",
	)
	assert.Regexp(t, `^SFU_CONTROL_URL=https://api\.example\.com\nSFU_CONTROL_KEY=bpn_\S{43,}\n$`, made)
	var out struct {
		Key string `json:"key"`
	}
	require.NoError(t, json.Unmarshal([]byte(bp.run(t, "--json", "adm", "nodes", "create", "turn", "turn-1",
		"--turn-url", "turn:turn.example.com:3478?transport=udp", "--turn-url", "turns:turn.example.com:5349",
		"--capacity", "200", "--region", "Paris", "--draining")), &out))
	assert.NotEmpty(t, out.Key)
	code, _, _ = bp.try(
		t,
		"",
		"adm",
		"nodes",
		"create",
		"sfu",
		"calls-1",
		"--url",
		"wss://b.example.com/",
		"--capacity",
		"1",
	)
	assert.Equal(t, exitcode.Conflict, code, "the name is taken")
	assert.Contains(
		t,
		bp.run(t, "adm", "nodes", "ls", "--type", "turn"),
		"turn-1\tturn\tdraining\tnever connected\t?/200",
	)

	bp.run(
		t,
		"adm",
		"nodes",
		"update",
		"turn-1",
		"--turn-url",
		"turn:relay.example.com",
		"--region",
		"",
		"--name",
		"turn-2",
	)
	shown := bp.run(t, "adm", "nodes", "show", "turn-2")
	assert.Contains(t, shown, "turn:relay.example.com")
	assert.NotContains(t, shown, "turns:")
	assert.NotContains(t, shown, "Paris")
	assert.Contains(t, bp.run(t, "adm", "nodes", "ls"), "turn-2")
	first := bp.run(t, "--yes", "adm", "nodes", "replace-key", "calls-1")
	assert.NotEqual(t, made, first)

	bp.run(t, "adm", "nodes", "drain", "calls-1", "--wait", "--max-wait", "30s")
	assert.Contains(t, bp.run(t, "adm", "nodes", "show", "calls-1"), "State: draining")
	bp.run(t, "adm", "nodes", "activate", "calls-1")
	assert.Contains(t, bp.run(t, "adm", "nodes", "keys"), "room\t")
	bp.run(t, "--yes", "adm", "nodes", "rotate-key", "turn", "--drop-old")
	bp.run(t, "--yes", "adm", "nodes", "rm", "calls-1")
	bp.run(t, "--yes", "adm", "nodes", "rm", "turn-2")
	code, _, _ = bp.try(t, "", "adm", "nodes", "show", "turn-2")
	assert.Equal(t, exitcode.NotFound, code)
	t.Log("the servers of the calls are registered, changed, drained and deleted")
}
