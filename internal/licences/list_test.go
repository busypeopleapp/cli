package licences_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/licences"
)

// The cases of the web app's list.test.ts: both must merge and filter alike.

func pkg(name string, changes ...func(*licences.Licence)) licences.Licence {
	l := licences.Licence{Name: name, Version: "1.0.0", Licence: "MIT", Text: "The text"}
	for _, change := range changes {
		change(&l)
	}
	return l
}

func under(licence string) func(*licences.Licence) {
	return func(l *licences.Licence) { l.Licence = licence }
}

func names(list []licences.Listed) []string {
	out := []string{}
	for _, l := range list {
		out = append(out, l.Name)
	}
	return out
}

func TestMerge(t *testing.T) {
	t.Parallel()
	list := licences.Merge(
		licences.List{Origin: licences.CLI, Licences: []licences.Licence{pkg("b"), pkg("C")}},
		licences.List{Origin: licences.Server, Licences: []licences.Licence{pkg("A")}},
	)
	assert.Equal(t, []string{"A", "b", "C"}, names(list), "whatever the case")
	assert.Equal(t, []licences.Origin{licences.Server}, list[0].Origins)
	assert.Equal(t, []licences.Origin{licences.CLI}, list[1].Origins)
	assert.NotNil(t, licences.Merge(), "an empty JSON array")
}

func TestMergeShared(t *testing.T) {
	t.Parallel()
	merge := func(change func(*licences.Licence)) []licences.Listed {
		return licences.Merge(
			licences.List{Origin: licences.CLI, Licences: []licences.Licence{pkg("a")}},
			licences.List{Origin: licences.Server, Licences: []licences.Licence{pkg("a", change)}},
		)
	}
	list := merge(func(l *licences.Licence) { l.Text, l.Version, l.Source = "The text\n", "v1.0.0", "elsewhere" })
	require.Len(t, list, 1)
	assert.Equal(t, []licences.Origin{licences.CLI, licences.Server}, list[0].Origins)

	for name, change := range map[string]func(*licences.Licence){
		"version":           func(l *licences.Licence) { l.Version = "2.0.0" },
		"v without a digit": func(l *licences.Licence) { l.Version = "vv1.0.0" },
		"text":              func(l *licences.Licence) { l.Text = "Another text" },
		"license":           under("ISC"),
		"modification":      func(l *licences.Licence) { l.Modification = "Changed" },
	} {
		assert.Len(t, merge(change), 2, name)
	}
}

func TestIDs(t *testing.T) {
	t.Parallel()
	for expression, want := range map[string][]string{
		"MIT":                                 {"MIT"},
		"Apache-2.0 AND BSD-3-Clause AND MIT": {"Apache-2.0", "BSD-3-Clause", "MIT"},
		"(MPL-2.0 OR Apache-2.0)":             {"MPL-2.0", "Apache-2.0"},
		"":                                    {},
	} {
		assert.Equal(t, want, licences.IDs(expression), expression)
	}
}

func TestCountIDs(t *testing.T) {
	t.Parallel()
	list := licences.Merge(licences.List{Origin: licences.CLI, Licences: []licences.Licence{
		pkg("a"), pkg("b", under("MIT AND ISC")), pkg("c", under("ISC AND ISC")),
	}})
	assert.Equal(t, []licences.Count{{ID: "ISC", Packages: 2}, {ID: "MIT", Packages: 2}}, licences.CountIDs(list))
}

func TestFilter(t *testing.T) {
	t.Parallel()
	list := licences.Merge(
		licences.List{Origin: licences.CLI, Licences: []licences.Licence{
			pkg("React"), pkg("mediapipe", under("Apache-2.0 AND ISC")),
		}},
		licences.List{Origin: licences.Server, Licences: []licences.Licence{pkg("pgx"), pkg("React")}},
	)
	cli, server := licences.CLI, licences.Server
	both := []licences.Origin{server, cli}
	for _, c := range []struct {
		filter licences.Filter
		want   []string
	}{
		{licences.Filter{Origins: both}, []string{"mediapipe", "pgx", "React"}},
		{licences.Filter{Query: "  ", Origins: []licences.Origin{cli}}, []string{"mediapipe", "React"}},
		{licences.Filter{Origins: []licences.Origin{server}}, []string{"pgx", "React"}},
		{licences.Filter{}, []string{}},
		{licences.Filter{Query: "react", Origins: both}, []string{"React"}},
		{licences.Filter{Query: "apache", Origins: both}, []string{"mediapipe"}},
		{licences.Filter{Query: "apache", Origins: []licences.Origin{server}}, []string{}},
		{licences.Filter{IDs: []string{"ISC"}, Origins: both}, []string{"mediapipe"}},
		{licences.Filter{IDs: []string{"ISC", "MIT"}, Origins: both}, []string{"mediapipe", "pgx", "React"}},
		{licences.Filter{IDs: []string{"Apache-2.0"}, Origins: []licences.Origin{server}}, []string{}},
		{licences.Filter{Name: "REA", Origins: both}, []string{"React"}},
		{licences.Filter{Name: "apache", Origins: both}, []string{}},
	} {
		assert.Equal(t, c.want, names(c.filter.Apply(list)), "%+v", c.filter)
	}
}
