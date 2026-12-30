package refs

import (
	"context"
	"net/url"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/blocks"
)

// Profiles of the documents of a workspace: pages, and the texts that have
// no name of their own.
const (
	ProfilePage                 = "page"
	ProfileComment              = "comment"
	ProfileTaskDescription      = "task_description"
	ProfileMilestoneDescription = "milestone_description"
)

// Place is what a document is, and where it shows.
type Place struct {
	// Profile is one of the Profile constants.
	Profile string
	// Label is a page's name, else what the document is: "A comment in
	// Release plan". It is people's words: clean it before it shows.
	Label string
	// Link opens it: a comment in the thread of its page or task, a
	// description in its task or milestone.
	Link Link
	// Page and Task are what a comment is on, both zero when the server
	// doesn't say.
	Page uuid.UUID
	// Task is a task's number.
	Task int64
}

// Locate reads where the documents ids are, for Place: a call per 100 of
// them, then one per 100 pages and tasks their comments are on.
func (r *Resolver) Locate(ctx context.Context, ids ...uuid.UUID) {
	if len(ids) == 0 {
		return
	}
	documents := make([]blocks.Ref, len(ids))
	for i, id := range ids {
		documents[i] = blocks.Ref{Kind: blocks.KindPage, ID: id.String()}
	}
	r.src.Prefetch(ctx, documents)
	var on []blocks.Ref
	for _, id := range ids {
		d, _ := r.src.document(id)
		switch {
		case d.Comment == nil:
		case d.Comment.Document != nil:
			on = append(on, blocks.Ref{Kind: blocks.KindPage, ID: d.Comment.Document.String()})
		case d.Comment.Task != nil:
			on = append(on, blocks.Ref{Kind: blocks.KindTask, ID: d.Comment.Task.String()})
		}
	}
	if len(on) > 0 {
		r.src.Prefetch(ctx, on)
	}
}

// Place is where the document id is, read by Locate: it makes no call. It
// is false for one not read, gone, or that the user can't see.
func (r *Resolver) Place(id uuid.UUID) (Place, bool) {
	loc := r.st.Locale
	d, ok := r.src.document(id)
	if !ok {
		return Place{}, false
	}
	p := Place{Profile: deref(d.Profile), Link: r.PageLink(id)}
	switch p.Profile {
	case ProfileComment:
		p.Label = loc.Get("A comment")
		r.placeComment(&p, d)
	case ProfileTaskDescription:
		p.Label = loc.Get("A task description")
	case ProfileMilestoneDescription:
		p.Label = loc.Get("A milestone description")
	default:
		p.Profile, p.Label = ProfilePage, deref(d.Name)
		if p.Label == "" {
			p.Label = loc.Get("Untitled page")
		}
	}
	return p, true
}

// placeComment sets where the comment d is, when the server says it: older
// ones don't.
func (r *Resolver) placeComment(p *Place, d api.DocumentsResolvedDocument) {
	loc := r.st.Locale
	switch {
	case d.Comment == nil:
		return
	case d.Comment.Document != nil:
		p.Page = *d.Comment.Document
		p.Link.URL = r.WebLink("/docs/" + p.Page.String())
		if page, ok := r.src.document(p.Page); ok && deref(page.Name) != "" {
			p.Label = loc.Get("A comment in %s", *page.Name)
		}
	case d.Comment.Task != nil:
		t, ok := r.src.resolvedTask(*d.Comment.Task)
		if !ok || deref(t.Number) == 0 {
			return
		}
		p.Task = *t.Number
		p.Link = r.TaskLink(p.Task)
		p.Label = loc.Get("A comment on %s", "#"+p.Link.ID+" "+deref(t.Name))
	default:
		return
	}
	p.Link.URL += "?thread=" + url.QueryEscape(d.Comment.Thread.String())
}

// document is a document already resolved, that the user sees.
func (s *source) document(id uuid.UUID) (api.DocumentsResolvedDocument, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.resolved.Documents[id.String()]
	return d, ok && visible(d.Deleted, d.Restricted)
}

// resolvedTask is a task already resolved, that the user sees.
func (s *source) resolvedTask(id uuid.UUID) (api.DocumentsResolvedTask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.resolved.Tasks[id.String()]
	return t, ok && visible(t.Deleted, t.Restricted)
}
