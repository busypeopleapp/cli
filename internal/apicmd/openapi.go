package apicmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// parse builds the index of an OpenAPI 3 document, in JSON or YAML; YAML
// nodes keep the document's order of routes and properties.
func parse(data []byte, version string) (*Spec, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("failed to read the OpenAPI document: %w", err)
	}
	if len(doc.Content) == 0 {
		return nil, errors.New("the OpenAPI document is empty")
	}
	c := &converter{root: doc.Content[0]}
	return c.spec(version), nil
}

// methods are the operations of a path item.
var methods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

type converter struct {
	root *yaml.Node
}

func (c *converter) spec(version string) *Spec {
	spec := &Spec{Module: version, Schemas: map[string]*Schema{}}
	components := get(c.root, "components")
	schemas := get(components, "schemas")
	for _, kv := range pairs(schemas) {
		spec.Schemas[kv[0].Value] = c.schema(kv[1])
	}
	for _, kv := range pairs(get(c.root, "paths")) {
		path, item := kv[0].Value, kv[1]
		shared := get(item, "parameters")
		for _, method := range methods {
			op := get(item, method)
			if op == nil {
				continue
			}
			spec.Routes = append(spec.Routes, c.route(strings.ToUpper(method), path, op, shared))
		}
	}
	return spec
}

func (c *converter) route(method, path string, op, shared *yaml.Node) Route {
	r := Route{
		Method: method, Path: path,
		Summary: scalar(op, "summary"), Description: scalar(op, "description"),
		Scope:    scalar(op, "x-integration-scope"),
		Security: c.security(op),
	}
	for _, tag := range items(get(op, "tags")) {
		r.Tags = append(r.Tags, tag.Value)
	}
	for _, list := range []*yaml.Node{shared, get(op, "parameters")} {
		for _, p := range items(list) {
			p = c.deref(p)
			r.Parameters = append(r.Parameters, Parameter{
				Name: scalar(p, "name"), In: scalar(p, "in"), Description: scalar(p, "description"),
				Required: scalar(p, "required") == "true", Schema: c.schemaOf(get(p, "schema")),
			})
		}
	}
	if body := c.deref(get(op, "requestBody")); body != nil {
		for _, kv := range pairs(get(body, "content")) {
			r.Body = &Body{
				ContentType: kv[0].Value, Required: scalar(body, "required") == "true",
				Schema: c.schemaOf(get(kv[1], "schema")),
			}
			break
		}
	}
	for _, kv := range pairs(get(op, "responses")) {
		res := c.deref(kv[1])
		response := Response{Status: kv[0].Value, Description: scalar(res, "description")}
		for _, content := range pairs(get(res, "content")) {
			response.Schema = c.schemaOf(get(content[1], "schema"))
			break
		}
		r.Responses = append(r.Responses, response)
	}
	return r
}

// security returns the scheme op needs: its own security, else the
// document's; SecurityNone when it needs none.
func (c *converter) security(op *yaml.Node) string {
	requirements := get(op, "security")
	if requirements == nil {
		requirements = get(c.root, "security")
	}
	list := items(requirements)
	if len(list) == 0 {
		return SecurityNone
	}
	for _, kv := range pairs(list[0]) {
		return kv[0].Value
	}
	return SecurityNone
}

// schemaOf converts n, nil when there is none.
func (c *converter) schemaOf(n *yaml.Node) *Schema {
	if n == nil {
		return nil
	}
	return c.schema(n)
}

func (c *converter) schema(n *yaml.Node) *Schema {
	if ref := scalar(n, "$ref"); ref != "" {
		return &Schema{Ref: ref[strings.LastIndex(ref, "/")+1:]}
	}
	s := &Schema{
		Type: scalar(n, "type"), Format: scalar(n, "format"), Description: scalar(n, "description"),
		Nullable: scalar(n, "nullable") == "true", ReadOnly: scalar(n, "readOnly") == "true",
		Pattern:   scalar(n, "pattern"),
		MinLength: integer(n, "minLength"), MaxLength: integer(n, "maxLength"),
		MinItems: integer(n, "minItems"), MaxItems: integer(n, "maxItems"),
		Minimum: number(n, "minimum"), Maximum: number(n, "maximum"),
		Default: value(get(n, "default")), Example: value(get(n, "example")),
	}
	for _, e := range items(get(n, "enum")) {
		s.Enum = append(s.Enum, value(e))
	}
	for _, kv := range pairs(get(n, "properties")) {
		s.Properties = append(s.Properties, Property{Name: kv[0].Value, Schema: c.schema(kv[1])})
	}
	for _, r := range items(get(n, "required")) {
		s.Required = append(s.Required, r.Value)
	}
	s.Items = c.schemaOf(get(n, "items"))
	if add := get(n, "additionalProperties"); add != nil {
		if add.Kind == yaml.ScalarNode {
			s.AnyAdditional = add.Value == "true"
		} else {
			s.Additional = c.schema(add)
		}
	}
	return s
}

// deref returns the component a $ref names (#/components/parameters/X),
// or n itself.
func (c *converter) deref(n *yaml.Node) *yaml.Node {
	ref := scalar(n, "$ref")
	if ref == "" {
		return n
	}
	at := c.root
	for part := range strings.SplitSeq(strings.TrimPrefix(ref, "#/"), "/") {
		at = get(at, part)
	}
	return at
}

// get returns the value of key in the mapping n, nil when there is none.
func get(n *yaml.Node, key string) *yaml.Node {
	for _, kv := range pairs(n) {
		if kv[0].Value == key {
			return kv[1]
		}
	}
	return nil
}

// pairs returns the keys and values of the mapping n, in order.
func pairs(n *yaml.Node) [][2]*yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	out := make([][2]*yaml.Node, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		out = append(out, [2]*yaml.Node{n.Content[i], n.Content[i+1]})
	}
	return out
}

// items returns the items of the sequence n.
func items(n *yaml.Node) []*yaml.Node {
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
}

func scalar(n *yaml.Node, key string) string {
	if v := get(n, key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

func integer(n *yaml.Node, key string) *int {
	v, err := strconv.Atoi(scalar(n, key))
	if err != nil {
		return nil
	}
	return &v
}

func number(n *yaml.Node, key string) *float64 {
	v, err := strconv.ParseFloat(scalar(n, key), 64)
	if err != nil {
		return nil
	}
	return &v
}

// value decodes a YAML value into a JSON one.
func value(n *yaml.Node) any {
	if n == nil {
		return nil
	}
	var v any
	if err := n.Decode(&v); err != nil {
		return n.Value
	}
	return v
}
