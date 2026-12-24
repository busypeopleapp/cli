// Package upload sends files of this computer, or stdin, to the workspace:
// for its files (bp files upload), or for a message (bp messages send).
package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
	"busypeople.tech/cli/internal/session"
)

// Local is a file of this computer to upload.
type Local struct {
	Path string
	Name string
	Mime string
	Size int64
	// Background makes it a background of calls.
	Background bool
	// Sealed is what is sent in place of the file, for a private chat: its
	// content encrypted. The server is not told its name nor its type.
	Sealed []byte
}

// Read reads what the server wants to know of the files at paths, -
// for stdin, the only one uploaded as name when it isn't empty: every file
// is checked before the first is sent. clean removes the copy of stdin.
func Read(ctx context.Context, st *app.State, paths []string, name string) ([]Local, func(), error) {
	kept := ""
	clean := func() {
		if kept != "" {
			_ = os.Remove(kept)
		}
	}
	if name != "" && len(paths) > 1 {
		return nil, clean, app.UsageError{Err: st.Locale.Errorf("--name names one file, not %d", len(paths))}
	}
	locals := make([]Local, len(paths))
	for i, path := range paths {
		stdin := path == richtext.Stdin
		if stdin && kept != "" {
			return nil, clean, app.UsageError{Err: st.Locale.Errorf("- (stdin) is given twice")}
		}
		if stdin {
			var err error
			if kept, err = keepStdin(ctx, st); err != nil {
				return nil, clean, err
			}
			path = kept
		}
		l, err := localFile(st, path, name)
		if err != nil {
			return nil, clean, err
		}
		if stdin && name == "" {
			l.Name = "stdin" + extensions[l.Mime]
		}
		locals[i] = l
	}
	return locals, clean, nil
}

// Send registers l, for the chat chat when it isn't nil, then sends its
// content, its progress shown under label. A file whose content doesn't
// make it is deleted. r is on a session for transfers
// (app.State.TransferSession).
func Send(
	ctx context.Context,
	st *app.State,
	ws *session.Workspace,
	r *refs.Resolver,
	l Local,
	chat *uuid.UUID,
	label string,
) (*api.FilesFileOutput, error) {
	in, size, err := content(st, l)
	if err != nil {
		return nil, err
	}
	defer func() { _ = in.Close() }()
	input := api.FilesPostInput{Name: l.Name, MimeType: l.Mime, Size: size, Chat: chat}
	if l.Sealed != nil {
		input.Name, input.MimeType = private.SealedName, private.SealedType
	}
	if l.Background {
		input.Background = &l.Background
	}
	registered, err := r.Client().FilesPostWithResponse(ctx,
		&api.FilesPostParams{XBusypeopleWorkspace: r.Workspace()},
		input)
	if err != nil {
		return nil, refused(st, ws, l, err)
	}
	id := registered.JSON201.Id
	progress := st.Printer.Progress(label, size)
	defer progress.Done()
	res, err := r.Client().FilesIdContentPutWithResponse(ctx, id,
		&api.FilesIdContentPutParams{XBusypeopleWorkspace: r.Workspace()},
		func(_ context.Context, req *http.Request) error {
			req.Header.Set("Content-Type", binary)
			req.ContentLength = size
			req.Body = http.NoBody
			if size > 0 {
				req.Body = io.NopCloser(io.TeeReader(in, progress))
			}
			return nil
		})
	if err != nil {
		Discard(ctx, r, id)
		return nil, refused(st, ws, l, err)
	}
	return res.JSON200, nil
}

// Discard deletes files uploaded for nothing, in the time it has of its
// own: ctx may be what ended.
func Discard(ctx context.Context, r *refs.Resolver, ids ...uuid.UUID) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	for _, id := range ids {
		_, _ = r.Client().FilesIdDeleteWithResponse(cleanup, id,
			&api.FilesIdDeleteParams{XBusypeopleWorkspace: r.Workspace()})
	}
}

// MaxAvatar is the most bytes of the profile picture of a member.
const MaxAvatar = 5 << 20

// Body makes data, a picture, the body of a request that takes one.
func Body(data []byte) api.RequestEditorFn {
	return func(_ context.Context, req *http.Request) error {
		req.Header.Set("Content-Type", http.DetectContentType(data))
		req.ContentLength = int64(len(data))
		req.Body = io.NopCloser(bytes.NewReader(data))
		return nil
	}
}

// Picture reads the picture at path (- for stdin), of most bytes at most:
// for the routes whose body is the picture itself.
func Picture(st *app.State, path string, most int64) ([]byte, error) {
	loc := st.Locale
	in := st.Stdin
	if path != "-" {
		f, err := os.Open(filepath.Clean(path))
		if err != nil {
			return nil, app.UsageError{Err: loc.Errorf("can't read %s: %v", path, err)}
		}
		defer func() { _ = f.Close() }()
		in = f
	}
	data, err := io.ReadAll(io.LimitReader(in, most+1))
	switch {
	case err != nil:
		return nil, app.UsageError{Err: loc.Errorf("can't read %s: %v", path, err)}
	case int64(len(data)) > most:
		return nil, app.UsageError{Err: loc.Errorf("%s is too large: %s at most", path, blocks.Size(loc, most))}
	case !strings.HasPrefix(http.DetectContentType(data), "image/"):
		return nil, app.UsageError{Err: loc.Errorf("%s is not a picture", path)}
	}
	return data, nil
}

// Error is the error err of the transfer of the file name: what to
// do when it stalled, the API's own otherwise.
func Error(st *app.State, ws *session.Workspace, name string, err error) error {
	if errors.Is(err, session.ErrStalled) {
		return st.Locale.Errorf(
			"%s: nothing moved for %s, so the transfer was stopped: try again, or give more time with --timeout",
			name, st.Timeout,
		)
	}
	return st.APIError(ws, err)
}

// content is what to send of l, and its size.
func content(st *app.State, l Local) (io.ReadCloser, int64, error) {
	if l.Sealed != nil {
		return io.NopCloser(bytes.NewReader(l.Sealed)), int64(len(l.Sealed)), nil
	}
	in, err := os.Open(l.Path)
	if err != nil {
		return nil, 0, st.Locale.Errorf("can't read %s: %v", l.Path, err)
	}
	return in, l.Size, nil
}

// binary is the media type of bytes of an unknown kind.
const binary = "application/octet-stream"

// sniffed is how many bytes tell the kind of a file.
const sniffed = 512

// cleanupTimeout bounds the deletion of a file that is of no use.
const cleanupTimeout = 5 * time.Second

// extensions are those of the kinds of data mediaType tells from their
// bytes, to name stdin.
var extensions = map[string]string{
	"text/plain": ".txt", "text/xml": ".xml", "application/pdf": ".pdf", "application/zip": ".zip",
	"application/x-gzip": ".gz", "image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif",
	"image/webp": ".webp", "audio/mpeg": ".mp3", "audio/wave": ".wav", "video/mp4": ".mp4", "video/webm": ".webm",
}

// keepStdin copies stdin to a temporary file, since the server wants the
// size first, and returns its path; the caller removes it. No data is a
// usage error.
func keepStdin(ctx context.Context, st *app.State) (string, error) {
	loc := st.Locale
	kept, err := os.CreateTemp("", "bp-upload-*")
	if err != nil {
		return "", loc.Errorf("can't keep stdin to upload it: %v", err)
	}
	n, err := io.Copy(kept, st.Stdin)
	if errClose := kept.Close(); err == nil {
		err = errClose
	}
	switch {
	case ctx.Err() != nil:
		err = ctx.Err() // Interrupted: what came is only a part.
	case err != nil:
		err = loc.Errorf("can't keep stdin to upload it: %v", err)
	case n == 0:
		err = app.UsageError{Err: loc.Errorf("nothing to upload: give the path of a file, or pipe data to it")}
	default:
		return kept.Name(), nil
	}
	_ = os.Remove(kept.Name())
	return "", err
}

// localFile reads what the server wants to know of the file at path,
// uploaded as name, its own when empty.
func localFile(st *app.State, path, name string) (Local, error) {
	loc := st.Locale
	info, err := os.Stat(path)
	if err != nil {
		return Local{}, app.UsageError{Err: loc.Errorf("can't read %s: %v", path, err)}
	}
	if !info.Mode().IsRegular() {
		return Local{}, app.UsageError{Err: loc.Errorf("%s is not a file", path)}
	}
	if name == "" {
		name = info.Name()
	}
	kind, err := mediaType(path, name)
	if err != nil {
		return Local{}, app.UsageError{Err: loc.Errorf("can't read %s: %v", path, err)}
	}
	return Local{Path: path, Name: name, Mime: kind, Size: info.Size()}, nil
}

// mediaType is the media type of the file at path: that of the extension
// of name, else what its first bytes look like.
func mediaType(path, name string) (string, error) {
	in, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the file.
	}
	defer func() { _ = in.Close() }()
	kind := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if kind == "" {
		head := make([]byte, sniffed)
		n, errRead := io.ReadFull(in, head)
		if errRead != nil && !errors.Is(errRead, io.EOF) && !errors.Is(errRead, io.ErrUnexpectedEOF) {
			return "", errRead //nolint:wrapcheck // The caller names the file.
		}
		kind = http.DetectContentType(head[:n])
	}
	if kind, _, err = mime.ParseMediaType(kind); err != nil {
		return binary, nil
	}
	return kind, nil
}

// refused is the error err of the upload of l, naming the file the server
// refused.
func refused(st *app.State, ws *session.Workspace, l Local, err error) error {
	loc := st.Locale
	apiErr, ok := errors.AsType[*api.APIError](err)
	if !ok {
		return Error(st, ws, l.Name, err)
	}
	code := exitcode.ForStatus(apiErr.Status)
	switch apiErr.Status {
	case http.StatusRequestEntityTooLarge:
		return exitcode.New(code, loc.Errorf("%s is larger than the instance accepts", l.Name))
	case http.StatusUnsupportedMediaType:
		return exitcode.New(code, loc.Errorf("the instance doesn't accept %s: its type is %s", l.Name, l.Mime))
	case http.StatusUnauthorized:
		return st.APIError(ws, err)
	default:
		return exitcode.New(code, loc.Errorf("can't upload %s: %w", l.Name, err))
	}
}
