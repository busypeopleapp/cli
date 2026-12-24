package refs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/exitcode"
)

// PathSeparator separates the folders of a page's path: Specs/roadmap.
const PathSeparator = "/"

// Page returns the page ref names: its id, or its path from the root,
// folder names then the page's, case ignored (Specs/roadmap).
func (r *Resolver) Page(ctx context.Context, ref string) (*api.DocumentsDocumentDetailsOutput, error) {
	notFound := r.st.Locale.Errorf("no page %s in %s: see bp d ls", ref, r.ws.Host)
	id, err := uuid.Parse(ref)
	if err != nil {
		folders, name := splitPath(ref)
		if name == "" {
			return nil, exitcode.New(exitcode.NotFound, notFound)
		}
		folder, errFolder := r.folderPath(ctx, folders)
		if errFolder != nil {
			return nil, errFolder
		}
		tree, errTree := r.Tree(ctx, folderID(folder))
		if errTree != nil {
			return nil, errTree
		}
		doc, errPick := Pick(r.st.Locale, name, tree.Documents,
			func(d api.DocumentsTreeDocumentOutput) (uuid.UUID, []string) { return d.Id, []string{d.Name} },
			notFound)
		if errPick != nil {
			return nil, errPick
		}
		id = doc.Id
	}
	res, err := r.c.DocumentsDocumentIdGetWithResponse(ctx, id,
		&api.DocumentsDocumentIdGetParams{XBusypeopleWorkspace: r.id})
	return found(r, err, jsonOf(res, func() *api.DocumentsDocumentDetailsOutput { return res.JSON200 }), notFound)
}

// Folder returns the folder ref names: its id, or its path from the root
// (Specs/2026), case ignored; nil, the root, for "" and "/".
func (r *Resolver) Folder(ctx context.Context, ref string) (*api.DocumentsFolderOutput, error) {
	if id, err := uuid.Parse(ref); err == nil {
		res, errGet := r.c.DocumentsFoldersFolderIdGetWithResponse(ctx, id,
			&api.DocumentsFoldersFolderIdGetParams{XBusypeopleWorkspace: r.id})
		return found(r, errGet, jsonOf(res, func() *api.DocumentsFolderOutput { return res.JSON200 }),
			r.st.Locale.Errorf("no folder %s in %s: see bp d ls", ref, r.ws.Host))
	}
	folders, name := splitPath(ref)
	if name != "" {
		folders = append(folders, name)
	}
	return r.folderPath(ctx, folders)
}

// Tree returns the folders and pages of folder, the root when nil.
func (r *Resolver) Tree(ctx context.Context, folder *uuid.UUID) (*api.DocumentsTreeOutput, error) {
	res, err := r.c.DocumentsTreeGetWithResponse(ctx,
		&api.DocumentsTreeGetParams{XBusypeopleWorkspace: r.id, Folder: folder})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	if res.JSON200 == nil {
		return &api.DocumentsTreeOutput{}, nil
	}
	return res.JSON200, nil
}

// SavePage writes markdown as a new version of the page id, written on
// its version base (0: on the latest, whatever it is), and returns the
// new version's number. A page changed since base exits 6 (Conflict).
func (r *Resolver) SavePage(ctx context.Context, id uuid.UUID, markdown string, base int64) (int64, error) {
	// Only the fields given: the generated body sends steps_version null.
	in := map[string]any{"markdown": markdown}
	if base > 0 {
		in["base_version"] = base
	}
	data, err := json.Marshal(in)
	if err != nil {
		return 0, fmt.Errorf("failed to write the page: %w", err)
	}
	res, err := r.c.DocumentsDocumentIdVersionsPostWithBodyWithResponse(ctx, id,
		&api.DocumentsDocumentIdVersionsPostParams{XBusypeopleWorkspace: r.id}, "application/json",
		bytes.NewReader(data))
	if apiErr, ok := errors.AsType[*api.APIError](err); ok && apiErr.Status == http.StatusConflict {
		return 0, exitcode.New(exitcode.Conflict, r.st.Locale.Errorf(
			"the page changed since version %d: read it again (bp d show) and write your change on it", base))
	}
	if err != nil {
		return 0, r.st.APIError(r.ws, err)
	}
	if res.JSON201 == nil {
		return 0, nil
	}
	return res.JSON201.Version, nil
}

// Trashed returns the trashed page ref names: its id, or its name as the
// trash lists it (bp d trash ls).
func (r *Resolver) Trashed(ctx context.Context, ref string) (*api.DocumentsDocumentOutput, error) {
	res, err := r.c.DocumentsTrashGetWithResponse(ctx, &api.DocumentsTrashGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	var trashed []api.DocumentsDocumentOutput
	if res.JSON200 != nil {
		trashed = res.JSON200.Documents
	}
	return Pick(r.st.Locale, ref, trashed,
		func(d api.DocumentsDocumentOutput) (uuid.UUID, []string) { return d.Id, []string{d.Name} },
		r.st.Locale.Errorf("no page %s in the trash of %s: see bp d trash ls", ref, r.ws.Host))
}

// PagePath is the path of a page from the root (Specs/roadmap), its
// name alone when its folders can't be read.
func (r *Resolver) PagePath(ctx context.Context, page *api.DocumentsDocumentDetailsOutput) string {
	if page.Folder == nil {
		return page.Name
	}
	res, err := r.c.DocumentsDocumentIdPathGetWithResponse(ctx, page.Id,
		&api.DocumentsDocumentIdPathGetParams{XBusypeopleWorkspace: r.id})
	if err != nil || res.JSON200 == nil {
		return page.Name
	}
	names := make([]string, 0, len(res.JSON200.List)+1)
	for _, f := range res.JSON200.List {
		names = append(names, f.Name)
	}
	return strings.Join(append(names, page.Name), PathSeparator)
}

// PageTitle is where the page id is, for the reader's title: the
// workspace's host and the page's path (team.example.com/Specs/Roadmap),
// or name when the page can't be read.
func (r *Resolver) PageTitle(ctx context.Context, id uuid.UUID, name string) string {
	res, err := r.c.DocumentsDocumentIdGetWithResponse(ctx, id,
		&api.DocumentsDocumentIdGetParams{XBusypeopleWorkspace: r.id})
	if err != nil || res.JSON200 == nil {
		return name
	}
	return r.ws.Host + PathSeparator + r.PagePath(ctx, res.JSON200)
}

// FolderPath is the path of a folder from the root (Specs/2026), empty
// for the root (nil); its name alone when its parents can't be read.
func (r *Resolver) FolderPath(ctx context.Context, folder *api.DocumentsFolderOutput) string {
	if folder == nil {
		return ""
	}
	res, err := r.c.DocumentsFoldersFolderIdPathGetWithResponse(ctx, folder.Id,
		&api.DocumentsFoldersFolderIdPathGetParams{XBusypeopleWorkspace: r.id})
	if err != nil || res.JSON200 == nil {
		return folder.Name
	}
	names := make([]string, 0, len(res.JSON200.List)+1)
	for _, f := range res.JSON200.List {
		if f.Id != folder.Id {
			names = append(names, f.Name)
		}
	}
	return strings.Join(append(names, folder.Name), PathSeparator)
}

// Walk lists the folders and pages under folder (the root when nil),
// depth-first: each folder followed by its content, folders before pages,
// depth levels under folder (-1: all of them), MaxValues entries at most.
// Each has its path from folder.
func (r *Resolver) Walk(ctx context.Context, folder *uuid.UUID, depth int) ([]Entry, error) {
	var entries []Entry
	var walk func(id *uuid.UUID, path string, level int) error
	walk = func(id *uuid.UUID, path string, level int) error {
		tree, err := r.Tree(ctx, id)
		if err != nil {
			return err
		}
		for i := range tree.Folders {
			if len(entries) >= MaxValues {
				return nil
			}
			f := &tree.Folders[i]
			entries = append(entries, Entry{Path: join(path, f.Name), Level: level, Folder: f})
			if depth >= 0 && level >= depth {
				continue
			}
			if err = walk(&f.Id, join(path, f.Name), level+1); err != nil {
				return err
			}
		}
		for i := range tree.Documents {
			if len(entries) >= MaxValues {
				return nil
			}
			d := &tree.Documents[i]
			entries = append(entries, Entry{Path: join(path, d.Name), Level: level, Page: d})
		}
		return nil
	}
	if err := walk(folder, "", 0); err != nil {
		return nil, err
	}
	return entries, nil
}

// Entry is a folder or a page Walk found.
type Entry struct {
	// Path is its path from the folder walked.
	Path string `json:"path"`
	// Level is its depth under the folder walked, 0 in it.
	Level  int                              `json:"level"`
	Folder *api.DocumentsFolderOutput       `json:"folder,omitempty"`
	Page   *api.DocumentsTreeDocumentOutput `json:"page,omitempty"`
}

// folderPath returns the folder at the end of names, from the root; nil,
// the root, when names is empty.
func (r *Resolver) folderPath(ctx context.Context, names []string) (*api.DocumentsFolderOutput, error) {
	var folder *api.DocumentsFolderOutput
	for i, name := range names {
		tree, err := r.Tree(ctx, folderID(folder))
		if err != nil {
			return nil, err
		}
		path := strings.Join(names[:i+1], PathSeparator)
		if folder, err = Pick(r.st.Locale, name, tree.Folders,
			func(f api.DocumentsFolderOutput) (uuid.UUID, []string) { return f.Id, []string{f.Name} },
			r.st.Locale.Errorf("no folder %s in %s: see bp d ls", path, r.ws.Host)); err != nil {
			return nil, err
		}
	}
	return folder, nil
}

// folderID is the id of folder, nil for the root.
func folderID(folder *api.DocumentsFolderOutput) *uuid.UUID {
	if folder == nil {
		return nil
	}
	return &folder.Id
}

// splitPath cuts a path into its folders and its last name.
func splitPath(ref string) ([]string, string) {
	parts := strings.Split(strings.Trim(ref, PathSeparator), PathSeparator)
	return parts[:len(parts)-1], parts[len(parts)-1]
}

// join adds name to path.
func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + PathSeparator + name
}
