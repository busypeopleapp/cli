package refs

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/richtext"
)

// PageText is the latest version of a page (or of a description), in
// Markdown.
type PageText struct {
	Markdown string
	// Version is its number, 0 when the page has none yet.
	Version int64
}

// PageMarkdown reads the latest version of the page id, in Markdown.
func (r *Resolver) PageMarkdown(ctx context.Context, id uuid.UUID) (PageText, error) {
	rng := paging.Range(0, 1)
	versions, err := r.c.DocumentsDocumentIdVersionsGetWithResponse(ctx, id,
		&api.DocumentsDocumentIdVersionsGetParams{XBusypeopleWorkspace: r.id, Range: &rng})
	if err != nil {
		return PageText{}, r.st.APIError(r.ws, err)
	}
	list := paging.Body(versions.JSON200, versions.JSON206).List
	if len(list) == 0 {
		return PageText{}, nil
	}
	return r.VersionMarkdown(ctx, id, list[0].Id)
}

// PageVersion reads version n of the page id, in Markdown; one it doesn't
// have exits 4 (NotFound).
func (r *Resolver) PageVersion(ctx context.Context, id uuid.UUID, n int64) (PageText, error) {
	v, err := r.FindVersion(ctx, id, n)
	if err != nil {
		return PageText{}, err
	}
	return r.VersionMarkdown(ctx, id, v.Id)
}

// FindVersion returns version n of the page id; one it doesn't have
// exits 4 (NotFound).
func (r *Resolver) FindVersion(ctx context.Context, id uuid.UUID, n int64) (*api.DocumentsVersionMetaOutput, error) {
	versions, err := r.PageVersions(ctx, id)
	if err != nil {
		return nil, err
	}
	for i := range versions {
		if versions[i].Version == n {
			return &versions[i], nil
		}
	}
	return nil, exitcode.New(exitcode.NotFound, r.st.Locale.Errorf("the page has no version %d", n))
}

// PageVersions lists the versions of the page id, the latest first.
func (r *Resolver) PageVersions(ctx context.Context, id uuid.UUID) ([]api.DocumentsVersionMetaOutput, error) {
	versions, err := all(
		ctx,
		func(ctx context.Context, rng string) (paging.Page[api.DocumentsVersionMetaOutput], error) {
			res, errList := r.c.DocumentsDocumentIdVersionsGetWithResponse(ctx, id,
				&api.DocumentsDocumentIdVersionsGetParams{XBusypeopleWorkspace: r.id, Range: &rng})
			if errList != nil {
				return paging.Page[api.DocumentsVersionMetaOutput]{}, errList
			}
			return paging.Page[api.DocumentsVersionMetaOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
	)
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	return versions, nil
}

// Block is a top-level block of a page: a paragraph, a heading, a list...
type Block struct {
	ID   uuid.UUID `json:"id"`
	Type string    `json:"type"`
	// Text is its plain text.
	Text string `json:"text"`
}

// PageBlocks lists the top-level blocks of the latest version of the page
// id, in order; those without an id (none, from a server) are left out.
func (r *Resolver) PageBlocks(ctx context.Context, id uuid.UUID) ([]Block, error) {
	rng := paging.Range(0, 1)
	versions, err := r.c.DocumentsDocumentIdVersionsGetWithResponse(ctx, id,
		&api.DocumentsDocumentIdVersionsGetParams{XBusypeopleWorkspace: r.id, Range: &rng})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	list := paging.Body(versions.JSON200, versions.JSON206).List
	if len(list) == 0 {
		return nil, nil
	}
	res, err := r.c.DocumentsDocumentIdVersionsVersionIdGetWithResponse(ctx, id, list[0].Id,
		&api.DocumentsDocumentIdVersionsVersionIdGetParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.st.APIError(r.ws, err)
	}
	nodes, _ := res.JSON200.Content["content"].([]any)
	blocks := make([]Block, 0, len(nodes))
	for _, n := range nodes {
		node, _ := n.(map[string]any)
		attrs, _ := node["attrs"].(map[string]any)
		ref, _ := attrs[BlockIDAttr].(string)
		blockID, errID := uuid.Parse(ref)
		if errID != nil {
			continue
		}
		kind, _ := node["type"].(string)
		blocks = append(blocks, Block{ID: blockID, Type: kind, Text: richtext.PlainText(node)})
	}
	return blocks, nil
}

// BlockIDAttr is the attribute of a block of a page holding its id.
const BlockIDAttr = "busypeople.id"

// VersionMarkdown reads the version of the page id, in Markdown.
func (r *Resolver) VersionMarkdown(ctx context.Context, id, version uuid.UUID) (PageText, error) {
	res, err := r.c.DocumentsDocumentIdVersionsVersionIdGetWithResponse(ctx, id, version,
		&api.DocumentsDocumentIdVersionsVersionIdGetParams{XBusypeopleWorkspace: r.id, Markdown: new(true)})
	if err != nil {
		return PageText{}, r.st.APIError(r.ws, err)
	}
	text := PageText{Version: res.JSON200.Version}
	if res.JSON200.Markdown != nil {
		text.Markdown = *res.JSON200.Markdown
		r.src.keepSettings(text.Markdown, res.JSON200.Content)
	}
	return text, nil
}
