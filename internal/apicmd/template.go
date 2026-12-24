package apicmd

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/cli/internal/i18n"
)

// commentWidth is the width comments are wrapped at.
const commentWidth = 78

// maxDepth is how deep a template expands nested objects.
const maxDepth = 5

// Template returns the body template of route r, in JSON with comments:
// a header naming the route and saying how to edit, then every field of
// its body with a comment giving its description, type, limits, enum
// values and whether it is required. Required fields come first and are
// filled with a placeholder; optional ones are commented out.
func (s *Spec) Template(loc i18n.Locale, r *Route) string {
	b := &strings.Builder{}
	writeComment(b, "", r.Method+" "+r.Path+": "+r.Summary)
	if r.Description != "" {
		b.WriteString("//\n")
		writeComment(b, "", r.Description)
	}
	b.WriteString("//\n")
	writeComment(b, "", loc.Get(
		"Required fields are filled in, optional ones commented out: remove the // of those to send. Comments are dropped before sending. Save and quit to send; empty the file to send nothing.",
	))
	b.WriteString(s.TemplateBody(loc, r.Body.Schema))
	return b.String()
}

// TemplateBody returns the template of a body of schema alone, without
// Template's header.
func (s *Spec) TemplateBody(loc i18n.Locale, schema *Schema) string {
	t := &templater{spec: s, loc: loc}
	t.value(s.Resolve(schema), "", 0, map[string]bool{})
	t.b.WriteString("\n")
	return t.b.String()
}

type templater struct {
	spec *Spec
	loc  i18n.Locale
	b    strings.Builder
}

// value writes the placeholder of schema at indent.
func (t *templater) value(schema *Schema, indent string, depth int, seen map[string]bool) {
	if schema == nil {
		t.b.WriteString("null")
		return
	}
	switch {
	case schema.Type == "object" && len(schema.Properties) > 0 && depth < maxDepth:
		t.object(schema, indent, depth, seen)
	case schema.Type == "array" && schema.Items != nil:
		item := t.spec.Resolve(schema.Items)
		if item != nil && item.Type == "object" && len(item.Properties) > 0 && depth < maxDepth {
			inner := indent + "  "
			t.b.WriteString("[\n")
			t.b.WriteString(inner)
			t.value(item, inner, depth+1, seen)
			t.b.WriteString("\n")
			t.b.WriteString(indent)
			t.b.WriteString("]")
			return
		}
		t.b.WriteString("[]")
	default:
		t.b.WriteString(placeholder(schema))
	}
}

// object writes the fields of an object: required first, the others
// commented out.
func (t *templater) object(schema *Schema, indent string, depth int, seen map[string]bool) {
	inner := indent + "  "
	t.b.WriteString("{\n")
	props := slices.Clone(schema.Properties)
	slices.SortStableFunc(props, func(a, b Property) int {
		ra, rb := slices.Contains(schema.Required, a.Name), slices.Contains(schema.Required, b.Name)
		switch {
		case ra == rb:
			return 0
		case ra:
			return -1
		default:
			return 1
		}
	})
	first := true
	for _, p := range props {
		field := t.spec.Resolve(p.Schema)
		if field == nil || field.ReadOnly {
			continue
		}
		key := p.Schema.Ref
		fieldDepth := depth + 1
		if key != "" && seen[key] {
			// A schema within itself: a placeholder, not an endless template.
			fieldDepth = maxDepth
		}
		if !first {
			t.b.WriteString("\n")
		}
		first = false
		required := slices.Contains(schema.Required, p.Name)
		writeComment(&t.b, inner, t.describe(field, required))
		var sub templater
		sub.spec, sub.loc = t.spec, t.loc
		nested := seen
		if key != "" {
			nested = with(seen, key)
		}
		name, _ := json.Marshal(p.Name)
		sub.b.WriteString(inner)
		sub.b.Write(name)
		sub.b.WriteString(": ")
		sub.value(field, inner, fieldDepth, nested)
		sub.b.WriteString(",")
		text := sub.b.String()
		if !required {
			text = commentOut(text, inner)
		}
		t.b.WriteString(text)
		t.b.WriteString("\n")
	}
	t.b.WriteString(indent)
	t.b.WriteString("}")
}

// describe tells what a field is: its description, then its type and
// limits.
func (t *templater) describe(s *Schema, required bool) string {
	loc := t.loc
	parts := []string{t.kind(s)}
	if s.Nullable {
		parts = append(parts, loc.Get("or null"))
	}
	if len(s.Enum) > 0 {
		values := make([]string, len(s.Enum))
		for i, v := range s.Enum {
			values[i] = fmt.Sprint(v)
		}
		parts = append(parts, loc.Get("one of: %s", strings.Join(values, ", ")))
	}
	if s.MinLength != nil && *s.MinLength > 0 {
		parts = append(parts, loc.GetN("at least %d character", "at least %d characters", *s.MinLength, *s.MinLength))
	}
	if s.MaxLength != nil {
		parts = append(parts, loc.GetN("at most %d character", "at most %d characters", *s.MaxLength, *s.MaxLength))
	}
	if s.Minimum != nil {
		parts = append(parts, loc.Get("from %s", formatNumber(*s.Minimum)))
	}
	if s.Maximum != nil {
		parts = append(parts, loc.Get("up to %s", formatNumber(*s.Maximum)))
	}
	if s.Default != nil {
		parts = append(parts, loc.Get("%s by default", jsonText(s.Default)))
	}
	if required {
		parts = append(parts, loc.Get("required"))
	}
	text := strings.Join(parts, ", ")
	if s.Description != "" {
		text = strings.TrimSuffix(s.Description, ".") + ". " + text
	}
	return text
}

// kind names the type of s: string (uuid), array of string...
func (t *templater) kind(s *Schema) string {
	switch {
	case s == nil || s.Type == "":
		return t.loc.Get("any value")
	case s.Type == "array" && s.Items != nil:
		return t.loc.Get("array of %s", t.kind(t.spec.Resolve(s.Items)))
	case s.Type == "object" && s.Additional != nil:
		return t.loc.Get("object of %s", t.kind(t.spec.Resolve(s.Additional)))
	case s.Format != "":
		return s.Type + " (" + s.Format + ")"
	default:
		return s.Type
	}
}

// placeholder returns the value a field is filled with: its default, its
// example, its first enum value, or the zero value of its type.
func placeholder(s *Schema) string {
	switch {
	case s.Default != nil:
		return jsonText(s.Default)
	case s.Example != nil:
		return jsonText(s.Example)
	case len(s.Enum) > 0:
		return jsonText(s.Enum[0])
	}
	switch s.Type {
	case "string":
		return `""`
	case "integer", "number":
		if s.Minimum != nil {
			return formatNumber(*s.Minimum)
		}
		return "0"
	case "boolean":
		return "false"
	case "object":
		return "{}"
	case "array":
		return "[]"
	default:
		return "null"
	}
}

// jsonText returns v as JSON, with <, > and & as they are.
func jsonText(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func formatNumber(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// with returns seen with key added, leaving seen as it is.
func with(seen map[string]bool, key string) map[string]bool {
	out := make(map[string]bool, len(seen)+1)
	for k := range seen {
		out[k] = true
	}
	out[key] = true
	return out
}

// commentOut comments out every line of text, after indent.
func commentOut(text, indent string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		rest := strings.TrimPrefix(line, indent)
		lines[i] = indent + "// " + rest
	}
	return strings.Join(lines, "\n")
}

// writeComment writes text as // lines at indent, wrapped.
func writeComment(b *strings.Builder, indent, text string) {
	for paragraph := range strings.SplitSeq(text, "\n") {
		line := ""
		for word := range strings.FieldsSeq(paragraph) {
			if line != "" && len(indent)+3+len(line)+1+len(word) > commentWidth {
				b.WriteString(indent)
				b.WriteString("// ")
				b.WriteString(line)
				b.WriteString("\n")
				line = ""
			}
			if line != "" {
				line += " "
			}
			line += word
		}
		b.WriteString(indent)
		if line == "" {
			b.WriteString("//\n")
			continue
		}
		b.WriteString("// ")
		b.WriteString(line)
		b.WriteString("\n")
	}
}
