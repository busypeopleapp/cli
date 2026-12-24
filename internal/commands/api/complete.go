package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"

	bpapi "busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/apicmd"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/session"
)

// maxItems is how many items of a collection complete its paths: the
// shells filter what they get, but don't page through it.
const maxItems = 20

// session kinds of the completion.
type sessionKind int

const (
	// anySession completes every route, without real values (describe).
	anySession sessionKind = iota
	workspaceSession
	adminSession
)

// completeCall returns the completion of bp api workspace or admin.
func completeCall(st *app.State, admin bool) complete.Spec {
	kind := workspaceSession
	if admin {
		kind = adminSession
	}
	return complete.Spec{
		Args: []complete.Func{completeFirst(kind), completePaths(st, kind)},
		Flags: map[string]complete.Func{
			flagQuery: completeQuery,
			flagField: completeFields,
		},
	}
}

// completeFirst completes the first argument: a method, or the path of a
// GET.
func completeFirst(kind sessionKind) complete.Func {
	return func(context.Context, *cli.Command) ([]complete.Value, error) {
		spec, err := apicmd.Load()
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, 0, len(methods)+len(spec.Routes))
		for _, m := range methods {
			values = append(values, complete.Value{Value: m})
		}
		for i := range spec.Routes {
			if r := &spec.Routes[i]; r.Method == http.MethodGet && fits(r, kind) {
				values = append(values, complete.Value{Value: r.Path, Description: r.Summary})
			}
		}
		return values, nil
	}
}

// completePaths completes the paths of the method given first: each
// route's path as the API writes it (/projects/{id}/tasks), then, for the
// call commands, the same paths with the real ids of their first
// parameter (/projects/0199.../tasks) when the API lists them.
func completePaths(st *app.State, kind sessionKind) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		spec, err := apicmd.Load()
		if err != nil {
			return nil, err
		}
		method := strings.ToUpper(cmd.Args().First())
		var routes []*apicmd.Route
		for i := range spec.Routes {
			if r := &spec.Routes[i]; r.Method == method && fits(r, kind) {
				routes = append(routes, r)
			}
		}
		values := make([]complete.Value, 0, len(routes))
		for _, r := range routes {
			values = append(values, complete.Value{Value: r.Path, Description: r.Summary})
		}
		if kind == anySession {
			return values, nil
		}
		items := (&lister{st: st, admin: kind == adminSession, spec: spec}).collections(ctx, routes)
		for _, r := range routes {
			prefix, rest, ok := splitFirstParam(r.Path)
			if !ok {
				continue
			}
			for _, item := range items[prefix] {
				values = append(values, complete.Value{
					Value:       prefix + "/" + item.Value + rest,
					Description: item.Description + " · " + r.Summary,
				})
			}
		}
		return values, nil
	}
}

// completeQuery completes -Q with the query parameters of the route.
func completeQuery(_ context.Context, cmd *cli.Command) ([]complete.Value, error) {
	_, r := routeOf(cmd)
	if r == nil {
		return nil, nil
	}
	var values []complete.Value
	for _, p := range r.Parameters {
		if p.In == "query" {
			values = append(
				values,
				complete.Value{Value: p.Name + "=", Description: typeOf(p.Schema) + ". " + p.Description},
			)
		}
	}
	return values, nil
}

// completeFields completes -f with the fields of the route's body:
// key= for strings, key:= for the other types.
func completeFields(_ context.Context, cmd *cli.Command) ([]complete.Value, error) {
	spec, r := routeOf(cmd)
	if r == nil || !r.JSONBody() {
		return nil, nil
	}
	body := spec.Resolve(r.Body.Schema)
	if body == nil {
		return nil, nil
	}
	values := make([]complete.Value, 0, len(body.Properties))
	for _, p := range body.Properties {
		field := spec.Resolve(p.Schema)
		if field == nil || field.ReadOnly {
			continue
		}
		suffix := ":="
		if field.Type == "string" {
			suffix = "="
		}
		values = append(
			values,
			complete.Value{Value: p.Name + suffix, Description: typeOf(p.Schema) + ". " + field.Description},
		)
	}
	return values, nil
}

// routeOf returns the route of the method and path given so far.
func routeOf(cmd *cli.Command) (*apicmd.Spec, *apicmd.Route) {
	spec, err := apicmd.Load()
	if err != nil {
		return nil, nil
	}
	// The flags after the path stay among the arguments while completing.
	args := cmd.Args().Slice()
	switch {
	case len(args) > 0 && strings.HasPrefix(args[0], "/"):
		return spec, spec.Find(http.MethodGet, args[0])
	case len(args) > 1:
		return spec, spec.Find(strings.ToUpper(args[0]), args[1])
	default:
		return nil, nil
	}
}

// fits tells whether r completes for kind: bp api admin calls what needs
// no workspace, bp api workspace what an instance admin doesn't need.
func fits(r *apicmd.Route, kind sessionKind) bool {
	if !callable(r) {
		return false
	}
	switch kind {
	case adminSession:
		return r.Security == apicmd.SecurityNone || r.Security == apicmd.SecurityUser ||
			r.Security == apicmd.SecurityInstanceAdmin
	case workspaceSession:
		return r.Security != apicmd.SecurityInstanceAdmin
	case anySession:
		return true
	}
	return true
}

// splitFirstParam splits a path at its first {parameter}: /projects and
// /tasks for /projects/{id}/tasks.
func splitFirstParam(path string) (string, string, bool) {
	start := strings.Index(path, "/{")
	if start < 0 {
		return "", "", false
	}
	end := strings.Index(path[start:], "}")
	if end < 0 {
		return "", "", false
	}
	return path[:start], path[start+end+1:], true
}

// lister fetches the items of the collections paths start with, through
// the completion cache.
type lister struct {
	st    *app.State
	admin bool
	spec  *apicmd.Spec

	once   sync.Once
	client *bpapi.ClientWithResponses
	err    error
}

// collections returns the items of the collections the routes' first
// parameter names, by collection (/projects): those whose GET answers a
// list of objects with an id. Nothing without a session.
func (l *lister) collections(ctx context.Context, routes []*apicmd.Route) map[string][]complete.Value {
	host, ok := l.host()
	if !ok {
		return nil
	}
	wanted := map[string]bool{}
	for _, r := range routes {
		if prefix, _, found := splitFirstParam(r.Path); found && l.listable(prefix) {
			wanted[prefix] = true
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	out := map[string][]complete.Value{}
	for prefix := range wanted {
		wg.Go(func() {
			values, err := l.st.Cache.Load(
				ctx,
				host,
				"api "+prefix,
				func(ctx context.Context) ([]complete.Value, error) {
					return l.fetch(ctx, prefix)
				},
			)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			out[prefix] = values
		})
	}
	wg.Wait()
	return out
}

// host returns the host whose session the completion uses, read from
// workspaces.toml only: the cache's key.
func (l *lister) host() (string, bool) {
	var ws *session.Workspace
	var err error
	if l.admin && l.st.Workspace == "" {
		_, ws, err = l.st.FindAdmin()
	} else {
		_, ws, err = l.st.FindWorkspace("")
	}
	if err != nil || ws.Admin != l.admin {
		return "", false
	}
	return ws.Host, true
}

// listable tells whether GET prefix answers a list of objects with an id.
func (l *lister) listable(prefix string) bool {
	r := l.spec.Find(http.MethodGet, prefix)
	if r == nil || r.Path != prefix {
		return false
	}
	for _, res := range r.Responses {
		s := l.spec.Resolve(res.Schema)
		if res.Status != "200" || s == nil {
			continue
		}
		for _, p := range s.Properties {
			if p.Name != "list" {
				continue
			}
			item := l.spec.Resolve(l.spec.Resolve(p.Schema).Items)
			for _, q := range item.Properties {
				if q.Name == "id" {
					return true
				}
			}
		}
	}
	return false
}

// fetch gets the first items of a collection: their id, described by
// their name, title or email.
func (l *lister) fetch(ctx context.Context, prefix string) ([]complete.Value, error) {
	l.once.Do(func() {
		if l.admin {
			_, l.client, l.err = l.st.AdminSession(ctx)
		} else {
			_, l.client, l.err = l.st.Session(ctx, "")
		}
	})
	if l.err != nil {
		return nil, l.err
	}
	req, err := session.Request(ctx, l.client, http.MethodGet, prefix, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", paging.Range(0, maxItems))
	res, err := l.st.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusPartialContent {
		return nil, &bpapi.APIError{Status: res.StatusCode}
	}
	var list struct {
		List []map[string]any `json:"list"`
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&list); err != nil {
		return nil, err
	}
	values := make([]complete.Value, 0, len(list.List))
	for _, item := range list.List {
		id, _ := item["id"].(string)
		if id == "" {
			continue
		}
		label := ""
		for _, key := range []string{"name", "title", "email", "slug"} {
			if s, ok := item[key].(string); ok && s != "" {
				label = s
				break
			}
		}
		values = append(values, complete.Value{Value: id, Description: label})
	}
	return values, nil
}
