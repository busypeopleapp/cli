package api

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/apicmd"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
)

// RouteItem is a route of bp api routes, in the JSON modes.
type RouteItem struct {
	Method  string   `json:"method"`
	Path    string   `json:"path"`
	Summary string   `json:"summary,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	// Access is who may call it: public, user, workspace_member,
	// workspace_admin or instance_admin.
	Access string `json:"access"`
	// Scope is the scope an integration token needs, when one may.
	Scope string `json:"scope,omitempty"`
}

// Description is a route of bp api describe, in the JSON modes: the
// route, and the schemas its body and answers name.
type Description struct {
	apicmd.Route

	Access  string                    `json:"access"`
	Schemas map[string]*apicmd.Schema `json:"schemas,omitempty"`
}

const flagTag = "tag"

func routesCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "routes",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the routes of the API, with who may call them"),
		ArgsUsage: loc.Get("[filter...]"),
		Description: loc.Get(
			`Lists the routes of the API this bp knows: method, path, who may call them and what they do. The words given filter them: each must be in the method, the path or the summary (bp api routes post projects).`,
		),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagTag, Usage: loc.Get("only the routes of this `tag`, such as projects")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			spec, err := apicmd.Load()
			if err != nil {
				return err
			}
			tag := cmd.String(flagTag)
			words := cmd.Args().Slice()
			w := st.Printer.List(loc.Get("METHOD"), loc.Get("PATH"), loc.Get("ACCESS"), loc.Get("SUMMARY")).
				Empty(loc.Get("No route matches."))
			for _, r := range spec.Routes {
				if !callable(&r) || (tag != "" && !slices.Contains(r.Tags, tag)) || !matches(&r, words) {
					continue
				}
				item := RouteItem{
					Method:  r.Method,
					Path:    r.Path,
					Summary: r.Summary,
					Tags:    r.Tags,
					Access:  access(&r),
					Scope:   r.Scope,
				}
				if err = w.Add(item, r.Method, r.Path, accessText(st, &r), r.Summary); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagTag: completeTags}})
}

func describeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "describe",
		Aliases:   []string{"desc"},
		Usage:     loc.Get("Show a route: who may call it, its parameters, body and answers"),
		ArgsUsage: loc.Get("<method> <path>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 2 {
				return app.UsageError{
					Err: loc.Errorf("give a method and a path, such as bp api describe POST /projects"),
				}
			}
			spec, err := apicmd.Load()
			if err != nil {
				return err
			}
			method, path := strings.ToUpper(cmd.Args().First()), cmd.Args().Get(1)
			r := spec.Find(method, path)
			if r == nil || !callable(r) {
				return app.UsageError{
					Err: loc.Errorf("%s %s is not a route of the API: see bp api routes", method, path),
				}
			}
			raw := Description{Route: *r, Access: access(r), Schemas: referenced(spec, r)}
			return st.Printer.Markdown(ctx, raw, describe(st, spec, r))
		},
	}, complete.Spec{Args: []complete.Func{complete.Words(methods...), completePaths(st, anySession)}})
}

// describe writes the Markdown of a route.
func describe(st *app.State, spec *apicmd.Spec, r *apicmd.Route) string {
	loc := st.Locale
	var b strings.Builder
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(&b, format+"\n", args...) }
	line("# %s %s", r.Method, r.Path)
	line("")
	if r.Summary != "" {
		line("%s", r.Summary)
		line("")
	}
	if r.Description != "" && r.Description != r.Summary {
		line("%s", r.Description)
		line("")
	}
	line("- **%s** %s", loc.Get("Access:"), accessText(st, r))
	if r.Scope != "" {
		line("- **%s** `%s`", loc.Get("Integration scope:"), r.Scope)
	}
	if len(r.Tags) > 0 {
		line("- **%s** %s", loc.Get("Tags:"), strings.Join(r.Tags, ", "))
	}
	describeParameters(st, &b, r)
	describeBody(st, &b, spec, r)
	describeAnswers(st, &b, spec, r)
	return b.String()
}

// describeParameters writes the table of r's parameters, but the
// workspace header bp sets itself.
func describeParameters(st *app.State, b *strings.Builder, r *apicmd.Route) {
	loc := st.Locale
	params := slices.DeleteFunc(slices.Clone(r.Parameters), func(p apicmd.Parameter) bool {
		return strings.EqualFold(p.Name, "X-BusyPeople-Workspace")
	})
	if len(params) == 0 {
		return
	}
	_, _ = fmt.Fprintf(b, "\n## %s\n\n| %s | %s | %s | %s |\n|---|---|---|---|\n",
		loc.Get("Parameters"), loc.Get("Name"), loc.Get("In"), loc.Get("Type"), loc.Get("Description"))
	for _, p := range params {
		name := "`" + p.Name + "`"
		if p.Required {
			name += " " + loc.Get("(required)")
		}
		_, _ = fmt.Fprintf(b, "| %s | %s | %s | %s |\n", name, p.In, typeOf(p.Schema), cell(p.Description))
	}
}

// describeBody writes r's body: a JSON template, else a table of fields.
func describeBody(st *app.State, b *strings.Builder, spec *apicmd.Spec, r *apicmd.Route) {
	if r.Body == nil {
		return
	}
	_, _ = fmt.Fprintf(b, "\n## %s (%s)\n\n", st.Locale.Get("Body"), r.Body.ContentType)
	if r.JSONBody() {
		b.WriteString("```jsonc\n")
		b.WriteString(spec.TemplateBody(st.Locale, r.Body.Schema))
		b.WriteString("```\n")
	} else if s := spec.Resolve(r.Body.Schema); s != nil {
		fields(st, b, spec, s)
	}
}

// describeAnswers writes the table of r's answers, then the fields of
// its first successful answer that has some.
func describeAnswers(st *app.State, b *strings.Builder, spec *apicmd.Spec, r *apicmd.Route) {
	loc := st.Locale
	if len(r.Responses) == 0 {
		return
	}
	_, _ = fmt.Fprintf(
		b,
		"\n## %s\n\n| %s | %s |\n|---|---|\n",
		loc.Get("Answers"),
		loc.Get("Status"),
		loc.Get("Description"),
	)
	for _, res := range r.Responses {
		_, _ = fmt.Fprintf(b, "| %s | %s |\n", res.Status, cell(res.Description))
	}
	for _, res := range r.Responses {
		s := spec.Resolve(res.Schema)
		if !strings.HasPrefix(res.Status, "2") || s == nil || len(s.Properties) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(b, "\n### %s\n\n", loc.Get("%s answer", res.Status))
		fields(st, b, spec, s)
		return
	}
}

// fields writes the table of the properties of an object schema.
func fields(st *app.State, b *strings.Builder, spec *apicmd.Spec, s *apicmd.Schema) {
	loc := st.Locale
	_, _ = fmt.Fprintf(
		b,
		"| %s | %s | %s |\n|---|---|---|\n",
		loc.Get("Field"),
		loc.Get("Type"),
		loc.Get("Description"),
	)
	for _, p := range s.Properties {
		field := spec.Resolve(p.Schema)
		description := ""
		if field != nil {
			description = field.Description
		}
		_, _ = fmt.Fprintf(b, "| `%s` | %s | %s |\n", p.Name, typeOf(p.Schema), cell(description))
	}
}

// typeOf names the type of a schema: string (uuid), array of
// projectsProjectOutput...
func typeOf(s *apicmd.Schema) string {
	switch {
	case s == nil:
		return ""
	case s.Ref != "":
		return s.Ref
	case s.Type == "array":
		return "[]" + typeOf(s.Items)
	case s.Format != "":
		return s.Type + " (" + s.Format + ")"
	default:
		return s.Type
	}
}

// cell makes text fit a table cell: one line, no pipes.
func cell(text string) string {
	return strings.ReplaceAll(strings.Join(strings.Fields(text), " "), "|", `\|`)
}

// referenced returns the schemas r's body and answers name, and those
// they name in turn.
func referenced(spec *apicmd.Spec, r *apicmd.Route) map[string]*apicmd.Schema {
	out := map[string]*apicmd.Schema{}
	var walk func(s *apicmd.Schema)
	walk = func(s *apicmd.Schema) {
		if s == nil {
			return
		}
		if s.Ref != "" {
			if _, done := out[s.Ref]; done {
				return
			}
			named := spec.Schemas[s.Ref]
			out[s.Ref] = named
			walk(named)
			return
		}
		for _, p := range s.Properties {
			walk(p.Schema)
		}
		walk(s.Items)
		walk(s.Additional)
	}
	if r.Body != nil {
		walk(r.Body.Schema)
	}
	for _, res := range r.Responses {
		walk(res.Schema)
	}
	for _, p := range r.Parameters {
		walk(p.Schema)
	}
	return out
}

// callable tells whether bp calls r: not the managing service's routes.
func callable(r *apicmd.Route) bool {
	return r.Security != apicmd.SecurityService && !strings.HasPrefix(r.Path, "/saas/")
}

// matches tells whether each word is in r's method, path or summary.
func matches(r *apicmd.Route, words []string) bool {
	text := strings.ToLower(r.Method + " " + r.Path + " " + r.Summary)
	for _, w := range words {
		if !strings.Contains(text, strings.ToLower(w)) {
			return false
		}
	}
	return true
}

// access returns who may call r, for scripts.
func access(r *apicmd.Route) string {
	switch r.Security {
	case apicmd.SecurityNone:
		return "public"
	case apicmd.SecurityUser:
		return "user"
	case apicmd.SecurityWorkspaceAdmin:
		return "workspace_admin"
	case apicmd.SecurityInstanceAdmin:
		return "instance_admin"
	default:
		return "workspace_member"
	}
}

// accessText says who may call r.
func accessText(st *app.State, r *apicmd.Route) string {
	loc := st.Locale
	switch access(r) {
	case "public":
		return loc.Get("anyone")
	case "user":
		return loc.Get("any user")
	case "workspace_admin":
		return loc.Get("workspace admins")
	case "instance_admin":
		return loc.Get("instance admins")
	default:
		return loc.Get("workspace members")
	}
}

// completeTags completes the tags of the routes, with their number.
func completeTags(context.Context, *cli.Command) ([]complete.Value, error) {
	spec, err := apicmd.Load()
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, r := range spec.Routes {
		if callable(&r) {
			for _, t := range r.Tags {
				counts[t]++
			}
		}
	}
	tags := make([]string, 0, len(counts))
	for t := range counts {
		tags = append(tags, t)
	}
	slices.Sort(tags)
	values := make([]complete.Value, len(tags))
	for i, t := range tags {
		values[i] = complete.Value{Value: t, Description: strconv.Itoa(counts[t])}
	}
	return values, nil
}
