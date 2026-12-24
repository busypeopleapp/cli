// Package session keeps bp's sessions: the workspaces signed in to
// (workspaces.toml), their tokens (the OS keychain, or tokens/), the
// sign-in through the browser, and the API client of a workspace.
package session

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"busypeople.tech/cli/internal/config"
)

// Errors of Workspaces.Find.
var (
	// ErrUnknownWorkspace is a reference that matches no workspace.
	ErrUnknownWorkspace = errors.New("unknown workspace")
	// ErrAmbiguousWorkspace is a slug signed in to on several instances.
	ErrAmbiguousWorkspace = errors.New("ambiguous workspace")
)

// Workspace is a workspace signed in to, or an instance's admin host
// (Admin). Its Host is its key: in workspaces.toml, the keychain and
// tokens/.
type Workspace struct {
	// Host is the web app's host: team.example.com, admin.example.com.
	Host string `json:"host" toml:"host"`
	// URL is the web app's origin: https://team.example.com.
	URL string `json:"url" toml:"url"`
	// APIURL is the server's API: https://api.example.com.
	APIURL string `json:"api_url" toml:"api_url"`
	// AppDomain is the domain whose subdomains are the workspaces.
	AppDomain string `json:"app_domain" toml:"app_domain"`
	// ID, Slug and Name are the workspace's; empty on the admin host.
	ID   string `json:"id,omitempty"   toml:"id,omitempty"`
	Slug string `json:"slug,omitempty" toml:"slug,omitempty"`
	Name string `json:"name,omitempty" toml:"name,omitempty"`
	// Admin is a session on the admin host, outside any workspace.
	Admin bool `json:"admin" toml:"admin,omitempty"`
	// UserID and Email are the user signed in.
	UserID string `json:"user_id" toml:"user_id"`
	Email  string `json:"email"   toml:"email"`
	// InstanceAdmin tells whether the user administers the instance.
	InstanceAdmin bool `json:"instance_admin" toml:"instance_admin,omitempty"`
	// Alias is the user's short name for it (--alias).
	Alias string `json:"alias,omitempty" toml:"alias,omitempty"`
	// Expires is when the session ends, unless refreshed.
	Expires time.Time `json:"expires" toml:"expires"`
	// Refreshed is when the session was opened or last refreshed.
	Refreshed time.Time `json:"refreshed" toml:"refreshed"`
}

// Workspaces is workspaces.toml: every workspace signed in to, and the
// current one.
type Workspaces struct {
	// Current is the Host of the current workspace.
	Current string `toml:"current,omitempty"`
	// List holds the workspaces, in the order they were signed in to.
	List []Workspace `toml:"workspace"`
}

// LoadWorkspaces reads dir/workspaces.toml. A missing file is an empty
// Workspaces.
func LoadWorkspaces(dir string) (*Workspaces, error) {
	w := &Workspaces{}
	path := filepath.Join(dir, config.WorkspacesFileName)
	_, err := toml.DecodeFile(path, w)
	if errors.Is(err, fs.ErrNotExist) {
		return w, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	return w, nil
}

// Save writes w to dir/workspaces.toml, creating dir (0700) when needed;
// the file is replaced atomically and readable by its owner only (0600):
// the tokens are kept apart (Tokens), but it says who the user is and
// where.
func (w *Workspaces) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, config.WorkspacesFileName+".*")
	if err != nil {
		return fmt.Errorf("failed to write the workspaces: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err = toml.NewEncoder(tmp).Encode(w); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to encode the workspaces: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("failed to write the workspaces: %w", err)
	}
	if err = os.Rename(tmp.Name(), filepath.Join(dir, config.WorkspacesFileName)); err != nil {
		return fmt.Errorf("failed to write the workspaces: %w", err)
	}
	return nil
}

// Find returns the workspace ref names: its alias, host, URL, id or slug.
// An empty ref is the current workspace. A slug signed in to on several
// instances is ErrAmbiguousWorkspace; no match is ErrUnknownWorkspace.
func (w *Workspaces) Find(ref string) (*Workspace, error) {
	if ref == "" {
		ref = w.Current
		if ref == "" {
			return nil, ErrUnknownWorkspace
		}
	}
	host := strings.ToLower(ref)
	if addr, err := ParseAddress(ref); err == nil {
		host = addr.Host
	}
	for _, match := range []func(ws *Workspace) bool{
		func(ws *Workspace) bool { return ws.Alias != "" && ws.Alias == ref },
		func(ws *Workspace) bool { return ws.Host == host },
		func(ws *Workspace) bool { return ws.ID != "" && strings.EqualFold(ws.ID, ref) },
	} {
		for i := range w.List {
			if match(&w.List[i]) {
				return &w.List[i], nil
			}
		}
	}
	var found *Workspace
	for i := range w.List {
		if w.List[i].Slug != "" && strings.EqualFold(w.List[i].Slug, ref) {
			if found != nil {
				return nil, ErrAmbiguousWorkspace
			}
			found = &w.List[i]
		}
	}
	if found == nil {
		return nil, ErrUnknownWorkspace
	}
	return found, nil
}

// Put adds ws, or replaces the workspace of the same host, whose alias is
// kept when ws has none.
func (w *Workspaces) Put(ws Workspace) {
	for i := range w.List {
		if w.List[i].Host == ws.Host {
			if ws.Alias == "" {
				ws.Alias = w.List[i].Alias
			}
			w.List[i] = ws
			return
		}
	}
	w.List = append(w.List, ws)
}

// Remove forgets the workspace of host. When it was the current one, the
// first workspace left becomes current, or none.
func (w *Workspaces) Remove(host string) {
	w.List = slices.DeleteFunc(w.List, func(ws Workspace) bool { return ws.Host == host })
	if w.Current == host {
		w.Current = ""
		for _, ws := range w.List {
			if !ws.Admin {
				w.Current = ws.Host
				break
			}
		}
	}
}
