package output_test

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

func printList(t *testing.T, opts output.Options, items []item) (string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	opts.Stderr = &errOut
	p, err := output.New(&out, opts)
	require.NoError(t, err)
	w := p.List("NAME", "COUNT").Empty("Nothing here.")
	for _, it := range items {
		require.NoError(t, w.Add(it, it.Name, itoa(it.Count)))
	}
	require.NoError(t, w.Close(t.Context()))
	return out.String(), errOut.String()
}

func itoa(i int) string {
	return string(rune('0' + i))
}

func TestList(t *testing.T) {
	t.Parallel()
	items := []item{{Name: "bp", Count: 2}, {Name: "two\twords", Count: 3}}
	tests := []struct {
		name string
		opts output.Options
		want string
	}{
		{name: "plain", opts: output.Options{}, want: "NAME\tCOUNT\nbp\t2\ntwo words\t3\n"},
		{name: "quiet", opts: output.Options{Quiet: true}, want: "bp\ntwo words\n"},
		{
			name: "json",
			opts: output.Options{JSON: true},
			want: "[\n  {\n    \"name\": \"bp\",\n    \"count\": 2\n  },\n  {\n    \"name\": \"two\\twords\",\n    \"count\": 3\n  }\n]\n",
		},
		{name: "jq", opts: output.Options{JQ: "map(.count) | add"}, want: "5\n"},
		{
			name: "jsonl", opts: output.Options{JSONL: true},
			want: "{\"name\":\"bp\",\"count\":2}\n{\"name\":\"two\\twords\",\"count\":3}\n",
		},
		{name: "jsonl jq", opts: output.Options{JSONL: true, JQ: ".name"}, want: "\"bp\"\n\"two\\twords\"\n"},
		{
			name: "interactive", opts: output.Options{Terminal: true},
			want: "NAME       COUNT\nbp         2\ntwo words  3\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out, _ := printList(t, tt.opts, items)
			assert.Equal(t, tt.want, out)
		})
	}
}

func TestEmptyList(t *testing.T) {
	t.Parallel()
	out, errOut := printList(t, output.Options{JSON: true}, nil)
	assert.Equal(t, "[]\n", out)
	assert.Empty(t, errOut)

	out, errOut = printList(t, output.Options{}, nil)
	assert.Empty(t, out)
	assert.Empty(t, errOut)

	out, errOut = printList(t, output.Options{Terminal: true}, nil)
	assert.Empty(t, out)
	assert.Equal(t, "Nothing here.\n", errOut)
}

func TestListCells(t *testing.T) {
	t.Parallel()
	p, err := output.New(&bytes.Buffer{}, output.Options{})
	require.NoError(t, err)
	require.ErrorIs(t, p.List("A", "B").Add(nil, "only one"), output.ErrCells)
}

func TestListWidth(t *testing.T) {
	t.Parallel()
	out, _ := printList(t, output.Options{
		Terminal: true,
		Size:     func() (int, int, bool) { return 12, 24, true },
	}, []item{{Name: "a rather long name that does not fit", Count: 1}})
	for line := range bytes.Lines([]byte(out)) {
		assert.LessOrEqual(t, len([]rune(string(bytes.TrimRight(line, "\n")))), 12, string(line))
	}
}

// A live list prints each item at once in the interactive mode, its columns
// widening.
func TestListLive(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	p, err := output.New(&out, output.Options{Terminal: true})
	require.NoError(t, err)
	w := p.List("NAME", "COUNT").Live()
	require.NoError(t, w.Add(nil, "bp", "2"))
	assert.Equal(t, "NAME  COUNT\nbp    2\n", out.String())
	out.Reset()
	require.NoError(t, w.Add(nil, "two\twords", "3"))
	require.NoError(t, w.Add(nil, "bp", "4"))
	assert.Equal(t, "two words  3\nbp         4\n", out.String())
}

// Enter opens the item selected, in a list taller than the terminal.
func TestListOpen(t *testing.T) {
	t.Parallel()
	keys, typed := io.Pipe()
	t.Cleanup(func() { _ = typed.Close() })
	var out bytes.Buffer
	p, err := output.New(&out, output.Options{
		Terminal: true, Stdin: keys, Locale: testhelpers.Locale(t, i18n.SourceLocale),
		Size: func() (int, int, bool) { return 40, 4, true },
	})
	require.NoError(t, err)
	opened := -1
	w := p.List("NAME").Open(func(_ tui.Env, item int) tea.Cmd {
		opened = item
		return tea.Quit
	})
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		require.NoError(t, w.Add(nil, name))
	}
	go func() { _, _ = io.WriteString(typed, "\x1b[B\x1b[B\r") }()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	require.NoError(t, w.Close(ctx))
	assert.Equal(t, 2, opened)
}
