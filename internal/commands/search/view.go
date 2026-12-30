package search

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// searcher is a search of bp search's flags, for the interactive view.
type searcher struct {
	st    *app.State
	r     *refs.Resolver
	kinds []string
	open  bool
	opts  paging.Options
}

// view is the search as you type: words is the query it starts with.
func (s *searcher) view(ctx context.Context, env tui.Env, words string) error {
	finder := tui.NewFinder(ctx, env, s.st.Locale.Get("Search"), func(ctx context.Context, query string) (
		[]tui.FinderItem, error,
	) {
		f, err := find(ctx, s.r, s.kinds, query, s.open, s.opts)
		if err != nil {
			return nil, err
		}
		f.excerpts = f.excerptNames(ctx, s.r)
		return s.items(ctx, env, f), nil
	}).Query(words)
	_, err := env.Run(ctx, finder)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// items are the results of f for the Finder, grouped by kind, each
// opening in the reader.
func (s *searcher) items(ctx context.Context, env tui.Env, f found) []tui.FinderItem {
	loc := s.st.Locale
	var items []tui.FinderItem
	if f.Tasks != nil {
		for _, t := range *f.Tasks {
			detail := t.Project.Slug
			if t.CompletedAt != nil {
				detail += " · " + loc.Get("done")
			}
			title := fmt.Sprintf("#%d %s", t.Number, t.Name)
			items = append(
				items,
				s.opened(
					ctx,
					env,
					tui.FinderItem{Group: loc.Get("Tasks"), Title: title, Detail: detail},
					func() string { return title },
					func(ctx context.Context) (string, error) { return s.taskMarkdown(ctx, t) },
				),
			)
		}
	}
	if f.Docs != nil {
		for _, d := range *f.Docs {
			name := d.Name
			if name == "" {
				name = loc.Get("Untitled page")
			}
			item := tui.FinderItem{Group: loc.Get("Pages"), Title: name, Detail: plain(f.excerpts[d.Excerpt])}
			title := func() string { return s.r.PageTitle(ctx, d.Id, name) }
			items = append(items, s.opened(ctx, env, item, title, func(ctx context.Context) (string, error) {
				page, err := s.r.PageMarkdown(ctx, d.Id)
				return page.Markdown, err
			}))
		}
	}
	if f.Messages != nil {
		for _, m := range *f.Messages {
			detail := fmt.Sprintf("%s · %s · %s", chatName(loc, m), f.author(loc, m),
				i18n.Moment(loc, m.CreatedAt.Local()))
			title := plain(f.firstLine(loc, m))
			item := tui.FinderItem{Group: loc.Get("Messages"), Title: title, Detail: detail}
			items = append(
				items,
				s.opened(ctx, env, item, func() string { return detail }, func(context.Context) (string, error) {
					return f.text(loc, m), nil
				}),
			)
		}
	}
	return items
}

// opened is item opening the Markdown markdown reads, titled title(),
// read when it opens: in
// the reader with Enter, as a preview with its pictures with ctrl+o
// (output.Printer.OpenMarkdown, PrintMarkdown).
func (s *searcher) opened(
	ctx context.Context,
	env tui.Env,
	item tui.FinderItem,
	title func() string,
	markdown func(ctx context.Context) (string, error),
) tui.FinderItem {
	prefixes := refs.PicturePrefixes
	item.Open = func() tea.Cmd {
		return s.st.Printer.OpenMarkdown(ctx, env, title(), markdown, prefixes, s.r.Picture)
	}
	item.Preview = func() tea.Cmd {
		return s.st.Printer.PrintMarkdown(ctx, env, title(), markdown, prefixes, s.r.Picture)
	}
	return item
}

// taskMarkdown is a task found, as the pager shows it: its number and
// name, then its description.
func (s *searcher) taskMarkdown(ctx context.Context, t api.ProjectsFoundTaskOutput) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "# #%d %s\n\n", t.Number, t.Name)
	if t.DescriptionDocument != nil {
		page, err := s.r.PageMarkdown(ctx, *t.DescriptionDocument)
		if err != nil {
			return "", err
		}
		b.WriteString(page.Markdown)
	}
	return b.String(), nil
}

// plain is an excerpt on one line, without its marks.
func plain(s string) string {
	return strings.NewReplacer(markStart, "", markEnd, "").Replace(strings.Join(strings.Fields(s), " "))
}
