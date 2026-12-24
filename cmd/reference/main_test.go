package main_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands"
)

// TestUpToDate compares the committed reference with the commands.
func TestUpToDate(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", "..", "docs", "reference")
	pages, err := app.ReferencePages(commands.All()...)
	require.NoError(t, err)
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, files, len(pages), "run make reference")
	for _, p := range pages {
		text, errRead := os.ReadFile(filepath.Join(dir, p.Name))
		require.NoError(t, errRead, "run make reference")
		assert.Equal(t, p.Text, string(text), "%s is out of date: run make reference", p.Name)
	}
}
