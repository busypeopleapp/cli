package aliases_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/aliases"
)

func TestSplit(t *testing.T) {
	t.Parallel()
	for s, want := range map[string][]string{
		"tasks ls --assignee me":        {"tasks", "ls", "--assignee", "me"},
		`  chat send "hello world"  `:   {"chat", "send", "hello world"},
		`t new 'it''s' a\ b ""`:         {"t", "new", "its", "a b", ""},
		`say "a \"quoted\" word" 'x\y'`: {"say", `a "quoted" word`, `x\y`},
		"":                              nil,
	} {
		got, err := aliases.Split(s)
		require.NoError(t, err, s)
		assert.Equal(t, want, got, s)
	}
	for _, s := range []string{`"open`, `'open`, `end\`} {
		_, err := aliases.Split(s)
		require.ErrorIs(t, err, aliases.ErrUnclosedQuote, s)
	}
}

func TestExpand(t *testing.T) {
	t.Parallel()
	defined := map[string]string{"mine": "tasks ls --assignee me", "auth": "never used", "bad": `"open`}
	isCommand := func(name string) bool { return name == "auth" }
	for _, c := range []struct {
		args []string
		at   int
		want []string
	}{
		{[]string{"bp", "mine", "--json"}, 1, []string{"bp", "tasks", "ls", "--assignee", "me", "--json"}},
		{[]string{"bp", "auth", "ls"}, 1, []string{"bp", "auth", "ls"}},
		{[]string{"bp", "-n", "mine", "-q"}, 2, []string{"bp", "-n", "tasks", "ls", "--assignee", "me", "-q"}},
		{[]string{"bp"}, 1, []string{"bp"}},
		{[]string{"bp", "mine"}, 0, []string{"bp", "mine"}},
	} {
		got, err := aliases.Expand(c.args, c.at, defined, isCommand)
		require.NoError(t, err)
		assert.Equal(t, c.want, got)
	}
	_, err := aliases.Expand([]string{"bp", "bad"}, 1, defined, isCommand)
	require.ErrorIs(t, err, aliases.ErrUnclosedQuote)

	assert.True(t, aliases.ValidName("my-tasks_2"))
	for _, name := range []string{"", "-x", "a b", "é"} {
		assert.False(t, aliases.ValidName(name), name)
	}
}
