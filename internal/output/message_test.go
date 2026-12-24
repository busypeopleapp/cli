package output_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/output"
)

func TestMessage(t *testing.T) {
	t.Parallel()
	raw := item{Name: "bp", Count: 1}
	tests := []struct {
		name   string
		opts   output.Options
		raw    any
		out    string
		errOut string
	}{
		{name: "plain", opts: output.Options{}, raw: raw, errOut: "Signed in\n"},
		{name: "quiet", opts: output.Options{Quiet: true}, raw: raw},
		{name: "json", opts: output.Options{JSONL: true}, raw: raw, out: "{\"name\":\"bp\",\"count\":1}\n"},
		{name: "json without value", opts: output.Options{JSON: true}},
		{name: "interactive", opts: output.Options{Terminal: true}, raw: raw, errOut: "✓ Signed in\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out, errOut bytes.Buffer
			tt.opts.Stderr = &errOut
			p, err := output.New(&out, tt.opts)
			require.NoError(t, err)
			require.NoError(t, p.Message(tt.raw, "Signed in"))
			assert.Equal(t, tt.out, out.String())
			assert.Equal(t, tt.errOut, errOut.String())
		})
	}
}

func TestProgress(t *testing.T) {
	t.Parallel()
	var errOut bytes.Buffer
	p, err := output.New(&bytes.Buffer{}, output.Options{Terminal: true, ErrTerminal: true, Stderr: &errOut})
	require.NoError(t, err)
	pr := p.Progress("Uploading", 200)
	_, err = strings.NewReader(strings.Repeat("x", 100)).WriteTo(pr)
	require.NoError(t, err)
	pr.Done()
	pr.Done()
	got := errOut.String()
	assert.Contains(t, got, "Uploading")
	assert.Contains(t, got, "50%")
	assert.True(t, strings.HasSuffix(got, "\r\x1b[2K"), "the line is cleared at the end")

	for _, opts := range []output.Options{{Terminal: true}, {ErrTerminal: true}} {
		errOut.Reset()
		opts.Stderr = &errOut
		p, err = output.New(&bytes.Buffer{}, opts)
		require.NoError(t, err)
		pr = p.Progress("Uploading", 0)
		pr.Add(5)
		pr.Done()
		assert.Empty(t, errOut.String())
	}
}
