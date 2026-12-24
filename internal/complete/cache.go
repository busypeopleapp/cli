package complete

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/urfave/cli/v3"
)

// DefaultTTL is how long cached values stay fresh.
const DefaultTTL = 60 * time.Second

// Cache keeps API values between completions, one folder per workspace
// under Dir. Values older than TTL are fetched again; when that fails, the
// old values are used.
type Cache struct {
	// Dir is the cache folder (config.CacheDir); empty means no cache.
	Dir string
	// TTL is how long values stay fresh; DefaultTTL when zero.
	TTL time.Duration
	// Now returns the time; time.Now when nil.
	Now func() time.Time
}

// Load returns the values of key in workspace: cached ones while fresh,
// else those fetch returns, which are cached. When fetch fails, stale
// values are returned, or the error when there are none.
func (c *Cache) Load(
	ctx context.Context,
	workspace, key string,
	fetch func(ctx context.Context) ([]Value, error),
) ([]Value, error) {
	if c == nil || c.Dir == "" {
		return fetch(ctx)
	}
	path := c.path(workspace, key)
	cached, found := readEntry(path)
	if found && c.now().Sub(cached.Time) < c.ttl() && !cached.Time.After(c.now()) {
		return cached.Values, nil
	}
	values, err := fetch(ctx)
	if err != nil {
		if found {
			return cached.Values, nil
		}
		return nil, err
	}
	// The cache is only a shortcut: failing to write it changes nothing.
	_ = writeEntry(path, entry{Time: c.now(), Workspace: workspace, Key: key, Values: values})
	return values, nil
}

// Clear removes the cached values of workspace (on sign-out).
func (c *Cache) Clear(workspace string) error {
	if c == nil || c.Dir == "" {
		return nil
	}
	if err := os.RemoveAll(filepath.Join(c.Dir, hash(workspace))); err != nil {
		return fmt.Errorf("failed to clear the completion cache: %w", err)
	}
	return nil
}

// Cached returns a Func loading key of the workspace workspace returns
// through c.
func Cached(c *Cache, workspace func() string, key string, fetch Func) Func {
	return func(ctx context.Context, cmd *cli.Command) ([]Value, error) {
		return c.Load(ctx, workspace(), key, func(ctx context.Context) ([]Value, error) {
			return fetch(ctx, cmd)
		})
	}
}

type entry struct {
	Time      time.Time `json:"time"`
	Workspace string    `json:"workspace"`
	Key       string    `json:"key"`
	Values    []Value   `json:"values"`
}

func (c *Cache) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Cache) ttl() time.Duration {
	if c.TTL > 0 {
		return c.TTL
	}
	return DefaultTTL
}

// path hashes the workspace and the key: both may hold characters a file
// name can't.
func (c *Cache) path(workspace, key string) string {
	return filepath.Join(c.Dir, hash(workspace), hash(key)+".json")
}

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

func readEntry(path string) (entry, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return entry{}, false
	}
	var e entry
	if json.Unmarshal(data, &e) != nil {
		return entry{}, false
	}
	return e, true
}

// writeEntry replaces path atomically, readable by its owner only.
func writeEntry(path string, e entry) error {
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("failed to encode the cache: %w", err)
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("failed to write the cache: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write the cache: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("failed to write the cache: %w", err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("failed to write the cache: %w", err)
	}
	return nil
}
