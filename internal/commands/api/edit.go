package api

import (
	"context"
	"errors"

	"busypeople.tech/cli/internal/apicmd"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/editor"
)

// errNothingSent stops bp api when the edited body was left empty.
var errNothingSent = errors.New("nothing sent")

// editBody has the user write the call's body in the editor, from the
// template of its route, until it matches the route's schema.
func editBody(ctx context.Context, st *app.State, c *call) ([]byte, error) {
	loc := st.Locale
	spec, err := apicmd.Load()
	if err != nil {
		return nil, err
	}
	route := spec.Find(c.method, c.path)
	editing := apicmd.Editing{Locale: loc}
	switch {
	case route == nil:
		editing.Template = loc.Get(
			"// %s %s is not a route of the API this bp knows: write its body as JSON.\n",
			c.method, c.path,
		) + "{\n}\n"
	case route.Body == nil:
		return nil, app.UsageError{Err: loc.Errorf("%s %s takes no body", route.Method, route.Path)}
	case !route.JSONBody():
		return nil, app.UsageError{Err: loc.Errorf(
			"%s %s takes %s, not JSON: give it with -d", route.Method, route.Path, route.Body.ContentType,
		)}
	default:
		editing.Template = spec.Template(loc, route)
		editing.Check = func(value any) []string { return spec.Validate(loc, route.Body.Schema, value) }
	}
	line, _ := editor.Find(st.Config.Editor, st.Getenv)
	editing.Open = func(ctx context.Context, path string) error {
		return editor.Run(ctx, line, path, st.Stdin, st.Stdout, st.Stderr)
	}
	body, err := apicmd.Edit(ctx, editing)
	switch {
	case errors.Is(err, apicmd.ErrNothingToSend):
		return nil, errNothingSent
	case errors.Is(err, editor.ErrNoEditor):
		return nil, loc.Errorf("no editor %s: set $EDITOR, or the editor preference", line)
	case err != nil:
		return nil, err
	}
	return body, nil
}
