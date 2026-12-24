package refs

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/blocks"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/paging"
)

// fileLinks finds the files Markdown shows, by their links.
var fileLinks = regexp.MustCompile(regexp.QuoteMeta(FilePrefix) + `[^\s()<>"]*:([0-9a-fA-F-]{36})`)

// File returns the file ref names: its id, its link in Markdown, or
// the name only one file has, case ignored.
func (r *Resolver) File(ctx context.Context, ref string) (*api.FilesFileOutput, error) {
	notFound := r.st.Locale.Errorf("no file %s in %s: see bp f ls", ref, r.ws.Host)
	id, err := FileID(ref)
	if err != nil {
		files, errList := r.Files(ctx, paging.Options{All: true}, api.FilesGetParams{Name: &ref})
		if errList != nil {
			return nil, errList
		}
		f, errPick := Pick(r.st.Locale, ref, files,
			func(f api.FilesFileOutput) (uuid.UUID, []string) { return f.Id, []string{f.Name} }, notFound)
		if errPick != nil {
			return nil, errPick
		}
		// The list leaves the renditions and the pixel size out.
		id = f.Id
	}
	res, err := r.c.FilesIdGetWithResponse(ctx, id, &api.FilesIdGetParams{XBusypeopleWorkspace: r.id})
	f, err := found(r, err, jsonOf(res, func() *api.FilesFileOutput { return res.JSON200 }), notFound)
	if err != nil {
		return nil, err
	}
	return f, r.private.Reveal(ctx, f)
}

// Files lists the workspace's files params picks, the newest first: not
// the chats' files nor the call backgrounds.
func (r *Resolver) Files(
	ctx context.Context,
	opts paging.Options,
	params api.FilesGetParams,
) ([]api.FilesFileOutput, error) {
	params.XBusypeopleWorkspace = r.id
	var files []api.FilesFileOutput
	err := paging.Fetch(ctx, opts, func(ctx context.Context, rng string) (paging.Page[api.FilesFileOutput], error) {
		params.Range = &rng
		res, err := r.c.FilesGetWithResponse(ctx, &params)
		if err != nil {
			return paging.Page[api.FilesFileOutput]{}, r.st.APIError(r.ws, err)
		}
		return paging.Page[api.FilesFileOutput]{
			Items:        paging.Body(res.JSON200, res.JSON206).List,
			ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
		}, nil
	}, func(f api.FilesFileOutput) error {
		files = append(files, f)
		return nil
	})
	return files, err
}

// FileMarkdown is the Markdown that shows f in a page: a picture, or an
// attachment. The server reads its short link as a file of the workspace.
func FileMarkdown(f *api.FilesFileOutput) string {
	name := strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "\n", " ").Replace(f.Name)
	link := fmt.Sprintf("[%s](%s%s)", name, ShortFilePrefix, f.Id)
	if IsPicture(f.MimeType) {
		return "!" + link
	}
	return link
}

// IsPicture tells whether pages show a file of this media type as a
// picture, rather than as an attachment.
func IsPicture(mime string) bool {
	return slices.Contains([]string{"image/png", "image/jpeg", "image/gif", "image/webp"}, mime)
}

// FileIDs are the files markdown shows, each once, in its order.
func FileIDs(markdown string) []uuid.UUID {
	var ids []uuid.UUID
	for _, match := range fileLinks.FindAllStringSubmatch(markdown, -1) {
		if id, err := uuid.Parse(match[1]); err == nil && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// CompleteFiles completes the latest files: their names, or their ids when
// a name has spaces or several files have it.
func CompleteFiles(st *app.State) complete.Func {
	return Cached(st, func(*cli.Command) string { return "files" },
		func(ctx context.Context, r *Resolver, _ *cli.Command) ([]complete.Value, error) {
			files, err := r.Files(ctx, paging.Options{Limit: MaxValues}, api.FilesGetParams{})
			if err != nil {
				return nil, err
			}
			count := make(map[string]int, len(files))
			for _, f := range files {
				count[strings.ToLower(f.Name)]++
			}
			values := make([]complete.Value, len(files))
			for i, f := range files {
				about := f.MimeType + ", " + blocks.Size(st.Locale, f.Size)
				values[i] = Named(f.Id, f.Name, about)
				if count[strings.ToLower(f.Name)] > 1 {
					values[i] = complete.Value{Value: f.Id.String(), Description: f.Name + " (" + about + ")"}
				}
			}
			return values, nil
		})
}
