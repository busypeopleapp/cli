package doctor

import (
	"os"
	"strings"

	"busypeople.tech/cli/internal/agentskill"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/version"
)

// skill checks the copies of the bp skill bp wrote, global ones and those
// of the current directory: a copy of another version is a warning.
func (d *doctor) skill() output.Check {
	c := output.Check{ID: "tools.skill", Label: d.loc.Get("Agent skill"), Status: output.CheckOK}
	dir, err := os.Getwd()
	if err != nil {
		dir = ""
	}
	var current int
	var outdated []string
	seen := map[string]bool{}
	for _, cp := range agentskill.Copies(agentskill.Home(d.st.Getenv), dir) {
		if cp.Marker == nil || seen[cp.Folder] || (!cp.Global && dir == "") {
			continue
		}
		seen[cp.Folder] = true
		if cp.Marker.Version == version.Full() {
			current++
		} else {
			outdated = append(outdated, cp.Folder)
		}
	}
	switch {
	case len(outdated) > 0:
		c.Status = output.CheckWarning
		c.Detail = d.loc.Get("written by another version of bp: %s", strings.Join(outdated, ", "))
		c.Hint = d.loc.Get("run bp skill update --all")
	case current == 0:
		c.Status = output.CheckSkipped
		c.Detail = d.loc.Get("not installed")
		c.Hint = d.loc.Get("bp skill add installs it for your coding agents")
	default:
		c.Detail = d.loc.GetN("%d copy, up to date", "%d copies, up to date", current, current)
	}
	return c
}
