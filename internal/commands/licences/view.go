package licences

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/licences"
	"busypeople.tech/cli/internal/tui"
)

// Browser is the full-screen view of bp licences: a search at each key, the
// origins and the licenses to show, and each package in the pager. It opens on
// bp's own packages; the server's join them once read.
type Browser struct {
	// View is the model to run.
	View *tui.Finder

	ctx context.Context //nolint:containedctx // The views it opens need it.
	env tui.Env
	loc i18n.Locale

	lists   []licences.List
	merged  []licences.Listed
	filter  licences.Filter
	loading bool
	// failed is why the server's packages are missing.
	failed error
}

// NewBrowser returns the view of own, bp's packages, and of those server
// reads once it is open.
func NewBrowser(
	ctx context.Context,
	env tui.Env,
	own licences.List,
	server func(ctx context.Context) (licences.List, error),
) *Browser {
	loc := env.Locale
	b := &Browser{
		ctx: ctx, env: env, loc: loc, lists: []licences.List{own}, merged: licences.Merge(own), loading: true,
		filter: licences.Filter{Origins: []licences.Origin{licences.CLI, licences.Server}},
	}
	b.View = tui.NewFilter(env, loc.Get("Licenses"), tui.Filter{
		Items:       b.items,
		Placeholder: loc.Get("package or license"),
		Header:      b.header,
		Count:       func(n int) string { return loc.GetN("%d package", "%d packages", n, n) },
		Empty:       b.empty,
		Load: func() tea.Msg {
			list, err := server(ctx)
			return tui.RefreshMsg{Apply: func() { b.loaded(list, err) }}
		},
		Actions: []tui.Action{
			{Key: key.NewBinding(key.WithKeys(keyCLI)), Always: true, Run: b.toggle(licences.CLI)},
			{Key: key.NewBinding(key.WithKeys(keyServer)), Always: true, Run: b.toggle(licences.Server)},
			{Key: key.NewBinding(key.WithKeys(keyLicences)), Always: true, Run: b.pick},
		},
	})
	return b
}

// Show returns the message that keeps the packages under one of ids only,
// any without one: what the picker of licenses sends.
func (b *Browser) Show(ids ...string) tea.Msg {
	return tui.RefreshMsg{Apply: func() { b.filter.IDs = ids }}
}

// The keys of the filters: none is a character, nor edits the query.
const (
	keyCLI      = "ctrl+x"
	keyServer   = "ctrl+s"
	keyLicences = "ctrl+l"
)

// loaded adds the server's packages, or keeps why they are missing.
func (b *Browser) loaded(list licences.List, err error) {
	b.loading, b.failed = false, err
	if err == nil {
		b.lists = append(b.lists, list)
		b.merged = licences.Merge(b.lists...)
	}
}

// items are the packages found, for the Finder.
func (b *Browser) items(query string) []tui.FinderItem {
	filter := b.filter
	filter.Query = query
	found := filter.Apply(b.merged)
	items := make([]tui.FinderItem, len(found))
	for i, l := range found {
		items[i] = tui.FinderItem{
			// Without its origins, which the server's list may add to.
			ID:     strings.Join([]string{l.Name, l.Version, l.Licence.Licence, l.Modification, l.Text}, "\x00"),
			Title:  l.Name + " " + l.Version,
			Detail: l.Licence.Licence + " · " + included(b.loc, l.Origins),
			Open:   func() tea.Cmd { return open(b.ctx, b.env, l) },
		}
	}
	return items
}

// header shows the filters with their keys, then what is missing.
func (b *Browser) header(width int) string {
	theme := b.env.Theme
	box := func(o licences.Origin, k string) string {
		mark := "[ ] "
		if slices.Contains(b.filter.Origins, o) {
			mark = "[x] "
		}
		return mark + originName(b.loc, o) + " " + theme.Faint().Render(k)
	}
	picked := b.loc.Get("All licenses")
	if n := len(b.filter.IDs); n > 2 {
		picked = b.loc.GetN("%d license", "%d licenses", n, n)
	} else if n > 0 {
		picked = strings.Join(b.filter.IDs, ", ")
	}
	line := strings.Join([]string{
		box(licences.CLI, keyCLI), box(licences.Server, keyServer), picked + " " + theme.Faint().Render(keyLicences),
	}, "   ")
	var told string
	switch {
	case b.loading:
		told = theme.Faint().Render(b.loc.Get("Reading the server's packages…"))
	case b.failed != nil:
		text := b.loc.Get("The server's packages are missing: %s", b.failed)
		if width > 0 {
			text = ansi.Wrap(text, width, "")
		}
		style := theme.Bad()
		if app.ExitCode(b.failed) == exitcode.Unauthenticated {
			style = theme.Faint() // Not signed in: nothing went wrong.
		}
		told = style.Render(text)
	default:
		return line
	}
	return line + "\n" + told
}

// empty says why no package shows.
func (b *Browser) empty() string {
	if len(b.filter.Origins) == 0 {
		return b.loc.Get("Nothing to show: turn on bp (%s) or the server (%s).", keyCLI, keyServer)
	}
	return b.loc.Get("No package matches this search and these filters.")
}

// toggle shows or hides the packages of an origin.
func (b *Browser) toggle(o licences.Origin) func(int) tea.Cmd {
	return func(int) tea.Cmd {
		if i := slices.Index(b.filter.Origins, o); i >= 0 {
			b.filter.Origins = slices.Delete(b.filter.Origins, i, i+1)
		} else {
			b.filter.Origins = append(b.filter.Origins, o)
		}
		return nil
	}
}

// pick asks which licenses to show, each with its number of packages.
func (b *Browser) pick(int) tea.Cmd {
	counts := licences.CountIDs(b.merged)
	options := make([]tui.Option[string], len(counts))
	for i, c := range counts {
		options[i] = tui.Option[string]{Label: fmt.Sprintf("%s (%d)", c.ID, c.Packages), Value: c.ID}
	}
	var picked []string
	return tui.Exec(b.ctx, b.env, func(ctx context.Context, env tui.Env) error {
		var err error
		picked, err = tui.PickMany(ctx, env, b.loc.Get("Licenses to show (none: all)"), options, b.filter.IDs)
		return err
	}, func(err error) tea.Msg {
		if errors.Is(err, tui.ErrAborted) {
			return nil
		}
		if err != nil {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return b.Show(picked...)
	})
}

// webAddress is a source that is a link.
var webAddress = regexp.MustCompile(`^https?://`)

// Page is what the pager shows of a package: what is known of it, then the
// text of its license as it is.
func Page(env tui.Env, l licences.Listed) string {
	loc := env.Locale
	fields := []tui.Field{
		{Label: loc.Get("Name"), Value: l.Name},
		{Label: loc.Get("Version"), Value: l.Version},
		{Label: loc.Get("License"), Value: l.Licence.Licence},
		{Label: loc.Get("Included in"), Value: included(loc, l.Origins)},
	}
	if l.Modification != "" {
		fields = append(fields, tui.Field{Label: loc.Get("Modification"), Value: l.Modification})
	}
	if webAddress.MatchString(l.Source) {
		fields = append(fields, tui.Field{Label: loc.Get("Source"), Value: l.Source})
	}
	return tui.Card(env.Theme, "", fields, "") + "\n" + l.Text
}

// open shows a package in the pager.
func open(ctx context.Context, env tui.Env, l licences.Listed) tea.Cmd {
	return tui.ExecView(ctx, env, func() tea.Model {
		return tui.NewPager(env, l.Name, Page(env, l)).Wrap()
	})
}

// view opens the full-screen view.
func view(ctx context.Context, st *app.State, env tui.Env) error {
	own, err := ownList(st.Locale)
	if err != nil {
		return err
	}
	// The request ends with the view.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_, err = env.Run(ctx, NewBrowser(ctx, env, own, func(ctx context.Context) (licences.List, error) {
		return serverList(ctx, st)
	}).View)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}
