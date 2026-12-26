// Package licences holds the third-party packages bp ships, with the texts of
// their licenses, embedded at build time, and merges them with those the
// server ships. See README.md.
package licences

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

//go:generate go run busypeople.tech/cli/cmd/licences -o licences.gen.go

// ErrNotGenerated is returned by All when bp was built without the list.
var ErrNotGenerated = errors.New("this bp was built without the list of its packages (make generate writes it)")

// Licence is a third-party package shipped, with its license. The field
// names are those of the server's GET /licences.
type Licence struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Licence is an SPDX expression (MIT, Apache-2.0 AND BSD-3-Clause).
	Licence string `json:"licence"`
	// Source is where to get the package; empty when unknown.
	Source string `json:"source"`
	// Modification is what was changed in it; empty when nothing.
	Modification string `json:"modification"`
	// Text is the license, then the NOTICE when there is one.
	Text string `json:"text"`
}

// data is the list, encoded with [Encode]; licences.gen.go sets it. Without
// that file the package still compiles, so that the generator can list what
// bp imports.
var data string

// All returns the packages bp ships, sorted by name then version.
func All() ([]Licence, error) {
	if data == "" {
		return nil, ErrNotGenerated
	}
	return Decode(data)
}

// Sort sorts packages by name, whatever its case, then by version.
func Sort(list []Licence) {
	slices.SortFunc(list, func(a, b Licence) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.Name, b.Name),
			strings.Compare(a.Version, b.Version),
		)
	})
}

// Encode returns the form a list is embedded in: JSON, compressed, in base64.
func Encode(list []Licence) (string, error) {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return "", fmt.Errorf("failed to compress the licenses: %w", err)
	}
	if err = json.NewEncoder(zw).Encode(list); err != nil {
		return "", fmt.Errorf("failed to encode the licenses: %w", err)
	}
	if err = zw.Close(); err != nil {
		return "", fmt.Errorf("failed to compress the licenses: %w", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// Decode reads a list written by [Encode].
func Decode(encoded string) ([]Licence, error) {
	zr, err := gzip.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)))
	if err != nil {
		return nil, fmt.Errorf("failed to read the licenses: %w", err)
	}
	var list []Licence
	if err = json.NewDecoder(zr).Decode(&list); err != nil {
		return nil, fmt.Errorf("failed to decode the licenses: %w", err)
	}
	return list, nil
}
