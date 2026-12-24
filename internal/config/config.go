// Package config finds bp's config folder and reads and writes its
// preferences (config.toml).
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

// FolderName is the name of the config folder, in the OS config folder.
const FolderName = "busypeople"

// FileName is the name of the preferences file, in the config folder.
const FileName = "config.toml"

// WorkspacesFileName is the name of the workspaces registry.
const WorkspacesFileName = "workspaces.toml"

// TokensDirName is the folder of the session tokens, when the OS has no
// keychain.
const TokensDirName = "tokens"

// E2EEDirName is the folder of the end-to-end encryption secrets.
const E2EEDirName = "e2ee"

// Config holds the preferences of config.toml. A zero field means the
// default.
type Config struct {
	// Editor opens rich text and JSON bodies; $VISUAL, $EDITOR otherwise.
	Editor string `toml:"editor,omitempty"`
	// Pager pages long outputs, Markdown included in place of glow's
	// reader; $PAGER otherwise, for the outputs that are not Markdown.
	Pager string `toml:"pager,omitempty"`
	// Output is the default output: interactive, plain, json or jsonl.
	Output string `toml:"output,omitempty"`
	// Theme forces the light or dark theme; detected otherwise.
	Theme string `toml:"theme,omitempty"`
	// Images forces an image protocol (kitty, iterm, sixel, blocks) when
	// the detection is wrong.
	Images string `toml:"images,omitempty"`
	// DefaultProject is the project (its slug) of the commands that take
	// --project, when it is not given.
	DefaultProject string `toml:"default-project,omitempty"`
	// DeviceName names this machine in the user's sessions; its host name
	// otherwise, and "none" sends none.
	DeviceName string `toml:"device-name,omitempty"`
	// Aliases are the user's shortcuts: name to expansion.
	Aliases map[string]string `toml:"aliases,omitempty"`
}

// Dir returns the config folder: flag (--config-dir), then BP_CONFIG_DIR,
// then %AppData%\busypeople on Windows, $XDG_CONFIG_HOME/busypeople, and
// ~/.config/busypeople (on macOS too, like most command line tools).
func Dir(flag string, getenv func(string) string) (string, error) {
	if flag != "" {
		return filepath.Abs(flag)
	}
	if dir := getenv("BP_CONFIG_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	if runtime.GOOS == "windows" {
		if appData := getenv("AppData"); appData != "" {
			return filepath.Join(appData, FolderName), nil
		}
	}
	if xdg := getenv("XDG_CONFIG_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, FolderName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to find the home folder: %w", err)
	}
	return filepath.Join(home, ".config", FolderName), nil
}

// CacheDir returns the cache folder (completion values): BP_CACHE_DIR,
// then %LocalAppData%\busypeople\cache on Windows,
// $XDG_CACHE_HOME/busypeople, and ~/.cache/busypeople (on macOS too).
func CacheDir(getenv func(string) string) (string, error) {
	if dir := getenv("BP_CACHE_DIR"); dir != "" {
		return filepath.Abs(dir)
	}
	if runtime.GOOS == "windows" {
		if local := getenv("LocalAppData"); local != "" {
			return filepath.Join(local, FolderName, "cache"), nil
		}
	}
	if xdg := getenv("XDG_CACHE_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, FolderName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to find the home folder: %w", err)
	}
	return filepath.Join(home, ".cache", FolderName), nil
}

// Load reads dir/config.toml. A missing file is an empty Config. A value
// a key doesn't take is ErrInvalidValue.
func Load(dir string) (*Config, error) {
	cfg := &Config{}
	path := filepath.Join(dir, FileName)
	_, err := toml.DecodeFile(path, cfg)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	for _, k := range Keys() {
		if value := k.Get(cfg); k.Set(cfg, value) != nil {
			return nil, fmt.Errorf(
				"%w in %s: %s is %q, it takes %s",
				ErrInvalidValue,
				path,
				k.Name,
				value,
				strings.Join(k.Values, ", "),
			)
		}
	}
	return cfg, nil
}

// Save writes cfg to dir/config.toml, creating dir (0700) when needed. The
// file is replaced atomically and readable by its owner only.
func Save(dir string, cfg *Config) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, FileName+".*")
	if err != nil {
		return fmt.Errorf("failed to write the config: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err = toml.NewEncoder(tmp).Encode(cfg); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to encode the config: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("failed to write the config: %w", err)
	}
	if err = os.Rename(tmp.Name(), filepath.Join(dir, FileName)); err != nil {
		return fmt.Errorf("failed to write the config: %w", err)
	}
	return nil
}
