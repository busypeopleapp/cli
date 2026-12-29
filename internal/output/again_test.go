package output_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

// What a printer inside a view shows is opened, however short.
func TestInside(t *testing.T) {
	t.Parallel()
	var read int
	printer := func(out *bytes.Buffer, keys ...string) *output.Printer {
		p, err := output.New(out, output.Options{
			Terminal: true, Locale: testhelpers.Locale(t, i18n.SourceLocale), Stdin: testhelpers.Keys(keys...),
			Size: func() (int, int, bool) { return 80, 24, true }, Pager: "cat",
			Reader: func(context.Context, output.Reading) error { read++; return nil },
		})
		require.NoError(t, err)
		p.Rewrite(func(context.Context, string) string { return "Rewritten" })
		return p
	}
	fields := []output.Field{{Label: "Name", Value: "Launch"}}
	const alternate = "\x1b[?1049h"

	var out, said bytes.Buffer
	p := printer(&out).Again()
	assert.False(t, p.IsInside())
	require.NoError(t, p.Object(nil, fields))
	require.NoError(t, p.Markdown(t.Context(), nil, "Short"))
	assert.Contains(t, out.String(), "Launch")
	assert.Contains(t, out.String(), "Short", "not rewritten as the first command asked")
	assert.NotContains(t, out.String(), alternate)
	assert.Zero(t, read)

	out.Reset()
	p = printer(&out, "q").Inside(&said)
	assert.True(t, p.IsInside())
	require.NoError(t, p.Object(nil, fields))
	assert.Contains(t, out.String(), "Launch")
	assert.Contains(t, out.String(), alternate, "it waits in the pager")
	require.NoError(t, p.Markdown(t.Context(), nil, "Short"))
	require.NoError(t, p.EditableMarkdown(t.Context(), nil, "a\n\n![x](p:1)\n", []string{"p:"}, nil, nil))
	assert.Equal(t, 2, read)
	require.NoError(t, p.Message(nil, "Saved"))
	assert.Contains(t, said.String(), "Saved")
}
