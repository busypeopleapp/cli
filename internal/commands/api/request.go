package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/apicmd"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/output"
)

// call is a request bp api sends, and what to do with its answer.
type call struct {
	method   string
	path     string
	body     []byte
	headers  http.Header
	paginate bool
	raw      bool
	output   string
	// edit writes the body in the editor.
	edit bool
}

// methods are the methods bp api sends.
var methods = []string{
	http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
	http.MethodHead, http.MethodOptions,
}

// parse reads the call of the command line.
func parse(st *app.State, cmd *cli.Command) (*call, error) {
	loc := st.Locale
	args := cmd.Args().Slice()
	c := &call{
		headers:  http.Header{},
		paginate: cmd.Bool(flagPaginate),
		raw:      cmd.Bool(flagRaw),
		output:   cmd.String(flagOutput),
		edit:     cmd.Bool(flagEditor),
	}
	var err error
	if c.body, err = body(st, cmd); err != nil {
		return nil, err
	}
	switch len(args) {
	case 1:
		c.method, c.path = http.MethodGet, args[0]
		if c.body != nil || c.edit {
			c.method = http.MethodPost
		}
	case 2:
		c.method, c.path = strings.ToUpper(args[0]), args[1]
	default:
		return nil, app.UsageError{Err: loc.Errorf("give a method and a path, such as bp api ws GET /projects")}
	}
	if err = check(st, c); err != nil {
		return nil, err
	}
	if c.path, err = path(st, c.path, cmd.StringSlice(flagQuery)); err != nil {
		return nil, err
	}
	for _, h := range cmd.StringSlice(flagHeader) {
		key, value, ok := strings.Cut(h, ":")
		if !ok || strings.TrimSpace(key) == "" {
			return nil, app.UsageError{Err: loc.Errorf("the header %s is not Key: value", h)}
		}
		c.headers.Add(strings.TrimSpace(key), strings.TrimSpace(value))
	}
	if c.body != nil && c.headers.Get("Content-Type") == "" {
		c.headers.Set("Content-Type", "application/json")
	}
	return c, nil
}

// check refuses the calls bp api doesn't send: an unknown method, a body
// where there is none, the editor outside the interactive mode...
func check(st *app.State, c *call) error {
	loc := st.Locale
	switch {
	case !slices.Contains(methods, c.method):
		return app.UsageError{Err: loc.Errorf("%s is not a method: use %s", c.method, strings.Join(methods, ", "))}
	case !apicmd.HasBody(c.method) && (c.body != nil || c.edit):
		return app.UsageError{Err: loc.Errorf("%s sends no body: give the parameters with -Q", c.method)}
	case c.edit && c.body != nil:
		return app.UsageError{Err: loc.Errorf("give the body with -e, -d or -f, one of them")}
	case c.edit && st.Printer.Mode() != output.Interactive:
		return app.UsageError{
			Err: loc.Errorf("-e opens the editor: run it in a terminal, without -n, --json or --jsonl"),
		}
	case c.paginate && c.method != http.MethodGet:
		return app.UsageError{Err: loc.Errorf("--paginate follows the pages of a GET")}
	default:
		return nil
	}
}

// path checks the path the user gave, and adds the -Q parameters to its
// query.
func path(st *app.State, raw string, query []string) (string, error) {
	loc := st.Locale
	if !strings.HasPrefix(raw, "/") {
		return "", app.UsageError{Err: loc.Errorf("the path %s must start with /, such as /projects", raw)}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", app.UsageError{Err: loc.Errorf("the path %s is not valid: %s", raw, err)}
	}
	if u.Path == "/saas" || strings.HasPrefix(u.Path, "/saas/") {
		return "", app.UsageError{Err: loc.Errorf("bp api doesn't call the /saas routes, made for a managing service")}
	}
	values := u.Query()
	for _, q := range query {
		key, value, ok := strings.Cut(q, "=")
		if !ok || key == "" {
			return "", app.UsageError{Err: loc.Errorf("the query parameter %s is not key=value", q)}
		}
		values.Add(key, value)
	}
	u.RawQuery = values.Encode()
	return u.RequestURI(), nil
}

// body returns the request's body: -d, or the -f fields; nil without
// either.
func body(st *app.State, cmd *cli.Command) ([]byte, error) {
	loc := st.Locale
	data, fields := cmd.String(flagData), cmd.StringSlice(flagField)
	switch {
	case data != "" && len(fields) > 0:
		return nil, app.UsageError{Err: loc.Errorf("give the body with -d or with -f, not both")}
	case len(fields) > 0:
		return fieldsBody(st, fields)
	case data == "":
		return nil, nil
	}
	var content []byte
	var err error
	switch {
	case data == "-":
		content, err = io.ReadAll(st.Stdin)
	case strings.HasPrefix(data, "@"):
		content, err = os.ReadFile(data[1:])
	default:
		content = []byte(data)
	}
	if err != nil {
		return nil, loc.Errorf("failed to read the body: %s", err)
	}
	if !json.Valid(content) {
		return nil, app.UsageError{Err: loc.Errorf("the body is not valid JSON")}
	}
	return content, nil
}

// fieldsBody builds a JSON object of -f fields.
func fieldsBody(st *app.State, fields []string) ([]byte, error) {
	loc := st.Locale
	root := map[string]any{}
	for _, f := range fields {
		key, value, ok := strings.Cut(f, "=")
		if !ok || key == "" || key == ":" {
			return nil, app.UsageError{Err: loc.Errorf("the field %s is not key=value or key:=JSON", f)}
		}
		var v any = value
		if name, isJSON := strings.CutSuffix(key, ":"); isJSON {
			key = name
			var decoded any
			decoder := json.NewDecoder(strings.NewReader(value))
			decoder.UseNumber()
			if err := decoder.Decode(&decoded); err != nil || decoder.More() {
				return nil, app.UsageError{
					Err: loc.Errorf("the value of %s is not JSON: quote a string as key=value", key),
				}
			}
			v = decoded
		}
		if !set(root, strings.Split(key, "."), v) {
			return nil, app.UsageError{Err: loc.Errorf("the field %s clashes with another one", key)}
		}
	}
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(root); err != nil {
		return nil, loc.Errorf("failed to encode the body: %s", err)
	}
	return bytes.TrimSpace(b.Bytes()), nil
}

// set sets the value at the path of keys in obj, making the objects on
// the way; false when a value is already there, or a key is empty.
func set(obj map[string]any, keys []string, value any) bool {
	key := keys[0]
	if key == "" {
		return false
	}
	if len(keys) == 1 {
		if _, taken := obj[key]; taken {
			return false
		}
		obj[key] = value
		return true
	}
	child, ok := obj[key].(map[string]any)
	if !ok {
		if _, taken := obj[key]; taken {
			return false
		}
		child = map[string]any{}
		obj[key] = child
	}
	return set(child, keys[1:], value)
}
