package download_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"busypeople.tech/cli/internal/download"
)

func TestSafeName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"report.pdf":      "report.pdf",
		"../team.zip":     "_._team.zip",
		`C:\evil.exe`:     "C__evil.exe",
		".bashrc":         "_bashrc",
		"-rf":             "_rf",
		"..":              "file",
		"":                "file",
		"a\nb":            "a_b",
		"bad\xffname.txt": "bad_name.txt",
	} {
		assert.Equal(t, want, download.SafeName(name), "%q", name)
	}
	long := download.SafeName(strings.Repeat("a", 300) + ".zip")
	assert.Len(t, long, 255)
	assert.True(t, strings.HasSuffix(long, ".zip"))
}

func TestDestination(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	assert.Equal(t, "a.zip", download.Destination("", "a.zip"))
	assert.Equal(t, filepath.Join(dir, "a.zip"), download.Destination(dir, "a.zip"))
	assert.Equal(t, filepath.Join(dir, "b.zip"), download.Destination(filepath.Join(dir, "b.zip"), "a.zip"))
	assert.True(t, download.IsDir(dir))
	assert.False(t, download.IsDir(filepath.Join(dir, "b.zip")))
}
