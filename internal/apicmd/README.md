# apicmd

What `bp api` knows of the API:
- an index of its routes and schemas;
- the JSON-with-comments templates of request bodies;
- their checks against the route's schema;
- the editor loop of `bp api ... -e`.

The index is built when first needed from the OpenAPI document the server's `pkg/api` embeds (`api.OpenAPIJSON`, since v1.5.0), at the version `go.mod` requires: moving `pkg/api` moves it, with nothing to regenerate or commit. The JSON is read through YAML nodes, which keep the order of routes and properties (about 25 ms).

## Usage

```go
spec, err := apicmd.Load()                 // the index of pkg/api's document, built once
route := spec.Find("POST", "/projects")    // {parameters} match any segment; literal segments win
text := spec.Template(loc, route)          // the body's template
problems := spec.Validate(loc, route.Body.Schema, value)
body, err := apicmd.Edit(ctx, apicmd.Editing{Template: text, Open: openEditor, Check: check, Locale: loc})
```

| Function / type                                                        | Does                                                                                                                                                                                                                                                                                                  |
|------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Load`                                                                 | The index of the OpenAPI document of `pkg/api` (`Spec.Module`: its version), built once                                                                                                                                                                                                               |
| `BodySchema`                                                           | The schema of the body of a route, to check one with `Spec.Validate`                                                                                                                                                                                                                                  |
| `Spec`, `Route`, `Parameter`, `Body`, `Response`, `Schema`, `Property` | The index: routes in the document's order, named schemas, properties in order                                                                                                                                                                                                                         |
| `Spec.Find`                                                            | The route of a method and a path (`/projects/0199...`), its query left out                                                                                                                                                                                                                            |
| `Spec.Resolve`                                                         | The schema a `Ref` names                                                                                                                                                                                                                                                                              |
| `Route.JSONBody`, `HasBody`                                            | Whether a route takes a JSON body; whether a method sends one                                                                                                                                                                                                                                         |
| `Spec.Template`                                                        | The route's header (summary, description, how to edit), then the body: each field with a comment (description, type, enum, limits, default, required); required fields first and filled in, optional ones commented out, read-only ones left out; nested objects expanded up to five levels           |
| `Spec.TemplateBody`                                                    | `Template`'s body alone, without its header (`bp api describe`)                                                                                                                                                                                                                                       |
| `Security*`, `Route.Security`                                          | The security scheme of a route (`none` for a public one), from its own `security` or the document's default                                                                                                                                                                                           |
| `Spec.Validate`                                                        | What is wrong in a decoded body, by field path (`owner.email: is required`, `members[1]: must be a string`): types, null, enum, lengths, bounds, items, `uuid`, `date` and `date-time` formats, patterns, required and unknown fields                                                                 |
| `Edit`, `Editing`, `ErrNothingToSend`                                  | Writes the template to a temporary file, opens the editor until the body parses (comments and trailing commas allowed, through hujson) and passes `Check`, writing the problems at the top of the file (`//! ` lines) each time; returns compact JSON. A file left without JSON is `ErrNothingToSend` |
| `ParseBody`                                                            | Reads a body already written, as `Edit` reads the editor's: JSON with comments, then `Check`; returns it, its problems, and whether it is empty                                                                                                                                                       |

## Dependencies

the server's `pkg/api` for the OpenAPI document, [yaml](https://github.com/yaml/go-yaml) to read it in order, [`i18n`](../i18n/README.md) for the template's and the problems' words, [hujson](https://github.com/tailscale/hujson) for JSON with comments, [google/uuid](https://github.com/google/uuid) for the `uuid` format.

## Configuration

None: the editor is the caller's (`bp api` uses [`editor`](../editor/README.md)).
