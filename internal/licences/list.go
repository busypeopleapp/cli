package licences

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Origin is what ships a package.
type Origin string

// The origins of a package.
const (
	// CLI is bp itself.
	CLI Origin = "cli"
	// Server is the server of the workspace.
	Server Origin = "server"
)

// Listed is a package of a merged list, with everything that ships it.
type Listed struct {
	Licence

	Origins []Origin `json:"origins"`
}

// List is what one origin ships.
type List struct {
	Origin   Origin
	Licences []Licence
}

// Merge makes one list of those of each origin, sorted by name whatever its
// case. A package that several ship is there once, with all its origins, when
// it is the same: its version, license, text and changes. Otherwise each keeps
// its own entry. The web app merges its list by the same rules.
func Merge(lists ...List) []Listed {
	type key struct{ name, version, licence, modification, text string }
	at := map[key]int{}
	merged := []Listed{}
	for _, list := range lists {
		for _, l := range list.Licences {
			k := key{l.Name, bareVersion(l.Version), l.Licence, l.Modification, strings.TrimSpace(l.Text)}
			i, known := at[k]
			if !known {
				at[k] = len(merged)
				merged = append(merged, Listed{Licence: l, Origins: []Origin{list.Origin}})
			} else if !slices.Contains(merged[i].Origins, list.Origin) {
				merged[i].Origins = append(merged[i].Origins, list.Origin)
			}
		}
	}
	slices.SortStableFunc(merged, func(a, b Listed) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return merged
}

// operators separate the licenses of an SPDX expression.
var operators = regexp.MustCompile(`\s+(?:AND|OR)\s+`)

// IDs returns the licenses of an SPDX expression: MIT AND ISC has two.
func IDs(expression string) []string {
	ids := []string{}
	for _, id := range operators.Split(strings.NewReplacer("(", " ", ")", " ").Replace(expression), -1) {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// Count is a license, and how many packages have it.
type Count struct {
	ID       string
	Packages int
}

// CountIDs returns the licenses of a list and how many packages have each,
// sorted by name.
func CountIDs(list []Listed) []Count {
	packages := map[string]int{}
	for _, l := range list {
		ids := IDs(l.Licence.Licence)
		slices.Sort(ids)
		for _, id := range slices.Compact(ids) {
			packages[id]++
		}
	}
	counts := make([]Count, 0, len(packages))
	for id, n := range packages {
		counts = append(counts, Count{ID: id, Packages: n})
	}
	slices.SortFunc(counts, func(a, b Count) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.ID), strings.ToLower(b.ID)), strings.Compare(a.ID, b.ID))
	})
	return counts
}

// Filter is what the user looks for in a list.
type Filter struct {
	// IDs are licenses, one being enough (see [IDs]); none: any.
	IDs []string
	// Origins keeps what one of them ships; none: nothing.
	Origins []Origin
	// Query is in the name or the license, whatever its case; blank: any.
	Query string
	// Name is in the name, whatever its case; blank: any.
	Name string
}

// Apply returns the packages of list the filter keeps.
func (f Filter) Apply(list []Listed) []Listed {
	query, name := fold(f.Query), fold(f.Name)
	kept := []Listed{}
	for _, l := range list {
		lower := strings.ToLower(l.Name)
		if intersect(l.Origins, f.Origins) &&
			(len(f.IDs) == 0 || intersect(IDs(l.Licence.Licence), f.IDs)) &&
			(strings.Contains(lower, query) || strings.Contains(strings.ToLower(l.Licence.Licence), query)) &&
			strings.Contains(lower, name) {
			kept = append(kept, l)
		}
	}
	return kept
}

// bareVersion is a version without the v Go's start with, and npm's don't.
func bareVersion(version string) string {
	if rest, ok := strings.CutPrefix(version, "v"); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
		return rest
	}
	return version
}

func fold(text string) string {
	return strings.ToLower(strings.TrimSpace(text))
}

func intersect[T comparable](a, b []T) bool {
	return slices.ContainsFunc(a, func(v T) bool { return slices.Contains(b, v) })
}
