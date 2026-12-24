package config

import (
	"errors"
	"slices"
)

// ErrInvalidValue is a value a key doesn't take.
var ErrInvalidValue = errors.New("invalid value")

// Key is a preference of config.toml that bp config sets: its name, the
// values it takes (any when Values is nil), and its field.
type Key struct {
	Name   string
	Values []string
	field  func(cfg *Config) *string
}

// Keys returns the preferences bp config sets, by name. The aliases are
// bp alias's.
func Keys() []Key {
	return []Key{
		{Name: "editor", field: func(c *Config) *string { return &c.Editor }},
		{Name: "pager", field: func(c *Config) *string { return &c.Pager }},
		{
			Name:   "output",
			Values: []string{"interactive", "plain", "json", "jsonl"},
			field:  func(c *Config) *string { return &c.Output },
		},
		{Name: "theme", Values: []string{"light", "dark"}, field: func(c *Config) *string { return &c.Theme }},
		{
			Name:   "images",
			Values: []string{"kitty", "iterm", "sixel", "blocks"},
			field:  func(c *Config) *string { return &c.Images },
		},
		{Name: "default-project", field: func(c *Config) *string { return &c.DefaultProject }},
		{Name: "device-name", field: func(c *Config) *string { return &c.DeviceName }},
	}
}

// FindKey returns the key of name.
func FindKey(name string) (Key, bool) {
	for _, k := range Keys() {
		if k.Name == name {
			return k, true
		}
	}
	return Key{}, false
}

// Get returns the key's value in cfg, empty for the default.
func (k Key) Get(cfg *Config) string {
	return *k.field(cfg)
}

// Set sets the key's value in cfg; empty is the default. A value outside
// Values is ErrInvalidValue.
func (k Key) Set(cfg *Config, value string) error {
	if value != "" && k.Values != nil && !slices.Contains(k.Values, value) {
		return ErrInvalidValue
	}
	*k.field(cfg) = value
	return nil
}
