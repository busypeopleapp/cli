package agentskill

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Name is the name of the skill and of its folder.
const Name = "bp"

// MarkerFile is the file that marks a folder as the bp skill bp wrote: only
// those are updated and removed.
const MarkerFile = ".bp-skill.json"

// ErrNotOurs is a folder of the bp skill that bp didn't write: it is left
// alone, unless add --force.
var ErrNotOurs = errors.New("the folder was not written by bp")

// Marker is the content of MarkerFile: the version of bp that wrote the
// copy, and the agents it was written for (several agents share a folder).
type Marker struct {
	Version string   `json:"version"`
	Agents  []string `json:"agents"`
}

// For tells whether the copy was written for agent, and not only for
// another one that shares its folder. A marker without agents is for all.
func (m Marker) For(agent string) bool {
	return len(m.Agents) == 0 || slices.Contains(m.Agents, agent)
}

// Read returns the marker of folder: nil when there is no folder,
// ErrNotOurs when its marker is missing or broken.
func Read(folder string) (*Marker, error) {
	info, err := os.Stat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil //nolint:nilnil // No copy there, and nothing wrong.
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrNotOurs
	}
	data, err := os.ReadFile(filepath.Join(folder, MarkerFile))
	if err != nil {
		return nil, ErrNotOurs
	}
	var m Marker
	if err = json.Unmarshal(data, &m); err != nil || m.Version == "" {
		return nil, ErrNotOurs
	}
	return &m, nil
}

// Install writes files (path in the skill: content) into folder for
// agent, replacing a copy bp wrote and keeping the agents it was written
// for. A folder bp didn't write is ErrNotOurs, unless force replaces it.
func Install(folder string, files map[string]string, version, agent string, force bool) error {
	m, err := Read(folder)
	switch {
	case errors.Is(err, ErrNotOurs) && !force:
		return err
	case err != nil && !errors.Is(err, ErrNotOurs):
		return err
	}
	agents := []string{agent}
	if m != nil {
		agents = m.Agents
		if !slices.Contains(agents, agent) {
			agents = append(agents, agent)
		}
	}
	if err = os.RemoveAll(folder); err != nil {
		return err
	}
	for path, content := range files {
		file := filepath.Join(folder, filepath.FromSlash(path))
		if err = os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			return err
		}
		if err = os.WriteFile(file, []byte(content), 0o644); err != nil { //nolint:gosec // Same.
			return err
		}
	}
	data, err := json.MarshalIndent(Marker{Version: version, Agents: agents}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, MarkerFile), append(data, '\n'), 0o644) //nolint:gosec // Same.
}

// Remove removes agent from the copy in folder, and the folder when no
// agent is left. It tells whether there was a copy for agent; a folder bp
// didn't write is ErrNotOurs.
func Remove(folder, agent string) (bool, error) {
	m, err := Read(folder)
	if err != nil || m == nil {
		return false, err
	}
	if !slices.Contains(m.Agents, agent) {
		return false, nil
	}
	m.Agents = slices.DeleteFunc(m.Agents, func(a string) bool { return a == agent })
	if len(m.Agents) > 0 {
		data, errMarshal := json.MarshalIndent(m, "", "  ")
		if errMarshal != nil {
			return false, errMarshal
		}
		return true, os.WriteFile(filepath.Join(folder, MarkerFile), append(data, '\n'), 0o644) //nolint:gosec // Same.
	}
	if err = os.RemoveAll(folder); err != nil {
		return false, fmt.Errorf("removing %s: %w", folder, err)
	}
	return true, nil
}

// Copy is a folder of the bp skill for an agent, and what is in it.
type Copy struct {
	Agent  Agent
	Global bool
	Folder string
	// Marker is nil when there is no copy, or one bp didn't write (Err).
	Marker *Marker
	Err    error
}

// Installed tells whether the folder holds the skill, bp's or not.
func (c Copy) Installed() bool {
	return c.Marker != nil || c.Err != nil
}

// Copies returns the folders of the bp skill for every agent, global ones
// (under home) then those of dir, and what they hold.
func Copies(home, dir string) []Copy {
	agents := Agents()
	copies := make([]Copy, 0, 2*len(agents))
	for _, global := range []bool{true, false} {
		for _, a := range agents {
			folder := a.Folder(home, dir, global)
			m, err := Read(folder)
			copies = append(copies, Copy{Agent: a, Global: global, Folder: folder, Marker: m, Err: err})
		}
	}
	return copies
}
