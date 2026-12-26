package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-licenses/v2/licenses"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	licencesCmd "busypeople.tech/cli/cmd/licences"
	"busypeople.tech/cli/internal/licences"
)

const root = "../.."

// write writes files in a new folder, by path.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

// mit is the text of a license that go-licenses recognizes.
func mit(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, "third_party/glow/LICENSE"))
	require.NoError(t, err)
	return string(text)
}

func TestPlatforms(t *testing.T) {
	t.Parallel()
	got, err := licencesCmd.Platforms(filepath.Join(root, "packaging/goreleaser.yaml"))
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{
		"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64", "windows/amd64", "windows/arm64",
	}, got)

	_, err = licencesCmd.Platforms(filepath.Join(write(t, map[string]string{"a.yaml": "builds: []"}), "a.yaml"))
	require.ErrorContains(t, err, "no platform")
}

// A program with a module compiled in everywhere, one on Windows only, and
// another without a license.
func TestModules(t *testing.T) {
	t.Parallel()
	dir := write(t, map[string]string{
		"go.mod": "module example.com/app\n\ngo 1.27\n\n" +
			"require (\n\texample.com/all v1.0.0\n\texample.com/bare v1.0.0\n\texample.com/win v1.2.0\n)\n\n" +
			"replace (\n\texample.com/all => ./all\n\texample.com/bare => ./bare\n\texample.com/win => ./win\n)\n",
		"main.go":         "package main\n\nimport _ \"example.com/all\"\n\nfunc main() {}\n",
		"main_windows.go": "package main\n\nimport _ \"example.com/win\"\n",
		"main_linux.go":   "package main\n\nimport _ \"example.com/bare\"\n",
		"all/go.mod":      "module example.com/all\n",
		"all/all.go":      "package all\n",
		"all/LICENSE":     mit(t),
		"win/go.mod":      "module example.com/win\n",
		"win/win.go":      "package win\n",
		"win/LICENSE":     mit(t),
		"win/README.md":   "# win\n\n| Change | Why |\n|---|---|\n| `x` fix | broken |\n| Speed | slow |\n\nMore.\n",
		"bare/go.mod":     "module example.com/bare\n",
		"bare/bare.go":    "package bare\n",
	})
	copied := func(paths ...string) map[string]licencesCmd.Replaced {
		out := map[string]licencesCmd.Replaced{}
		for _, path := range paths {
			out[path] = licencesCmd.Replaced{Readme: "win/README.md", Source: "https://example.com/copy"}
		}
		return out
	}

	t.Run("a module of one platform, and what changed in a replaced one", func(t *testing.T) {
		t.Parallel()
		list, err := licencesCmd.Modules(t.Context(), dir, ".", []string{"darwin/arm64", "windows/amd64"},
			copied("example.com/all", "example.com/win"))
		require.NoError(t, err)
		require.Len(t, list, 3)
		assert.Equal(t, "Go standard library", list[0].Name)
		assert.Equal(t, "example.com/all", list[1].Name)
		assert.Equal(t, licences.Licence{
			Name: "example.com/win", Version: "v1.2.0", Licence: "MIT", Source: "https://example.com/copy",
			Modification: "Changed by BusyPeople: x fix, Speed. The README of its source tells more.", Text: mit(t),
		}, list[2])
	})

	t.Run("names every package at fault", func(t *testing.T) {
		t.Parallel()
		_, err := licencesCmd.Modules(t.Context(), dir, ".", []string{"linux/amd64", "windows/amd64"},
			copied("example.com/all", "example.com/bare", "example.com/gone"))
		require.ErrorIs(t, err, licencesCmd.ErrNoText)
		require.ErrorIs(t, err, licencesCmd.ErrReplaced)
		require.ErrorContains(t, err, "example.com/bare@v1.0.0: no license text")
		require.ErrorContains(t, err, "example.com/win@v1.2.0: replaced")
		require.ErrorContains(t, err, "example.com/gone: no longer replaced")
	})
}

func TestModuleLicence(t *testing.T) {
	t.Parallel()
	classifier, err := licenses.NewClassifier()
	require.NoError(t, err)
	read := func(t *testing.T, path, version string, files map[string]string, pkgs ...string) (licences.Licence, error) {
		t.Helper()
		m := licencesCmd.Module{Path: path, Version: version, Dir: write(t, files)}
		for _, p := range pkgs {
			m.Packages = append(m.Packages, filepath.Join(m.Dir, p))
		}
		return licencesCmd.ModuleLicence(classifier, m, root, nil)
	}

	l, err := read(t, "github.com/example/module/sub/v2", "v2.2.1", map[string]string{
		"LICENSE": mit(t), "NOTICE": "Thanks\r\n", "license.go": "package x", "a/a.go": "package a",
	}, "a")
	require.NoError(t, err)
	assert.Equal(t, licences.Licence{
		Name: "github.com/example/module/sub/v2", Version: "v2.2.1", Licence: "MIT",
		Source: "https://github.com/example/module/tree/sub/v2.2.1",
		Text:   "==== LICENSE ====\n\n" + mit(t) + "\n==== NOTICE ====\n\nThanks\n",
	}, l, "its license, then its notice")

	raw, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}",
		"github.com/google/licenseclassifier/v2").Output()
	require.NoError(t, err)
	mpl, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(raw)), "assets/License/MPL-2.0/license.txt"))
	require.NoError(t, err)
	l, err = read(t, "example.com/mpl", "v1.0.0", map[string]string{"LICENSE": string(mpl)}, ".")
	require.NoError(t, err)
	assert.Equal(t, "MPL-2.0", l.Licence)
	assert.Contains(t, l.Text, "is available at https://pkg.go.dev/example.com/mpl@v1.0.0\n")

	for name, c := range map[string]struct {
		version string
		files   map[string]string
		pkgs    []string
		want    error
	}{
		"no license":           {"v1.0.0", map[string]string{"a.go": "package a"}, []string{"."}, licencesCmd.ErrNoText},
		"a README is no text":  {"v1.0.0", map[string]string{"README.md": mit(t)}, []string{"."}, licencesCmd.ErrNoText},
		"an unknown license":   {"v1.0.0", map[string]string{"LICENSE": "Ask me."}, []string{"."}, licencesCmd.ErrNoLicence},
		"no version":           {"", map[string]string{"LICENSE": mit(t)}, []string{"."}, licencesCmd.ErrNoVersion},
		"a package outside it": {"v1.0.0", map[string]string{"a/LICENSE": mit(t), "b/b.go": "package b"}, []string{"a", "b"}, licencesCmd.ErrNoText},
	} {
		_, err = read(t, "example.com/bad", c.version, c.files, c.pkgs...)
		require.ErrorIs(t, err, c.want, name)
		require.ErrorContains(t, err, "example.com/bad@"+c.version, name)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	valid := licences.Licence{Name: "a", Version: "1", Licence: "MIT OR Apache-2.0", Text: "text"}
	require.NoError(t, licencesCmd.Validate([]licences.Licence{valid}))
	require.NoError(t, licencesCmd.Allowed([]licences.Licence{valid}, []string{"MIT", "Apache-2.0"}))
	require.ErrorContains(
		t,
		licencesCmd.Allowed([]licences.Licence{valid}, []string{"MIT"}),
		"a@1: the license Apache-2.0",
	)

	noText, noLicence, unnamed := valid, valid, valid
	noText.Name, noText.Text = "b", " \n"
	noLicence.Licence = ""
	unnamed.Name = ""
	err := licencesCmd.Validate([]licences.Licence{noText, noLicence, unnamed})
	require.ErrorIs(t, err, licencesCmd.ErrNoText)
	require.ErrorIs(t, err, licencesCmd.ErrNoLicence)
	require.ErrorContains(t, err, "b@1")
	require.ErrorContains(t, err, "no name or version")
	require.ErrorContains(t, licencesCmd.Validate([]licences.Licence{valid, valid}), "twice")
}

func TestAssets(t *testing.T) {
	t.Parallel()
	list, err := licencesCmd.Assets(root)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Contains(t, list[0].Text, "Daniel Miessler")
	_, err = licencesCmd.Assets(t.TempDir())
	require.ErrorContains(t, err, "SecLists")
}

func TestSave(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, licencesCmd.Save(t.Context(), root, dir))
	assert.FileExists(t, filepath.Join(dir, "github.com/alecthomas/chroma/v2/COPYING"))
	assert.FileExists(t, filepath.Join(dir, "github.com/danielmiessler/SecLists/LICENSE"))
}
