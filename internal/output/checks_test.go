package output_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/output"
)

var checkColumns = [4]string{"CHECK", "STATUS", "DETAIL", "HINT"}

func checkGroups() []output.CheckGroup {
	return []output.CheckGroup{
		{Title: "Config", Checks: []output.Check{
			{ID: "config.folder", Status: output.CheckOK, Label: "Folder", Detail: "/home/me/.config/busypeople"},
			{ID: "config.file", Status: output.CheckError, Label: "config.toml", Detail: "broken", Hint: "fix it"},
		}},
		{Title: "Terminal", Checks: []output.Check{
			{ID: "terminal.size", Status: output.CheckSkipped, Label: "Size", Detail: "not a terminal"},
			{ID: "terminal.images", Status: output.CheckWarning, Label: "Images", Detail: "half-blocks"},
		}},
	}
}

func TestChecks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		opts output.Options
		want string
	}{
		{
			name: "interactive", opts: output.Options{Terminal: true, NoColor: true},
			want: "Config\n" +
				"  ✓ Folder       /home/me/.config/busypeople\n" +
				"  ✗ config.toml  broken\n" +
				"                 fix it\n" +
				"\nTerminal\n" +
				"  – Size         not a terminal\n" +
				"  ! Images       half-blocks\n",
		},
		{
			name: "plain", opts: output.Options{},
			want: "CHECK\tSTATUS\tDETAIL\tHINT\n" +
				"config.folder\tok\t/home/me/.config/busypeople\t\n" +
				"config.file\terror\tbroken\tfix it\n" +
				"terminal.size\tskipped\tnot a terminal\t\n" +
				"terminal.images\twarning\thalf-blocks\t\n",
		},
		{
			name: "quiet", opts: output.Options{Terminal: true, Quiet: true},
			want: "config.folder\nconfig.file\nterminal.size\nterminal.images\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			p, err := output.New(&out, tc.opts)
			require.NoError(t, err)
			require.NoError(t, p.Checks(t.Context(), checkColumns, checkGroups()))
			assert.Equal(t, tc.want, out.String())
		})
	}
}

func TestChecksJSON(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	p, err := output.New(&out, output.Options{JSON: true})
	require.NoError(t, err)
	require.NoError(t, p.Checks(t.Context(), checkColumns, checkGroups()))
	var got []map[string]string
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	require.Len(t, got, 4)
	assert.Equal(
		t,
		map[string]string{"id": "config.file", "status": "error", "detail": "broken", "hint": "fix it"},
		got[1],
	)
	assert.NotContains(t, got[0], "hint")
}
