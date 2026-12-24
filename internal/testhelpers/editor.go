package testhelpers

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Editor writes a stand-in for the user's editor and returns its path, to
// give as the editor command line: it appends line to the file it opens
// and quits, as a user who types line, saves and quits would.
func Editor(t *testing.T, line string) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, "editor.cmd")
		// The line is in a file of its own: echo would interpret it, and end
		// it with \r\n.
		require.NoError(t, os.WriteFile(filepath.Join(dir, "line.txt"), []byte(line+"\n"), 0o600))
		require.NoError(t, os.WriteFile(path, []byte("@type \"%~dp0line.txt\" >> %1\r\n"), 0o600))
		return path
	}
	path := filepath.Join(dir, "editor")
	script := "#!/bin/sh\nprintf '%s\\n' '" + strings.ReplaceAll(line, "'", `'\''`) + "' >> \"$1\"\n"
	require.NoError(t, os.WriteFile(path, []byte(script), 0o700)) //nolint:gosec // A script runs only when executable.
	return path
}
