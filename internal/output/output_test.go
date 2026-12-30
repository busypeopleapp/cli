package output_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/output"
)

type item struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

func TestResolveMode(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string {
		return func(name string) string { return vars[name] }
	}
	tests := []struct {
		name string
		opts output.Options
		want output.Mode
	}{
		{name: "terminal", opts: output.Options{Terminal: true}, want: output.Interactive},
		{name: "no terminal", opts: output.Options{}, want: output.Plain},
		{name: "flag", opts: output.Options{Terminal: true, NonInteractive: true}, want: output.Plain},
		{
			name: "CI",
			opts: output.Options{Terminal: true, Getenv: env(map[string]string{"CI": "true"})},
			want: output.Plain,
		},
		{
			name: "CI false",
			opts: output.Options{Terminal: true, Getenv: env(map[string]string{"CI": "false"})},
			want: output.Interactive,
		},
		{name: "json", opts: output.Options{Terminal: true, JSON: true}, want: output.JSON},
		{name: "jq", opts: output.Options{JQ: "."}, want: output.JSON},
		{name: "jsonl", opts: output.Options{JSONL: true, JQ: "."}, want: output.JSONL},
		{name: "preference plain", opts: output.Options{Terminal: true, Preference: "plain"}, want: output.Plain},
		{name: "preference json", opts: output.Options{Preference: "json"}, want: output.JSON},
		{name: "preference jsonl", opts: output.Options{Preference: "jsonl"}, want: output.JSONL},
		{
			name: "flag over preference",
			opts: output.Options{Terminal: true, NonInteractive: true, Preference: "json"},
			want: output.Plain,
		},
		{name: "preference interactive", opts: output.Options{Preference: "interactive"}, want: output.Plain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, output.ResolveMode(tt.opts))
		})
	}
}

func TestObject(t *testing.T) {
	t.Parallel()
	raw := item{Name: "bp", Count: 2}
	fields := []output.Field{{Label: "Name", Value: "bp"}, {Label: "Count", Value: "2"}}
	tests := []struct {
		name string
		opts output.Options
		want string
	}{
		{name: "plain", opts: output.Options{}, want: "Name: bp\nCount: 2\n"},
		{name: "quiet", opts: output.Options{Quiet: true}, want: "bp\n2\n"},
		{name: "json", opts: output.Options{JSON: true}, want: "{\n  \"name\": \"bp\",\n  \"count\": 2\n}\n"},
		{name: "jsonl", opts: output.Options{JSONL: true}, want: "{\"name\":\"bp\",\"count\":2}\n"},
		{name: "jq", opts: output.Options{JQ: ".name"}, want: "\"bp\"\n"},
		{name: "interactive", opts: output.Options{Terminal: true, NoColor: true}, want: "Name   bp\nCount  2\n"},
		{name: "interactive quiet", opts: output.Options{Terminal: true, Quiet: true}, want: "bp\n2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			p, err := output.New(&out, tt.opts)
			require.NoError(t, err)
			require.NoError(t, p.Object(raw, fields))
			assert.Equal(t, tt.want, out.String())
		})
	}
}

func TestInvalidOptions(t *testing.T) {
	t.Parallel()
	_, err := output.New(&bytes.Buffer{}, output.Options{JQ: ".["})
	require.Error(t, err)
	_, err = output.New(&bytes.Buffer{}, output.Options{Preference: "yaml"})
	require.ErrorIs(t, err, output.ErrInvalidPreference)
}

func TestTitled(t *testing.T) {
	t.Parallel()
	fields := []output.Field{{Label: "State", Value: "done"}, {}, {Label: "Description", Value: "One\nTwo"}}
	for _, tt := range []struct {
		name string
		opts output.Options
		want string
	}{
		{name: "plain", want: "Title: Call\nState: done\nDescription: One\nTwo\n"},
		{name: "quiet", opts: output.Options{Terminal: true, Quiet: true}, want: "Call\ndone\nOne\nTwo\n"},
		{name: "jsonl", opts: output.Options{JSONL: true}, want: "{\"id\":1}\n"},
		{
			name: "interactive", opts: output.Options{Terminal: true, NoColor: true},
			want: "Call\n\nState        done\n\nDescription  One\n             Two\n",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			p, err := output.New(&out, tt.opts)
			require.NoError(t, err)
			require.NoError(t, p.Titled(map[string]int{"id": 1}, output.Field{Label: "Title", Value: "Call"}, fields))
			assert.Equal(t, tt.want, out.String())
		})
	}
}
