package licences_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/licences"
)

func TestAll(t *testing.T) {
	t.Parallel()
	list, err := licences.All()
	require.NoError(t, err)
	byName := map[string]licences.Licence{}
	for _, l := range list {
		id := l.Name + "@" + l.Version
		assert.NotEmpty(t, l.Name, id)
		assert.NotEmpty(t, l.Version, id)
		assert.NotEmpty(t, licences.IDs(l.Licence), id)
		assert.NotEmpty(t, strings.TrimSpace(l.Text), id)
		assert.False(t, strings.HasPrefix(l.Name, "busypeople.tech/"), id)
		assert.NotContains(t, l.Text+l.Source, "pkg/mod", "%s: nothing of the machine that built it", id)
		if strings.Contains(l.Licence, "MPL-") {
			assert.Contains(t, l.Text, "is available at "+l.Source, id)
		}
		byName[l.Name] = l
	}
	sorted := slices.Clone(list)
	licences.Sort(sorted)
	assert.Equal(t, sorted, list)

	for _, name := range []string{
		"Go standard library", "SecLists", "github.com/urfave/cli/v3",
		// Compiled in on Windows, Linux, and Linux and macOS only.
		"github.com/danieljoos/wincred", "github.com/godbus/dbus/v5", "github.com/charmbracelet/x/termios",
	} {
		assert.Contains(t, byName, name)
	}
	assert.Contains(t, byName["go.yaml.in/yaml/v3"].Text, "==== NOTICE ====")
	chroma := byName["github.com/alecthomas/chroma/v2"]
	assert.Equal(t, "MIT AND OFL-1.1", chroma.Licence)
	assert.Contains(t, chroma.Text, "SIL OPEN FONT LICENSE")
	glow := byName["charm.land/glow/v3"]
	assert.Contains(t, glow.Modification, "Block edit")
	assert.Contains(t, glow.Source, "third_party/glow")
}

func TestDecode(t *testing.T) {
	t.Parallel()
	list := []licences.Licence{{Name: "a", Version: "1", Licence: "MIT", Text: "é\n\ttext"}}
	encoded, err := licences.Encode(list)
	require.NoError(t, err)
	got, err := licences.Decode(encoded)
	require.NoError(t, err)
	assert.Equal(t, list, got)

	_, err = licences.Decode("not a list")
	require.Error(t, err)
}

func TestSort(t *testing.T) {
	t.Parallel()
	list := []licences.Licence{{Name: "b"}, {Name: "a", Version: "2"}, {Name: "C"}, {Name: "a", Version: "1"}}
	licences.Sort(list)
	assert.Equal(t, []licences.Licence{
		{Name: "a", Version: "1"}, {Name: "a", Version: "2"}, {Name: "b"}, {Name: "C"},
	}, list)
}
