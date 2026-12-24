package refs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/config"
	"busypeople.tech/cli/internal/images"
	"busypeople.tech/cli/internal/output"
)

// FilePrefix starts the URL of a workspace's file in rich Markdown:
// x-busypeople:file:<host>:<workspace id>:<file id>.
const FilePrefix = "x-busypeople:file:"

// ShortFilePrefix starts the short link of a file, which the server reads
// in the Markdown it is given: file:<file id>.
const ShortFilePrefix = "file:"

// MaxPicture is the largest original bp downloads to show it, when the
// file has no rendition: 20 MiB.
const MaxPicture = 20 << 20

// ErrNotPicture is a file bp can't show as a picture.
var ErrNotPicture = errors.New("not a picture bp can show")

// PicturePrefixes are the prefixes of the pictures a page's Markdown
// draws (output.Printer.MarkdownPictures): its files, Mermaid diagrams and
// math blocks.
var PicturePrefixes = []string{FilePrefix, output.DiagramPrefix, output.MathPrefix}

// Picture fetches the picture of a file of the workspace, named by its
// x-busypeople:file: URL or its id: the narrowest thumbnail at least width
// pixels wide, the widest one when none is, the file itself when it has
// none (up to MaxPicture). Thumbnails never change: they are kept in the
// cache folder (images/), and read from there next time.
func (r *Resolver) Picture(ctx context.Context, ref string, width int) (image.Image, error) {
	if source, ok := strings.CutPrefix(ref, output.DiagramPrefix); ok {
		return r.drawn(ctx, "mermaid", source, 0)
	}
	if source, ok := strings.CutPrefix(ref, output.MathPrefix); ok {
		// The server lays a formula out in CSS pixels, drawn twice as large.
		return r.drawn(ctx, "math", source, width/2)
	}
	id, err := FileID(ref)
	if err != nil {
		return nil, err
	}
	res, err := r.c.FilesIdGetWithResponse(ctx, id, &api.FilesIdGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	f := res.JSON200
	if err = r.private.Reveal(ctx, f); err != nil {
		return nil, err //nolint:wrapcheck // Told as it is.
	}
	var best *api.FilesVariantOutput
	for i, v := range f.Variants {
		if v.Kind != string(api.Thumbnail) {
			continue
		}
		switch {
		case best == nil,
			best.Width < int64(width) && v.Width > best.Width,
			v.Width >= int64(width) && v.Width < best.Width:
			best = &f.Variants[i]
		}
	}
	if best == nil {
		return r.original(ctx, f)
	}
	return r.thumbnail(ctx, id, best.Width)
}

// SmallPicture fetches the picture of a custom emoji or of a member, named
// by the id of its file: small, it comes whole whatever the width, and is
// kept in the cache folder like a thumbnail, since it never changes.
func (r *Resolver) SmallPicture(ctx context.Context, ref string, _ int) (image.Image, error) {
	id, err := FileID(ref)
	if err != nil {
		return nil, err
	}
	return r.kept(fmt.Sprintf("%s-small", id), func() ([]byte, error) {
		res, errGet := r.c.FilesIdContentGetWithResponse(ctx, id,
			&api.FilesIdContentGetParams{XBusypeopleWorkspace: r.id})
		if errGet != nil {
			return nil, r.st.APIError(r.ws, errGet)
		}
		return res.Body, nil
	})
}

// FileID is the id of a file named by its x-busypeople:file: URL, its short
// link or its id.
func FileID(ref string) (uuid.UUID, error) {
	last := strings.TrimPrefix(ref, ShortFilePrefix)
	if rest, ok := strings.CutPrefix(ref, FilePrefix); ok {
		last = rest[strings.LastIndexByte(rest, ':')+1:]
	}
	id, err := uuid.Parse(last)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("%w: %s", ErrNotPicture, ref)
	}
	return id, nil
}

// thumbnail reads the thumbnail of file id width pixels wide, from the
// cache or the API.
func (r *Resolver) thumbnail(ctx context.Context, id uuid.UUID, width int64) (image.Image, error) {
	return r.kept(fmt.Sprintf("%s-thumbnail-%d", id, width), func() ([]byte, error) {
		res, err := r.c.FilesIdVariantsKindWidthGetWithResponse(ctx, id, api.Thumbnail, int32(min(width, 1<<30)),
			&api.FilesIdVariantsKindWidthGetParams{XBusypeopleWorkspace: r.id})
		if err != nil {
			return nil, r.st.APIError(r.ws, err)
		}
		return res.Body, nil
	})
}

// kept is a picture that never changes, from the cache folder (images/),
// else from fetch, then kept there as name.
func (r *Resolver) kept(name string, fetch func() ([]byte, error)) (image.Image, error) {
	path := ""
	if dir, err := config.CacheDir(r.st.Getenv); err == nil {
		path = filepath.Join(dir, "images", name)
		if data, errRead := os.ReadFile(path); errRead == nil {
			if img, errDecode := images.Decode(data); errDecode == nil {
				return img, nil
			}
		}
	}
	data, err := fetch()
	if err != nil {
		return nil, err
	}
	img, err := images.Decode(data)
	if err != nil {
		return nil, err
	}
	if path != "" && os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		_ = os.WriteFile(path, data, 0o600)
	}
	return img, nil
}

// drawn is source, a Mermaid diagram or LaTeX formula (kind), drawn by
// the server (POST /documents/render) in the terminal's theme, width CSS
// pixels wide (0: its natural size). Drawings are kept in the cache
// folder (images/), by what drew them. An instance that doesn't draw the
// kind (501) is an error, a source it can't draw (422) an
// output.ErrSource: the block then shows its source.
func (r *Resolver) drawn(ctx context.Context, kind, source string, width int) (image.Image, error) {
	theme := "light"
	if r.st.Printer != nil && r.st.Printer.Theme().Dark {
		theme = "dark"
	}
	in := api.DocumentsRenderInput{
		Kind: api.DocumentsRenderInputKind(kind), Source: source, Theme: new(api.DocumentsRenderInputTheme(theme)),
	}
	if width > 0 {
		in.Width = new(int64(width))
	}
	path := ""
	if dir, err := config.CacheDir(r.st.Getenv); err == nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d\x00%s", kind, theme, width, source)))
		path = filepath.Join(dir, "images", "drawn-"+hex.EncodeToString(sum[:16])+".png")
		if data, errRead := os.ReadFile(path); errRead == nil {
			if img, errDecode := images.Decode(data); errDecode == nil {
				return img, nil
			}
		}
	}
	res, err := r.c.DocumentsRenderPostWithResponse(ctx,
		&api.DocumentsRenderPostParams{XBusypeopleWorkspace: r.id}, in)
	if apiErr, ok := errors.AsType[*api.APIError](err); ok && apiErr.Status == http.StatusUnprocessableEntity {
		return nil, fmt.Errorf("%w: %w", output.ErrSource, r.st.APIError(r.ws, err))
	}
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	if res.StatusCode() != http.StatusOK {
		return nil, fmt.Errorf("%w: the server answered %d", ErrNotPicture, res.StatusCode())
	}
	img, err := images.Decode(res.Body)
	if err != nil {
		return nil, err
	}
	if path != "" && os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		_ = os.WriteFile(path, res.Body, 0o600)
	}
	return img, nil
}

// original downloads f itself, when it is a picture small enough.
func (r *Resolver) original(ctx context.Context, f *api.FilesFileOutput) (image.Image, error) {
	if !strings.HasPrefix(f.MimeType, "image/") || f.Size > MaxPicture {
		return nil, fmt.Errorf("%w: %s", ErrNotPicture, f.Name)
	}
	res, err := r.c.FilesIdContentGetWithResponse(ctx, f.Id,
		&api.FilesIdContentGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	// The picture of a private chat: never kept in the cache folder.
	data, err := r.private.Unseal(f.Id, res.Body)
	if err != nil {
		return nil, err //nolint:wrapcheck // Told as it is.
	}
	return images.Decode(data)
}
