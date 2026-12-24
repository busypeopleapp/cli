package refs_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/auth"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/testhelpers"
)

// resolveCommand is bp resolve <kind> <ref>: what refs finds, in JSON;
// its flags complete each kind.
func resolveCommand(st *app.State) *cli.Command {
	flags := []cli.Flag{&cli.StringFlag{Name: refs.FlagProject}}
	for _, name := range []string{"group", "task", "member", "milestone", "sprint", "board", "status", "label"} {
		flags = append(flags, &cli.StringFlag{Name: name})
	}
	return complete.Set(&cli.Command{
		Name:  "resolve",
		Flags: flags,
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, c, err := st.Session(ctx, "")
			if err != nil {
				return err
			}
			r := refs.New(st, ws, c)
			ref := cmd.Args().Get(1)
			var out any
			switch cmd.Args().First() {
			case "group":
				out, err = r.ProjectGroup(ctx, ref)
			case "project":
				out, err = r.Project(ctx, ref)
			case "task":
				out, err = r.Task(ctx, ref)
			case "member":
				out, err = r.Member(ctx, ref)
			case "picture":
				img, errPicture := r.Picture(ctx, ref, 300)
				if errPicture != nil {
					return errPicture
				}
				out = map[string]int{"width": img.Bounds().Dx(), "height": img.Bounds().Dy()}
			default:
				out, err = inProject(ctx, st, cmd, r, cmd.Args().First(), ref)
			}
			if err != nil {
				return err
			}
			return st.Printer.Value(out, "")
		},
	}, complete.Spec{Flags: map[string]complete.Func{
		refs.FlagProject: refs.CompleteProjects(st),
		"group":          refs.CompleteProjectGroups(st),
		"task":           refs.CompleteTasks(st),
		"member":         refs.CompleteMembers(st),
		"milestone":      refs.CompleteMilestones(st),
		"sprint":         refs.CompleteSprints(st),
		"board":          refs.CompleteBoards(st),
		"status":         refs.CompleteStatuses(st),
		"label":          refs.CompleteLabels(st),
	}})
}

func inProject(ctx context.Context, st *app.State, cmd *cli.Command, r *refs.Resolver, kind, ref string) (any, error) {
	project, err := refs.ProjectOf(st, cmd)
	if err != nil {
		return nil, err
	}
	p, err := r.Project(ctx, project)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "milestone":
		return r.Milestone(ctx, p.Id, ref)
	case "sprint":
		return r.Sprint(ctx, p.Id, ref)
	case "board":
		return r.Board(ctx, p.Id, ref)
	case "status":
		return r.Status(ctx, p.Id, ref)
	default:
		return r.Label(ctx, p.Id, ref)
	}
}

type fixture struct {
	in  *testhelpers.Instance
	sys testhelpers.System
	env map[string]string
}

func signedIn(t *testing.T) *fixture {
	t.Helper()
	in := testhelpers.NewInstance(t)
	in.Seed()
	f := &fixture{
		in:  in,
		sys: testhelpers.System{Transport: in.Transport(), OpenURL: in.Browser(), Keyring: &testhelpers.Keyring{}},
		env: map[string]string{"BP_CONFIG_DIR": t.TempDir(), "BP_CACHE_DIR": t.TempDir()},
	}
	code, _, stderr := f.run(t, "auth", "ws", "http://team.example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	return f
}

func (f *fixture) run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return testhelpers.RunSystem(t, f.sys, f.env,
		[]app.CommandFunc{auth.Command, resolveCommand}, append([]string{"-n"}, args...)...)
}

// id resolves kind ref and returns the id (or number) of what it finds.
func (f *fixture) id(t *testing.T, args ...string) string {
	t.Helper()
	code, stdout, stderr := f.run(t, append([]string{"--json", "resolve"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &out))
	if id, ok := out["id"].(string); ok {
		return id
	}
	return strings.TrimSuffix(strings.TrimSuffix(jsonString(out["number"]), ".0"), "\n")
}

func jsonString(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func TestResolve(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	assert.Equal(t, testhelpers.GroupID, f.id(t, "group", "engineering"))
	assert.Equal(t, testhelpers.GroupID, f.id(t, "group", testhelpers.GroupID))
	assert.Equal(t, testhelpers.StoreID, f.id(t, "project", "store"))
	assert.Equal(t, testhelpers.SiteID, f.id(t, "project", testhelpers.SiteID))
	assert.Equal(t, "0199b000-0000-7000-8000-000000000702", f.id(t, "task", "#2"))
	assert.Equal(t, "0199b000-0000-7000-8000-000000000702", f.id(t, "task", "2"))

	assert.Equal(t, testhelpers.UserID, f.id(t, "member", "me"))
	assert.Equal(t, testhelpers.BobID, f.id(t, "member", "bob@example.com"))
	assert.Equal(t, testhelpers.BobID, f.id(t, "member", "bob martin"))
	assert.Equal(t, testhelpers.SamTwoID, f.id(t, "member", testhelpers.SamTwoID))

	assert.Equal(t, testhelpers.MilestoneID, f.id(t, "--project", "store", "milestone", "m1 AUTH"))
	assert.Equal(t, "2", f.id(t, "--project", "store", "sprint", "current"))
	assert.Equal(t, "3", f.id(t, "--project", "store", "sprint", "3"))
	assert.Equal(t, testhelpers.BoardID, f.id(t, "--project", "store", "board", "main"))
	assert.Equal(t, testhelpers.DoingID, f.id(t, "--project", "store", "status", "doing"))
	assert.Equal(t, testhelpers.LowID, f.id(t, "--project", "store", "label", "low"))
	assert.Equal(t, testhelpers.HighID, f.id(t, "--project", "store", "label", "priority::high"))
	assert.Equal(t, testhelpers.HighID, f.id(t, "--project", "store", "label", "P::high"))
	assert.Equal(t, testhelpers.SizeHighID, f.id(t, "--project", "store", "label", "size::high"))
}

func TestDefaultProject(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, _, stderr := f.run(t, "resolve", "status", "doing")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "give the project with --project, or set one with bp config set default-project <slug>")

	f.env["BP_CONFIG_DIR"] = writeConfig(t, f.env["BP_CONFIG_DIR"], `default-project = "store"`)
	assert.Equal(t, testhelpers.DoingID, f.id(t, "status", "doing"))
}

func TestResolveErrors(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for _, tc := range []struct {
		args   []string
		code   int
		stderr string
	}{
		{[]string{"group", "nope"}, exitcode.NotFound, "no project group nope in team.example.com: see bp pg ls"},
		{[]string{"project", "nope"}, exitcode.NotFound, "no project nope in team.example.com: see bp p ls"},
		{[]string{"task", "#9"}, exitcode.NotFound, "no task #9 in team.example.com"},
		{[]string{"task", "abc"}, exitcode.Usage, "abc is not a task number, such as #124"},
		{[]string{"member", "sam"}, exitcode.Usage, "sam names several: give one of their ids, " +
			testhelpers.SamOneID + ", " + testhelpers.SamTwoID},
		{[]string{"member", "gone@example.com"}, exitcode.NotFound, "no member gone@example.com in team.example.com"},
		{[]string{"--project", "store", "milestone", "M9"}, exitcode.NotFound, "no milestone M9 in this project"},
		{[]string{"--project", "store", "sprint", "1x"}, exitcode.NotFound, "no sprint 1x in this project"},
		{[]string{"--project", "store", "label", "high"}, exitcode.Usage, "high names several: give one of their ids, " +
			testhelpers.HighID + ", " + testhelpers.SizeHighID},
		{[]string{"--project", "site", "status", "doing"}, exitcode.NotFound, ""},
	} {
		code, _, stderr := f.run(t, append([]string{"resolve"}, tc.args...)...)
		assert.Equal(t, tc.code, code, tc.args)
		assert.Contains(t, stderr, tc.stderr, tc.args)
	}
}

func TestComplete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	complete := func(args ...string) string {
		code, stdout, _ := f.run(t, append(append([]string{"resolve"}, args...), "--generate-shell-completion")...)
		require.Equal(t, exitcode.OK, code)
		return stdout
	}
	assert.Equal(t, "store:Store\nsite:Web site\n", complete("--project"))
	assert.Equal(t, "engineering:Engineering\n", complete("--group"))
	assert.Equal(t, "1:#1 Write the notes (store)\n2:#2 Ship the cart (store)\n", complete("--task"))
	assert.Equal(t, "me:ada@example.com\nada@example.com:Ada Lovelace\nbob@example.com:Bob Martin\n"+
		"sam@example.com:Sam\nsamantha@example.com:Sam\n", complete("--member"))
	// A name with spaces is typed by its id.
	assert.Equal(t, testhelpers.MilestoneID+":M1 auth\nLaunch\n", complete("--project", "store", "--milestone"))
	assert.Equal(t, "current\n2:2026-12-14 - 2026-12-27\n3:2026-12-28 - 2027-01-10\n",
		complete("--project", "store", "--sprint"))
	assert.Equal(t, "main:Main\nmy-work:My work\n", complete("--project", "store", "--board"))
	assert.Equal(t, testhelpers.TodoID+":To do\nDoing\n", complete("--project", "store", "--status"))
	assert.Equal(t, "priority\\:\\:high:priority\npriority\\:\\:low:priority\nsize\\:\\:high:size\n",
		complete("--project", "store", "--label"))
	// No project: nothing.
	assert.Empty(t, complete("--status"))
}

func TestCompleteTaskNumbers(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	tab := func(word string) string {
		env := maps.Clone(f.env)
		env[complete.WordEnv] = word
		code, stdout, stderr := testhelpers.RunSystem(t, f.sys, env,
			[]app.CommandFunc{auth.Command, resolveCommand},
			"-n", "resolve", "--task", "--generate-shell-completion")
		require.Equal(t, exitcode.OK, code, stderr)
		return stdout
	}
	// Tasks of others too: the number typed, then those one digit longer.
	assert.Equal(t, "15:#15 Fix the footer (site)\n158:#158 Count the stock (store)\n", tab("15"))
	assert.Equal(t, "1:#1 Write the notes (store)\n15:#15 Fix the footer (site)\n", tab("1"))
	// A word that is no number keeps to the user's tasks.
	assert.Equal(t, "2:#2 Ship the cart (store)\n", tab("Ship"))
}

// writeConfig writes config.toml in dir and returns dir.
func writeConfig(t *testing.T, dir, content string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content+"\n"), 0o600))
	return dir
}
