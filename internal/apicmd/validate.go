package apicmd

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"busypeople.tech/cli/internal/i18n"
)

// Validate checks value, decoded with [json.Decoder.UseNumber], against
// schema, and returns what is wrong, each problem prefixed with the path
// of its field (owner.name, members[2]). Fields the schema doesn't know
// are problems too, unless it allows any.
func (s *Spec) Validate(loc i18n.Locale, schema *Schema, value any) []string {
	v := &validator{spec: s, loc: loc}
	v.check(s.Resolve(schema), value, "")
	return v.problems
}

type validator struct {
	spec     *Spec
	loc      i18n.Locale
	problems []string
}

func (v *validator) add(path, problem string) {
	if path == "" {
		v.problems = append(v.problems, problem)
		return
	}
	v.problems = append(v.problems, path+": "+problem)
}

func (v *validator) check(s *Schema, value any, path string) {
	loc := v.loc
	if s == nil {
		return
	}
	if value == nil {
		if !s.Nullable && s.Type != "" {
			v.add(path, loc.Get("can't be null"))
		}
		return
	}
	if len(s.Enum) > 0 && !slices.ContainsFunc(s.Enum, func(e any) bool { return equal(e, value) }) {
		values := make([]string, len(s.Enum))
		for i, e := range s.Enum {
			values[i] = fmt.Sprint(e)
		}
		v.add(path, loc.Get("must be one of: %s", strings.Join(values, ", ")))
		return
	}
	switch s.Type {
	case "string":
		v.checkString(s, value, path)
	case "integer", "number":
		v.checkNumber(s, value, path)
	case "boolean":
		if _, ok := value.(bool); !ok {
			v.add(path, loc.Get("must be true or false"))
		}
	case "array":
		v.checkArray(s, value, path)
	case "object":
		v.checkObject(s, value, path)
	}
}

func (v *validator) checkString(s *Schema, value any, path string) {
	loc := v.loc
	str, ok := value.(string)
	if !ok {
		v.add(path, loc.Get("must be a string"))
		return
	}
	n := utf8.RuneCountInString(str)
	if s.MinLength != nil && n < *s.MinLength {
		v.add(
			path,
			loc.GetN("must have at least %d character", "must have at least %d characters", *s.MinLength, *s.MinLength),
		)
	}
	if s.MaxLength != nil && n > *s.MaxLength {
		v.add(
			path,
			loc.GetN("must have at most %d character", "must have at most %d characters", *s.MaxLength, *s.MaxLength),
		)
	}
	if s.Pattern != "" {
		if re, err := regexp.Compile(s.Pattern); err == nil && !re.MatchString(str) {
			v.add(path, loc.Get("must match %s", s.Pattern))
		}
	}
	switch s.Format {
	case "uuid":
		if uuid.Validate(str) != nil {
			v.add(path, loc.Get("must be an id (UUID)"))
		}
	case "date":
		if _, err := time.Parse(time.DateOnly, str); err != nil {
			v.add(path, loc.Get("must be a date, as YYYY-MM-DD"))
		}
	case "date-time":
		if _, err := time.Parse(time.RFC3339, str); err != nil {
			v.add(path, loc.Get("must be a date and time, as 2026-12-20T14:30:00Z"))
		}
	}
}

func (v *validator) checkNumber(s *Schema, value any, path string) {
	loc := v.loc
	num, ok := value.(json.Number)
	if !ok {
		v.add(path, loc.Get("must be a number"))
		return
	}
	f, err := num.Float64()
	if err != nil {
		v.add(path, loc.Get("must be a number"))
		return
	}
	if s.Type == "integer" && f != math.Trunc(f) {
		v.add(path, loc.Get("must be a whole number"))
	}
	if s.Minimum != nil && f < *s.Minimum {
		v.add(path, loc.Get("must be %s or more", formatNumber(*s.Minimum)))
	}
	if s.Maximum != nil && f > *s.Maximum {
		v.add(path, loc.Get("must be %s or less", formatNumber(*s.Maximum)))
	}
}

func (v *validator) checkArray(s *Schema, value any, path string) {
	loc := v.loc
	list, ok := value.([]any)
	if !ok {
		v.add(path, loc.Get("must be an array"))
		return
	}
	if s.MinItems != nil && len(list) < *s.MinItems {
		v.add(path, loc.GetN("must have at least %d item", "must have at least %d items", *s.MinItems, *s.MinItems))
	}
	if s.MaxItems != nil && len(list) > *s.MaxItems {
		v.add(path, loc.GetN("must have at most %d item", "must have at most %d items", *s.MaxItems, *s.MaxItems))
	}
	item := v.spec.Resolve(s.Items)
	for i, e := range list {
		v.check(item, e, fmt.Sprintf("%s[%d]", path, i))
	}
}

func (v *validator) checkObject(s *Schema, value any, path string) {
	loc := v.loc
	obj, ok := value.(map[string]any)
	if !ok {
		v.add(path, loc.Get("must be an object"))
		return
	}
	prefix := path
	if prefix != "" {
		prefix += "."
	}
	for _, name := range s.Required {
		if _, found := obj[name]; !found {
			v.add(prefix+name, loc.Get("is required"))
		}
	}
	names := make([]string, 0, len(obj))
	for name := range obj {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		i := slices.IndexFunc(s.Properties, func(p Property) bool { return p.Name == name })
		switch {
		case i >= 0:
			v.check(v.spec.Resolve(s.Properties[i].Schema), obj[name], prefix+name)
		case s.Additional != nil:
			v.check(v.spec.Resolve(s.Additional), obj[name], prefix+name)
		case !s.AnyAdditional && len(s.Properties) > 0:
			v.add(prefix+name, loc.Get("is not a field of this body"))
		}
	}
}

// equal compares an enum value with a decoded one, numbers by value.
func equal(enum, value any) bool {
	if n, ok := value.(json.Number); ok {
		return fmt.Sprint(enum) == n.String()
	}
	return enum == value
}
