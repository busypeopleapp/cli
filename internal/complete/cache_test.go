package complete_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/complete"
)

func TestCache(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	cache := &complete.Cache{Dir: t.TempDir(), Now: func() time.Time { return now }}
	calls := 0
	values := []complete.Value{{Value: "#1", Description: "First"}}
	var fetchErr error
	fetch := func(context.Context) ([]complete.Value, error) {
		calls++
		return values, fetchErr
	}
	load := func(workspace string) []complete.Value {
		t.Helper()
		got, err := cache.Load(t.Context(), workspace, "tasks", fetch)
		require.NoError(t, err)
		return got
	}

	assert.Equal(t, values, load("team.example.com"))
	assert.Equal(t, values, load("team.example.com"))
	assert.Equal(t, 1, calls, "fresh values come from the cache")

	load("other.example.com")
	assert.Equal(t, 2, calls, "each workspace has its own values")

	now = now.Add(complete.DefaultTTL)
	values = []complete.Value{{Value: "#2"}}
	assert.Equal(t, values, load("team.example.com"))
	assert.Equal(t, 3, calls, "stale values are fetched again")

	now = now.Add(time.Hour)
	fetchErr = errors.New("offline")
	assert.Equal(t, values, load("team.example.com"), "stale values when the fetch fails")

	_, err := cache.Load(t.Context(), "team.example.com", "projects", fetch)
	require.Error(t, err, "no values at all")

	require.NoError(t, cache.Clear("team.example.com"))
	_, err = cache.Load(t.Context(), "team.example.com", "tasks", fetch)
	require.Error(t, err)
}

func TestCacheFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cache := &complete.Cache{Dir: dir}
	_, err := cache.Load(
		t.Context(),
		"team.example.com",
		"tasks/../x",
		func(context.Context) ([]complete.Value, error) {
			return []complete.Value{{Value: "#1"}}, nil
		},
	)
	require.NoError(t, err)
	var files []string
	require.NoError(t, filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return err
	}))
	require.Len(t, files, 1)
	if os.PathSeparator == '/' {
		info, statErr := os.Stat(files[0])
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestNoCache(t *testing.T) {
	t.Parallel()
	var cache *complete.Cache
	calls := 0
	f := complete.Cached(
		cache,
		func() string { return "" },
		"tasks",
		func(context.Context, *cli.Command) ([]complete.Value, error) {
			calls++
			return nil, nil
		},
	)
	_, err := f(t.Context(), nil)
	require.NoError(t, err)
	_, err = f(t.Context(), nil)
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
}
