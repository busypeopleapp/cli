// Package apicmd holds what bp api knows of the API: an index of its
// routes and schemas, built from the OpenAPI document the server's pkg/api
// embeds (api.OpenAPIJSON), the JSON-with-comments templates of request
// bodies, their checks, and the editor loop.
package apicmd

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"busypeople.tech/server/pkg/api"
)

// The security schemes of the routes.
const (
	// SecurityNone is a public route.
	SecurityNone = "none"
	// SecurityUser needs a session, in a workspace or not.
	SecurityUser = "authentifiedUser"
	// SecurityWorkspaceUser needs a workspace member's session.
	SecurityWorkspaceUser = "authentifiedWorkspaceUser"
	// SecurityWorkspaceAdmin needs a workspace admin's session.
	SecurityWorkspaceAdmin = "authentifiedWorkspaceAdmin"
	// SecurityInstanceAdmin needs an instance admin's session.
	SecurityInstanceAdmin = "authentifiedInstanceAdmin"
	// SecurityService is the managing service's token: bp never calls
	// those routes.
	SecurityService = "saasToken"
)

// Spec is the index of the API: its routes and the schemas they use.
type Spec struct {
	// Module is the pkg/api version it was built from, as go.mod requires it.
	Module string `json:"module"`
	// Routes are the routes, in the document's order.
	Routes []Route `json:"routes"`
	// Schemas are the named schemas, which Schema.Ref names.
	Schemas map[string]*Schema `json:"schemas"`
}

// Route is an operation of the API.
type Route struct {
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Summary     string   `json:"summary,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Scope       string   `json:"scope,omitempty"`
	// Security is the security scheme the route needs (authentifiedUser,
	// authentifiedWorkspaceUser...), SecurityNone for a public one.
	Security   string      `json:"security,omitempty"`
	Parameters []Parameter `json:"parameters,omitempty"`
	Body       *Body       `json:"body,omitempty"`
	Responses  []Response  `json:"responses,omitempty"`
}

// Parameter is a path, query or header parameter of a route.
type Parameter struct {
	Name        string  `json:"name"`
	In          string  `json:"in"`
	Description string  `json:"description,omitempty"`
	Required    bool    `json:"required,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

// Body is the request body of a route.
type Body struct {
	ContentType string  `json:"content_type"`
	Required    bool    `json:"required,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

// Response is an answer of a route.
type Response struct {
	Status      string  `json:"status"`
	Description string  `json:"description,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

// Schema is a JSON schema, as far as the API uses them. Ref names a
// schema of Spec.Schemas, and then nothing else is set.
type Schema struct {
	Ref         string     `json:"ref,omitempty"`
	Type        string     `json:"type,omitempty"`
	Format      string     `json:"format,omitempty"`
	Description string     `json:"description,omitempty"`
	Enum        []any      `json:"enum,omitempty"`
	Default     any        `json:"default,omitempty"`
	Example     any        `json:"example,omitempty"`
	Nullable    bool       `json:"nullable,omitempty"`
	ReadOnly    bool       `json:"read_only,omitempty"`
	Properties  []Property `json:"properties,omitempty"`
	Required    []string   `json:"required,omitempty"`
	Items       *Schema    `json:"items,omitempty"`
	// Additional is the schema of the values of a map; AnyAdditional
	// allows any other property.
	Additional    *Schema  `json:"additional,omitempty"`
	AnyAdditional bool     `json:"any_additional,omitempty"`
	MinLength     *int     `json:"min_length,omitempty"`
	MaxLength     *int     `json:"max_length,omitempty"`
	Minimum       *float64 `json:"minimum,omitempty"`
	Maximum       *float64 `json:"maximum,omitempty"`
	MinItems      *int     `json:"min_items,omitempty"`
	MaxItems      *int     `json:"max_items,omitempty"`
	Pattern       string   `json:"pattern,omitempty"`
}

// Property is a property of an object schema, in the document's order.
type Property struct {
	Name   string  `json:"name"`
	Schema *Schema `json:"schema"`
}

// Load returns the index of the API of the pkg/api bp is built with,
// built from its OpenAPI document once.
func Load() (*Spec, error) {
	loadOnce.Do(func() { loaded, errLoad = parse(api.OpenAPIJSON(), api.Version) })
	return loaded, errLoad
}

// Find returns the route of method on path (its query left out), such as
// /projects/01J...: the route whose path matches it with the most literal
// segments, its {parameters} matching any segment. nil when none does.
func (s *Spec) Find(method, path string) *Route {
	path, _, _ = strings.Cut(path, "?")
	segments := strings.Split(strings.Trim(path, "/"), "/")
	var best *Route
	bestScore := -1
	for i := range s.Routes {
		r := &s.Routes[i]
		if !strings.EqualFold(r.Method, method) {
			continue
		}
		score, ok := match(strings.Split(strings.Trim(r.Path, "/"), "/"), segments)
		if ok && score > bestScore {
			best, bestScore = r, score
		}
	}
	return best
}

// BodySchema is the schema of the body of a route, in the document of the
// server's API.
func BodySchema(method, path string) (*Spec, *Schema, error) {
	spec, err := Load()
	if err != nil {
		return nil, nil, err
	}
	route := spec.Find(method, path)
	if route == nil || route.Body == nil {
		return nil, nil, fmt.Errorf("not a route with a body: %s %s", method, path)
	}
	return spec, spec.Resolve(route.Body.Schema), nil
}

// Resolve returns the schema s names, or s itself.
func (s *Spec) Resolve(schema *Schema) *Schema {
	for i := 0; schema != nil && schema.Ref != "" && i < maxRefs; i++ {
		schema = s.Schemas[schema.Ref]
	}
	return schema
}

// JSONBody tells whether r takes a JSON body.
func (r *Route) JSONBody() bool {
	return r.Body != nil && r.Body.Schema != nil && strings.HasPrefix(r.Body.ContentType, "application/json")
}

// HasBody tells whether method sends a body.
func HasBody(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

// maxRefs is the most references Resolve follows, against loops.
const maxRefs = 16

var (
	loadOnce sync.Once
	loaded   *Spec
	errLoad  error
)

// match tells whether a route's segments match a path's, and how many
// are literal.
func match(route, path []string) (int, bool) {
	if len(route) != len(path) {
		return 0, false
	}
	score := 0
	for i, seg := range route {
		switch {
		case seg == path[i]:
			score++
		case strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") && path[i] != "":
		default:
			return 0, false
		}
	}
	return score, true
}
