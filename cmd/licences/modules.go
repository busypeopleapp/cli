package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/google/go-licenses/v2/licenses"
	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/module"
	"golang.org/x/sync/errgroup"

	"busypeople.tech/cli/internal/licences"
)

const (
	// command is the package of bp.
	command = "./cmd/bp"
	// releaseFile tells the platforms bp is released for.
	releaseFile = "packaging/goreleaser.yaml"
	// ownModules is the prefix of our own modules, left out of the list.
	ownModules = "busypeople.tech/"
)

// The errors of a package the list can't tell enough of.
var (
	// ErrNoText is a package shipped without the text of its license.
	ErrNoText = errors.New("no license text")
	// ErrNoLicence is a package whose license is not known.
	ErrNoLicence = errors.New("no license recognized")
	// ErrNoVersion is a package without a version.
	ErrNoVersion = errors.New("no version")
	// ErrReplaced is a module replaced by another, of which nothing tells
	// what changed.
	ErrReplaced = errors.New(
		"replaced in go.mod: tell what changed in it in replacedModules (cmd/licences/reviewed.go)",
	)
)

var (
	licenceFile = regexp.MustCompile(`(?i)^((un)?licen[cs]e|copying)([-._].*)?$`)
	noticeFile  = regexp.MustCompile(`(?i)^notice([-._].*)?$`)
)

// Module is a Go module compiled in bp.
type Module struct {
	Path    string  `json:"Path"`
	Version string  `json:"Version"`
	Dir     string  `json:"Dir"`
	Replace *Module `json:"Replace"`
	// Main is the module of the command itself.
	Main bool `json:"Main"`
	// Packages are the folders of its packages compiled in.
	Packages []string `json:"-"`
}

// Platforms returns the platforms (linux/amd64) of the builds of a GoReleaser
// configuration: some modules are only compiled in on one of them, and the
// list must not depend on the machine that generates it.
func Platforms(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read the platforms: %w", err)
	}
	var release struct {
		Builds []struct {
			Goos   []string `yaml:"goos"`
			Goarch []string `yaml:"goarch"`
		} `yaml:"builds"`
	}
	if err = yaml.Unmarshal(raw, &release); err != nil {
		return nil, fmt.Errorf("failed to read the platforms: %w", err)
	}
	var platforms []string
	for _, b := range release.Builds {
		for _, goos := range b.Goos {
			for _, goarch := range b.Goarch {
				platforms = appendNew(platforms, []string{goos + "/" + goarch})
			}
		}
	}
	if len(platforms) == 0 {
		return nil, fmt.Errorf("no platform in the builds of %s", path)
	}
	return platforms, nil
}

// Modules lists the modules compiled in the command pkg on any of platforms,
// and the Go standard library. replaced tells what changed in the modules
// go.mod replaces, by path.
func Modules(
	ctx context.Context,
	root, pkg string,
	platforms []string,
	replaced map[string]Replaced,
) ([]licences.Licence, error) {
	classifier, err := licenses.NewClassifier()
	if err != nil {
		return nil, fmt.Errorf("failed to load the known licenses: %w", err)
	}
	modules, err := Compiled(ctx, root, pkg, platforms)
	if err != nil {
		return nil, err
	}
	std, err := standardLibrary(ctx, root)
	if err != nil {
		return nil, err
	}
	list, errs := []licences.Licence{std}, []error{}
	for _, m := range modules {
		l, errModule := ModuleLicence(classifier, m, root, replaced)
		if errModule != nil {
			errs = append(errs, errModule)
			continue
		}
		list = append(list, l)
	}
	for _, path := range slices.Sorted(maps.Keys(replaced)) {
		if !slices.ContainsFunc(modules, func(m Module) bool { return m.Path == path && m.Replace != nil }) {
			errs = append(errs, fmt.Errorf("%s: no longer replaced, remove it from replacedModules", path))
		}
	}
	return list, errors.Join(errs...)
}

// ModuleLicence reads the licenses that cover the packages of a module
// compiled in, and their notices, from its files.
func ModuleLicence(
	classifier licenses.Classifier,
	m Module,
	root string,
	replaced map[string]Replaced,
) (licences.Licence, error) {
	id := m.Path + "@" + m.Version
	fail := func(err error) (licences.Licence, error) { return licences.Licence{}, fmt.Errorf("%s: %w", id, err) }
	if m.Version == "" {
		return fail(ErrNoVersion)
	}
	out := licences.Licence{Name: m.Path, Version: m.Version, Source: moduleSource(m.Path, m.Version)}
	dir := m.Dir
	if m.Replace != nil {
		r, ok := replaced[m.Path]
		if !ok {
			return fail(ErrReplaced)
		}
		modification, err := r.modification(root)
		if err != nil {
			return fail(err)
		}
		out.Modification, out.Source, dir = modification, r.Source, m.Replace.Dir
	}
	var texts, notices, names []string
	for _, pkg := range m.Packages {
		found, err := covering(classifier, pkg, dir)
		switch {
		case err != nil:
			return fail(err)
		case len(found.names) == 0 && found.unknown != "":
			return fail(fmt.Errorf("%w in %s", ErrNoLicence, found.unknown))
		case len(found.names) == 0:
			return fail(ErrNoText)
		}
		texts, notices = appendNew(texts, found.texts), appendNew(notices, found.notices)
		names = appendNew(names, found.names)
	}
	slices.Sort(names)
	text, err := join(dir, append(texts, notices...))
	if err != nil {
		return fail(err)
	}
	out.Licence = strings.Join(names, " AND ")
	out.Text = withSource(out.Licence, text, out.Source)
	return out, nil
}

// Compiled lists the modules compiled in the command pkg on any of platforms,
// sorted by path, without ours.
func Compiled(ctx context.Context, root, pkg string, platforms []string) ([]Module, error) {
	raws := make([][]byte, len(platforms))
	g, ctx := errgroup.WithContext(ctx)
	for i, platform := range platforms {
		g.Go(func() error {
			goos, goarch, _ := strings.Cut(platform, "/")
			env := []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"}
			var err error
			raws[i], err = goCommand(ctx, root, env, "list", "-deps", "-json=Dir,Module", pkg)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	found := map[string]*Module{}
	for _, raw := range raws {
		if err := addPackages(found, raw); err != nil {
			return nil, err
		}
	}
	modules := make([]Module, 0, len(found))
	for _, path := range slices.Sorted(maps.Keys(found)) {
		m := found[path]
		// The order of go list depends on the platform: the module's own
		// license comes first, then those of its folders.
		slices.Sort(m.Packages)
		slices.SortStableFunc(m.Packages, func(a, b string) int {
			return strings.Count(a, string(filepath.Separator)) - strings.Count(b, string(filepath.Separator))
		})
		modules = append(modules, *m)
	}
	return modules, nil
}

// addPackages adds the modules of the packages go list printed to found.
func addPackages(found map[string]*Module, raw []byte) error {
	for dec := json.NewDecoder(bytes.NewReader(raw)); ; {
		var p struct {
			Dir    string  `json:"Dir"`
			Module *Module `json:"Module"`
		}
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("failed to read the packages compiled: %w", err)
		}
		if p.Module == nil || p.Module.Main || strings.HasPrefix(p.Module.Path, ownModules) {
			continue
		}
		m := found[p.Module.Path]
		if m == nil {
			m = p.Module
			found[m.Path] = m
		}
		m.Packages = appendNew(m.Packages, []string{p.Dir})
	}
}

// files are the license files that cover a package, and their licenses.
type files struct {
	texts, notices, names []string
	// unknown is a license file whose license is not recognized.
	unknown string
}

// covering finds the license of a package as go-licenses does (the first file
// recognized, from its folder up to its module's), with the other license
// files beside it, and the notices on the way. A README is not a license text.
func covering(classifier licenses.Classifier, dir, moduleDir string) (files, error) {
	candidates, err := licenses.FindCandidates(dir, moduleDir)
	if err != nil {
		return files{}, fmt.Errorf("failed to find the license files: %w", err)
	}
	var out files
	in := ""
	for _, path := range candidates {
		name := filepath.Base(path)
		switch {
		case filepath.Ext(name) == ".go":
		case noticeFile.MatchString(name):
			out.notices = append(out.notices, path)
		case licenceFile.MatchString(name) && (in == "" || in == filepath.Dir(path)):
			found, errID := classifier.Identify(path)
			if errID != nil {
				return files{}, fmt.Errorf("failed to read a license: %w", errID)
			}
			if len(found) == 0 {
				out.unknown = name
				continue
			}
			in = filepath.Dir(path)
			out.texts = append(out.texts, path)
			for _, l := range found {
				out.names = appendNew(out.names, []string{l.Name})
			}
		}
	}
	return out, nil
}

// join puts files one after the other, each named, relative to dir, when
// there are several.
func join(dir string, paths []string) (string, error) {
	var b strings.Builder
	for n, path := range paths {
		text, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("failed to read a license: %w", err)
		}
		if len(paths) > 1 {
			rel, errRel := filepath.Rel(dir, path)
			if errRel != nil {
				return "", fmt.Errorf("failed to name a license: %w", errRel)
			}
			if n > 0 {
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "==== %s ====\n\n", filepath.ToSlash(rel))
		}
		b.WriteString(clean(string(text)))
	}
	return b.String(), nil
}

// clean ends a text with one line break, in Unix form.
func clean(text string) string {
	return strings.Trim(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + "\n"
}

// withSource adds to a text under the MPL where to get the source, which that
// license requires.
func withSource(licence, text, source string) string {
	if !strings.Contains(licence, "MPL-") {
		return text
	}
	return text + "\n==== Source code ====\n\nThe source code of this version, unmodified, is available at " +
		source + "\n"
}

// standardLibrary is the Go standard library and runtime, compiled in every
// binary, which go-licenses leaves out.
func standardLibrary(ctx context.Context, root string) (licences.Licence, error) {
	raw, err := goCommand(ctx, root, nil, "env", "GOVERSION", "GOROOT")
	if err != nil {
		return licences.Licence{}, err
	}
	version, goroot, _ := strings.Cut(strings.TrimSpace(string(raw)), "\n")
	version, _, _ = strings.Cut(strings.TrimSpace(version), " ")
	goroot = strings.TrimSpace(goroot)
	for _, dir := range []string{goroot, filepath.Dir(goroot)} { // Some packages of Go move the file up.
		text, errRead := os.ReadFile(filepath.Join(dir, "LICENSE"))
		if errRead != nil {
			continue
		}
		return licences.Licence{
			Name: "Go standard library", Version: version, Licence: "BSD-3-Clause",
			Source: "https://github.com/golang/go/tree/" + version, Text: clean(string(text)),
		}, nil
	}
	return licences.Licence{}, fmt.Errorf("the Go standard library: %w", ErrNoText)
}

func goCommand(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir, cmd.Env, cmd.Stderr = dir, append(os.Environ(), env...), &stderr
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s failed: %w: %s", args[0], err, stderr.String())
	}
	return raw, nil
}

// moduleSource is where the source of a module's version is: its tag or
// commit on GitHub, or its page on pkg.go.dev.
func moduleSource(path, version string) string {
	parts := strings.Split(path, "/")
	if parts[0] != "github.com" || len(parts) < 3 {
		return "https://pkg.go.dev/" + path + "@" + version
	}
	repo := "https://" + strings.Join(parts[:3], "/") + "/tree/"
	if module.IsPseudoVersion(version) {
		if rev, err := module.PseudoVersionRev(version); err == nil {
			return repo + rev
		}
	}
	// The tags of a module in a folder start with it, without /v2.
	prefix, _, _ := module.SplitPathVersion(path)
	dir := strings.TrimPrefix(strings.TrimPrefix(prefix, strings.Join(parts[:3], "/")), "/")
	if dir != "" {
		dir += "/"
	}
	return repo + dir + strings.TrimSuffix(version, "+incompatible")
}

// appendNew appends the values list does not have.
func appendNew(list, values []string) []string {
	for _, v := range values {
		if !slices.Contains(list, v) {
			list = append(list, v)
		}
	}
	return list
}
