package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"busypeople.tech/cli/internal/licences"
)

// unclassifiedModules are the modules go-licenses save refuses, because it
// can't tell what a license of theirs, which we accept, requires: chroma's
// SVG formatter embeds the Liberation Mono font, under OFL-1.1. Their license
// files are copied by Save, and `make licenses` reads this list
// (-unclassified) to have go-licenses ignore them.
var unclassifiedModules = []string{"github.com/alecthomas/chroma/v2"}

// replacedModules are the modules go.mod replaces by a copy of ours, by path.
var replacedModules = map[string]Replaced{
	"charm.land/glow/v3": {
		Readme: "third_party/glow/README.md",
		Source: "https://github.com/busypeopleapp/cli/tree/main/third_party/glow",
	},
}

// Replaced is a module replaced by a modified copy.
type Replaced struct {
	// Readme is the README of the copy, from the root of the repository. The
	// first column of its first table, whose header is Change, names what was
	// changed.
	Readme string
	// Source is where to get the copy.
	Source string
}

// changeRow reads the first cell of a table's row.
var changeRow = regexp.MustCompile(`^\|\s*([^|]+?)\s*\|`)

// modification is what the README of the copy says was changed.
func (r Replaced) modification(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, r.Readme))
	if err != nil {
		return "", fmt.Errorf("failed to read what changed: %w", err)
	}
	var changes []string
	in := false
	for line := range strings.Lines(string(raw)) {
		cell := changeRow.FindStringSubmatch(line)
		switch {
		case cell == nil && in:
			return changed(changes), nil
		case cell == nil:
		case !in:
			in = cell[1] == "Change"
		case strings.Trim(cell[1], "-: ") != "":
			changes = append(changes, strings.ReplaceAll(cell[1], "`", ""))
		}
	}
	if len(changes) == 0 {
		return "", fmt.Errorf("%s has no table of the changes, whose first column is Change", r.Readme)
	}
	return changed(changes), nil
}

// secLists is the folder of the list of common passwords, embedded by internal/e2ee.
const secLists = "internal/e2ee/commonpasswords"

// Assets lists the third-party files embedded in bp that are no Go module.
// Nothing detects one missing here.
func Assets(root string) ([]licences.Licence, error) {
	version, errVersion := os.ReadFile(filepath.Join(root, secLists, "VERSION"))
	text, errText := os.ReadFile(filepath.Join(root, secLists, "LICENSE"))
	if err := errors.Join(errVersion, errText); err != nil {
		return nil, fmt.Errorf("SecLists: %w", err)
	}
	commit := strings.TrimSpace(string(version))
	return []licences.Licence{{
		Name:    "SecLists",
		Version: commit,
		Licence: "MIT",
		Source:  "https://github.com/danielmiessler/SecLists/tree/" + commit,
		Modification: "Only the passwords of 8 characters and more among the 10,000 most common are included, " +
			"sorted, in lowercase.",
		Text: clean(string(text)),
	}}, nil
}

// Save copies the license files that go-licenses save leaves out to dir, laid
// out as it does: those of the unclassified modules, and of the assets.
func Save(ctx context.Context, root, dir string) error {
	for _, path := range unclassifiedModules {
		raw, err := goCommand(ctx, root, nil, "list", "-m", "-f", "{{.Dir}}", path)
		if err != nil {
			return err
		}
		if err = copyLicences(strings.TrimSpace(string(raw)), filepath.Join(dir, path)); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	if err := copyLicences(
		filepath.Join(root, secLists),
		filepath.Join(dir, "github.com/danielmiessler/SecLists"),
	); err != nil {
		return fmt.Errorf("SecLists: %w", err)
	}
	return nil
}

// copyLicences copies the license and notice files of the folder from to the
// folder to.
func copyLicences(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return fmt.Errorf("failed to list the license files: %w", err)
	}
	if err = os.MkdirAll(to, 0o755); err != nil { //nolint:gosec // Shipped with bp, for everyone.
		return fmt.Errorf("failed to create a folder: %w", err)
	}
	copied := false
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) == ".go" ||
			!licenceFile.MatchString(e.Name()) && !noticeFile.MatchString(e.Name()) {
			continue
		}
		text, errRead := os.ReadFile(filepath.Join(from, e.Name()))
		if errRead != nil {
			return fmt.Errorf("failed to read a license: %w", errRead)
		}
		//nolint:gosec // Shipped with bp, for everyone.
		if err = os.WriteFile(filepath.Join(to, e.Name()), text, 0o644); err != nil {
			return fmt.Errorf("failed to copy a license: %w", err)
		}
		copied = true
	}
	if !copied {
		return ErrNoText
	}
	return nil
}

func changed(changes []string) string {
	return "Changed by BusyPeople: " + strings.Join(changes, ", ") + ". The README of its source tells more."
}
