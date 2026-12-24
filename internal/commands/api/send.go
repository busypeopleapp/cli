package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"

	bpapi "busypeople.tech/server/pkg/api"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/session"
)

// maxAnswer is the most of an answer bp api reads to print it; -o
// writes answers of any size.
const maxAnswer = 64 << 20

// page is one page of a list route.
type page struct {
	List []json.RawMessage `json:"list"`
}

// run sends c with the workspace's session, or the admin session.
func run(ctx context.Context, st *app.State, c *call, admin bool) error {
	var ws *session.Workspace
	var client *bpapi.ClientWithResponses
	var err error
	if admin {
		ws, client, err = st.AdminSession(ctx)
	} else {
		ws, client, err = st.Session(ctx, "")
		if err == nil && ws.Admin {
			err = app.UsageError{Err: st.Locale.Errorf("%s is an instance's administration: use bp api admin", ws.Host)}
		}
	}
	if err != nil {
		return err
	}
	if c.edit {
		if c.body, err = editBody(ctx, st, c); errors.Is(err, errNothingSent) {
			return st.Printer.Message(nil, st.Locale.Get("The body was empty: nothing sent"))
		} else if err != nil {
			return err
		}
		if c.headers.Get("Content-Type") == "" {
			c.headers.Set("Content-Type", "application/json")
		}
	}
	s := &sender{st: st, ws: ws, client: client, call: c}
	if c.paginate {
		return s.paginate(ctx)
	}
	return s.once(ctx)
}

// sender sends a call.
type sender struct {
	st     *app.State
	ws     *session.Workspace
	client *bpapi.ClientWithResponses
	call   *call
}

// once sends the call, and prints or saves its answer.
func (s *sender) once(ctx context.Context) error {
	res, err := s.send(ctx, "")
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if s.call.output != "" && ok(res.StatusCode) {
		return s.save(res)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return s.st.Locale.Errorf("failed to read the answer: %s", err)
	}
	if err = s.print(data); err != nil {
		return err
	}
	return s.status(res)
}

// paginate sends the call for each page of the list, from the first, and
// prints the items: one {"list": [...]}, or one item per line with
// --jsonl as each page arrives.
func (s *sender) paginate(ctx context.Context) error {
	lines := s.st.Printer.Mode() == output.JSONL && !s.call.raw && s.call.output == ""
	var items []json.RawMessage
	var failed *http.Response
	err := paging.Fetch(ctx, paging.Options{All: true},
		func(ctx context.Context, rangeHeader string) (paging.Page[json.RawMessage], error) {
			res, err := s.send(ctx, rangeHeader)
			if err != nil {
				return paging.Page[json.RawMessage]{}, err
			}
			defer func() { _ = res.Body.Close() }()
			data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
			if err != nil {
				return paging.Page[json.RawMessage]{}, s.st.Locale.Errorf("failed to read the answer: %s", err)
			}
			if !ok(res.StatusCode) {
				failed = res
				return paging.Page[json.RawMessage]{}, s.print(data)
			}
			var p page
			if err = json.Unmarshal(data, &p); err != nil || p.List == nil {
				return paging.Page[json.RawMessage]{}, s.st.Locale.Errorf(
					"%s is not a list: --paginate needs an answer with a list",
					s.call.path,
				)
			}
			return paging.Page[json.RawMessage]{Items: p.List, ContentRange: res.Header.Get("Content-Range")}, nil
		},
		func(item json.RawMessage) error {
			if lines {
				return s.st.Printer.Document(item)
			}
			items = append(items, item)
			return nil
		},
	)
	if err != nil {
		return err
	}
	if failed != nil {
		return s.status(failed)
	}
	if lines {
		return nil
	}
	if items == nil {
		items = []json.RawMessage{}
	}
	data, err := json.Marshal(page{List: items})
	if err != nil {
		return fmt.Errorf("failed to merge the pages: %w", err)
	}
	if s.call.output != "" {
		return s.write(bytes.NewReader(data))
	}
	return s.print(data)
}

// send sends the call, with rangeHeader when not empty.
func (s *sender) send(ctx context.Context, rangeHeader string) (*http.Response, error) {
	var reader io.Reader
	if s.call.body != nil {
		reader = bytes.NewReader(s.call.body)
	}
	req, err := session.Request(ctx, s.client, s.call.method, s.call.path, reader)
	if err != nil {
		return nil, err
	}
	maps.Copy(req.Header, s.call.headers)
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	res, err := s.st.HTTP.Do(req)
	if err != nil {
		return nil, s.st.Locale.Errorf("failed to reach %s: %s", s.ws.APIURL, err)
	}
	return res, nil
}

// print prints an answer: JSON through the printer, anything else (and
// everything with --raw) as is.
func (s *sender) print(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if !s.call.raw {
		err := s.st.Printer.Document(data)
		if !errors.Is(err, output.ErrNotJSON) {
			return err //nolint:wrapcheck // The printer's errors say what failed.
		}
	}
	return s.st.Printer.Bytes(data)
}

// save writes the answer's body to the -o file.
func (s *sender) save(res *http.Response) error {
	if err := s.write(res.Body); err != nil {
		return err
	}
	return s.status(res)
}

// write writes r to the -o file, replacing it.
func (s *sender) write(r io.Reader) error {
	loc := s.st.Locale
	name := s.call.output
	f, err := os.Create(filepath.Clean(name))
	if err != nil {
		return loc.Errorf("failed to create %s: %s", name, err)
	}
	n, err := io.Copy(f, r)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return loc.Errorf("failed to write %s: %s", name, err)
	}
	return s.st.Printer.Message(
		nil,
		loc.GetN("%[2]s: %[1]d byte written", "%[2]s: %[1]d bytes written", int(n), n, name),
	)
}

// status tells the answer's status: on stderr when it is a success, as
// the error and exit code of bp otherwise.
func (s *sender) status(res *http.Response) error {
	if ok(res.StatusCode) {
		return s.st.Printer.Message(nil, res.Status)
	}
	return exitcode.New(exitcode.ForStatus(res.StatusCode), s.st.Locale.Errorf("the server answered %s", res.Status))
}

// ok tells whether status is a success.
func ok(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}
