package complete_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/complete"
)

func TestPrint(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	complete.Print(&out, []complete.Value{
		{Value: "en"},
		{Value: "#124", Description: "Write the notes\n(In progress)"},
		{Value: "a:b", Description: "colon"},
	})
	assert.Equal(t, "en\n#124:Write the notes (In progress)\na\\:b:colon\n", out.String())
}

func TestComplete(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "commands", args: nil, want: "tasks:List tasks\n"},
		{name: "global flag value", args: []string{"--lang"}, want: "en:English\nfr:French\n"},
		{name: "inherited flag value", args: []string{"tasks", "--lang"}, want: "en:English\nfr:French\n"},
		{name: "short name", args: []string{"tasks", "-s"}, want: "open\ndone\n"},
		{name: "flag without values", args: []string{"--dir"}, want: ""},
		{name: "partial flag", args: []string{"--la"}, want: "--lang:language of bp\n"},
		{name: "first argument", args: []string{"tasks"}, want: "#1:First\n#2:Second\n"},
		{name: "after a flag value", args: []string{"tasks", "--status", "open"}, want: "#1:First\n#2:Second\n"},
		{name: "rest", args: []string{"tasks", "#1"}, want: "more\n"},
		{name: "rest again", args: []string{"tasks", "#1", "more"}, want: "more\n"},
		{name: "error is silent", args: []string{"tasks", "--assignee"}, want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := run(t, time.Second, tc.args...)
			assert.Equal(t, tc.want, out)
		})
	}
}

func TestMatch(t *testing.T) {
	t.Parallel()
	values := []complete.Value{
		{Value: "01a2", Description: "projects/Mobile apps/plan"},
		{Value: "Specs/roadmap", Description: "Roadmap"},
		{Value: "site", Description: "Web site"},
	}
	for _, tc := range []struct {
		word string
		want []string
	}{
		{word: "", want: []string{"01a2", "Specs/roadmap", "site"}},
		{word: "Sp", want: []string{"Specs/roadmap"}},
		{word: "0", want: []string{"01a2"}},
		{word: "mobi", want: []string{"01a2"}},
		{word: "ROAD", want: []string{"Specs/roadmap"}},
		{word: "s", want: []string{"site"}},
		{word: "web", want: []string{"site"}},
		{word: "nothing", want: nil},
	} {
		var got []string
		for _, value := range complete.Match(values, tc.word) {
			got = append(got, value.Value)
		}
		assert.Equal(t, tc.want, got, tc.word)
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	values := []complete.Value{
		{Value: "en"},
		{Value: "#124", Description: "Write the notes (In progress)"},
		{Value: "a:b", Description: "colon: here"},
	}
	var out bytes.Buffer
	complete.Print(&out, values)
	assert.Equal(t, values, complete.Parse(&out))
}

func TestWord(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		word string
		args []string
		want string
	}{
		{word: "Sec", args: []string{"tasks"}, want: "#2:Second\n"},
		{word: "#1", args: []string{"tasks"}, want: "#1:First\n"},
		{word: "ta", want: "tasks:List tasks\n"},
		{word: "fr", args: []string{"--lang"}, want: "fr:French\n"},
		{word: "zzz", args: []string{"tasks"}, want: ""},
	} {
		var out bytes.Buffer
		root := tree(&out)
		complete.Install(root, time.Second, func(name string) string {
			if name == complete.WordEnv {
				return tc.word
			}
			return ""
		})
		args := append(append([]string{"bp"}, tc.args...), "--generate-shell-completion")
		require.NoError(t, root.Run(t.Context(), args))
		assert.Equal(t, tc.want, out.String(), tc.word)
	}
}

func TestTimeout(t *testing.T) {
	t.Parallel()
	start := time.Now()
	out := run(t, 20*time.Millisecond, "tasks", "--project")
	assert.Empty(t, out)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func run(t *testing.T, timeout time.Duration, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	root := tree(&out)
	complete.Install(root, timeout, nil)
	err := root.Run(t.Context(), append(append([]string{"bp"}, args...), "--generate-shell-completion"))
	require.NoError(t, err)
	return out.String()
}

func tree(out *bytes.Buffer) *cli.Command {
	tasks := complete.Set(&cli.Command{
		Name:  "tasks",
		Usage: "List tasks",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "status", Aliases: []string{"s"}},
			&cli.StringFlag{Name: "assignee"},
			&cli.StringFlag{Name: "project"},
		},
		Action: func(context.Context, *cli.Command) error { return errors.New("not run") },
	}, complete.Spec{
		Flags: map[string]complete.Func{
			"status": complete.Words("open", "done"),
			"assignee": func(context.Context, *cli.Command) ([]complete.Value, error) {
				return []complete.Value{{Value: "me"}}, errors.New("offline")
			},
			"project": func(ctx context.Context, _ *cli.Command) ([]complete.Value, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
		},
		Args: []complete.Func{complete.Static(
			complete.Value{Value: "#1", Description: "First"},
			complete.Value{Value: "#2", Description: "Second"},
		)},
		Rest: complete.Words("more"),
	})
	return complete.Set(&cli.Command{
		Name:                  "bp",
		EnableShellCompletion: true,
		HideHelpCommand:       true,
		Writer:                out,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "lang", Usage: "`language` of bp"},
			&cli.StringFlag{Name: "dir", TakesFile: true},
			&cli.BoolFlag{Name: "json"},
		},
		Commands: []*cli.Command{tasks},
	}, complete.Spec{Flags: map[string]complete.Func{"lang": complete.Static(
		complete.Value{Value: "en", Description: "English"},
		complete.Value{Value: "fr", Description: "French"},
	)}})
}
