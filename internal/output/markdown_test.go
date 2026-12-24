package output_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

const page = "# Title\n\nSome **bold** text."

func TestMarkdown(t *testing.T) {
	t.Parallel()
	raw := map[string]string{"markdown": page}
	tests := []struct {
		name  string
		opts  output.Options
		check func(t *testing.T, out string)
	}{
		{name: "plain", opts: output.Options{}, check: func(t *testing.T, out string) {
			t.Helper()
			assert.Equal(t, page+"\n", out)
		}},
		{name: "json", opts: output.Options{JQ: ".markdown"}, check: func(t *testing.T, out string) {
			t.Helper()
			assert.Equal(t, "\"# Title\\n\\nSome **bold** text.\"\n", out)
		}},
		{name: "interactive", opts: output.Options{Terminal: true}, check: func(t *testing.T, out string) {
			t.Helper()
			assert.Contains(t, out, "Title")
			assert.Contains(t, out, "Some bold text.")
			assert.NotContains(t, out, "**")
			assert.NotContains(t, out, "\x1b[", "no colors where the output is no terminal")
		}},
		{
			name: "interactive colors",
			opts: output.Options{Terminal: true, Profile: colorprofile.TrueColor, Dark: func() bool { return false }},
			check: func(t *testing.T, out string) {
				t.Helper()
				assert.Contains(t, out, "\x1b[")
			},
		},
		{
			name: "taller than the terminal, without pager",
			opts: output.Options{Terminal: true, Pager: "cat", Size: func() (int, int, bool) { return 80, 2, true }},
			check: func(t *testing.T, out string) {
				t.Helper()
				assert.Contains(t, out, "Some bold text.")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			p, err := output.New(&out, tt.opts)
			require.NoError(t, err)
			require.NoError(t, p.Markdown(t.Context(), raw, page))
			tt.check(t, out.String())
		})
	}
}

func TestPager(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	p, err := output.New(&out, output.Options{
		Terminal: true,
		// tr stands in for a pager: it copies its input, upper-cased.
		Pager: "tr a-z A-Z",
		Size:  func() (int, int, bool) { return 80, 3, true },
	})
	require.NoError(t, err)
	require.NoError(t, p.Page(t.Context(), "one\ntwo\nthree\nfour\n"))
	assert.Equal(t, "ONE\nTWO\nTHREE\nFOUR\n", out.String())
}

func TestBuiltinPager(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	p, err := output.New(&out, output.Options{
		Terminal: true,
		Size:     func() (int, int, bool) { return 40, 3, true },
		Stdin:    strings.NewReader("q"),
		Locale:   testhelpers.Locale(t, "en_US"),
	})
	require.NoError(t, err)
	require.NoError(t, p.Page(t.Context(), "one\ntwo\nthree\nfour\nfive\n"))
	assert.Contains(t, out.String(), "q quit", "the pager's help line was drawn")
}

func TestListOpensTable(t *testing.T) {
	t.Parallel()
	items := make([]item, 10)
	for i := range items {
		items[i] = item{Name: "item", Count: i}
	}
	out, _ := printList(t, output.Options{
		Terminal: true,
		Size:     func() (int, int, bool) { return 60, 6, true },
		Stdin:    strings.NewReader("q"),
		Locale:   testhelpers.Locale(t, "en_US"),
	}, items)
	assert.Contains(t, out, "10 of 10", "the table view was drawn")
}
