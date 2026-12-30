package refs

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
)

// Kinds of the objects a web link shows.
const (
	KindWorkspace    = "workspace"
	KindTask         = "task"
	KindProject      = "project"
	KindProjectGroup = "project_group"
	KindPage         = "page"
	KindEvent        = "event"
	KindChat         = "chat"
	KindReminders    = "reminders"
	KindIntegration  = "integration"
	// KindIntegrationSettings is an integration's own settings, on its site.
	KindIntegrationSettings = "integration_settings"
	// KindURL is any address of the web.
	KindURL = "url"
)

// Prefixes of bp open's references naming the kind of a bare name.
const (
	PrefixProject      = "p:"
	PrefixProjectGroup = "pg:"
	PrefixChannel      = "ch:"
	// PrefixPerson names a member, as in mentions: @bob, @"Bob Martin",
	// @bob@example.com.
	PrefixPerson = "@"
)

// openPrefixes are the prefixes in the order bare names are tried.
var openPrefixes = [3]string{PrefixProject, PrefixProjectGroup, PrefixChannel}

// Link is the web app's page of an object.
type Link struct {
	Kind string `json:"kind"`
	// ID is the object's id, its number for a task, its slug for a project
	// or a group; empty for the workspace.
	ID  string `json:"id,omitempty"`
	URL string `json:"url"`
}

// Opened says that l is open in the browser, with its address, but for an
// integration's own settings: theirs signs the user in there.
func (l Link) Opened(loc i18n.Locale) string {
	if l.Kind == KindIntegrationSettings {
		return loc.Get("the integration's own settings are open in the browser")
	}
	return loc.Get("Opened %s", l.URL)
}

// FlagWeb is --web (-W) of the commands about one object: open its web
// page rather than show it.
const FlagWeb = "web"

// WebFlag is --web.
func WebFlag(st *app.State) cli.Flag {
	return &cli.BoolFlag{
		Name: FlagWeb, Aliases: []string{"W"}, Usage: st.Locale.Get("opens it in the browser rather than showing it"),
	}
}

// Browse opens link in the browser and says so; with printOnly, or when no
// browser opens, it prints the link instead.
func Browse(st *app.State, link Link, printOnly bool) error {
	if printOnly || st.OpenURL == nil {
		return st.Printer.Value(link, link.URL)
	}
	if err := st.OpenURL(link.URL); err != nil {
		if errNotice := st.Printer.Notice(
			st.Locale.Get("Can't open the browser (%v): open the link below.", err),
		); errNotice != nil {
			return errNotice
		}
		return st.Printer.Value(link, link.URL)
	}
	return st.Printer.Message(link, link.Opened(st.Locale))
}

// WebLink returns the web app's link of path (/tasks/124) in the
// workspace.
func (r *Resolver) WebLink(path string) string {
	return strings.TrimSuffix(r.ws.URL, "/") + path
}

// TaskLink is the web page of the task number n.
func (r *Resolver) TaskLink(n int64) Link {
	id := strconv.FormatInt(n, 10)
	return Link{Kind: KindTask, ID: id, URL: r.WebLink("/tasks/" + id)}
}

// ProjectLink is the web page of the project slug.
func (r *Resolver) ProjectLink(slug string) Link {
	return Link{Kind: KindProject, ID: slug, URL: r.WebLink("/projects/" + url.PathEscape(slug))}
}

// ProjectGroupLink is the web page of the project group slug.
func (r *Resolver) ProjectGroupLink(slug string) Link {
	return Link{Kind: KindProjectGroup, ID: slug, URL: r.WebLink("/project-groups/" + url.PathEscape(slug))}
}

// PageLink is the web page of the page id: the page itself, or the task
// or milestone it describes.
func (r *Resolver) PageLink(id uuid.UUID) Link {
	return Link{Kind: KindPage, ID: id.String(), URL: r.WebLink("/docs/" + id.String() + "/open")}
}

// BlockLink is PageLink, at a block of the page: its busypeople.id, or nil
// for the page alone.
func (r *Resolver) BlockLink(page uuid.UUID, block *uuid.UUID) Link {
	link := r.PageLink(page)
	if block != nil {
		link.URL += "#block-" + block.String()
	}
	return link
}

// ChatLink is the web page of the chat id.
func (r *Resolver) ChatLink(id uuid.UUID) Link {
	return Link{Kind: KindChat, ID: id.String(), URL: r.WebLink("/chats/" + id.String())}
}

// MessageLink is the web page of the chat of m, at m: a reply shows in its
// thread, opened at the first message of it.
func (r *Resolver) MessageLink(m *api.ChatsMessageOutput) Link {
	link := r.ChatLink(m.Chat)
	if m.ThreadRoot != nil {
		link.URL += "?message=" + m.ThreadRoot.String() + "&thread=" + m.ThreadRoot.String()
	} else {
		link.URL += "?message=" + m.Id.String()
	}
	return link
}

// RemindersLink is the web page of the user's reminders.
func (r *Resolver) RemindersLink() Link {
	return Link{Kind: KindReminders, URL: r.WebLink("/reminders")}
}

// IntegrationLink is the web page of the integration id, for the admins of
// the workspace.
func (r *Resolver) IntegrationLink(id uuid.UUID) Link {
	return Link{Kind: KindIntegration, ID: id.String(), URL: r.WebLink("/workspace/integrations/" + id.String())}
}

// IntegrationSettings asks for the link of the own settings of the
// integration id, on its site: it says who the user is, works once, for 5
// minutes. Its address is the integration's choice: a web page and nothing
// else.
func (r *Resolver) IntegrationSettings(ctx context.Context, id uuid.UUID) (*Link, error) {
	res, err := r.c.IntegrationsIdSettingsPostWithResponse(ctx, id,
		&api.IntegrationsIdSettingsPostParams{XBusypeopleWorkspace: r.id})
	if err != nil {
		return nil, r.APIError(err)
	}
	link := res.JSON200.SettingsRedirect
	if u, errURL := url.Parse(link); errURL != nil || u.Scheme != "https" && u.Scheme != "http" {
		return nil, r.st.Locale.Errorf("not a web page")
	}
	return &Link{Kind: KindIntegrationSettings, ID: id.String(), URL: link}, nil
}

// Open returns the link of what ref names, as bp open reads it:
//   - nothing: the workspace's home;
//   - a task number, # optional: the task;
//   - #name or ch:name: the channel (# starts a comment in shells: quote
//     it, or use ch:);
//   - p:slug, pg:slug: the project, the project group;
//   - @ and a member (an email, a name or nickname only one member has,
//     an id), me, or an email: the direct chat with that member;
//   - an id: the page, event or chat it is the id of;
//   - a path, with a /: the page (Specs/roadmap);
//   - otherwise a bare name: the project, else the project group, else
//     the channel of that name; when several have it, a notice on stderr
//     names the others with their prefix.
func (r *Resolver) Open(ctx context.Context, ref string) (Link, error) {
	loc := r.st.Locale
	switch {
	case ref == "":
		return Link{Kind: KindWorkspace, URL: r.WebLink("/")}, nil
	case isTaskRef(ref):
		t, err := r.Task(ctx, ref)
		if err != nil {
			return Link{}, err
		}
		return r.TaskLink(t.Number), nil
	case strings.HasPrefix(ref, "#"):
		return r.channel(ctx, strings.TrimPrefix(ref, "#"))
	case strings.HasPrefix(ref, PrefixProject):
		p, err := r.Project(ctx, strings.TrimPrefix(ref, PrefixProject))
		if err != nil {
			return Link{}, err
		}
		return r.ProjectLink(p.Slug), nil
	case strings.HasPrefix(ref, PrefixProjectGroup):
		g, err := r.ProjectGroup(ctx, strings.TrimPrefix(ref, PrefixProjectGroup))
		if err != nil {
			return Link{}, err
		}
		return r.ProjectGroupLink(g.Slug), nil
	case strings.HasPrefix(ref, PrefixChannel):
		return r.channel(ctx, strings.TrimPrefix(ref, PrefixChannel))
	case strings.HasPrefix(ref, PrefixPerson):
		return r.directChat(ctx, strings.TrimPrefix(ref, PrefixPerson))
	case ref == Me || strings.Contains(ref, "@"):
		return r.directChat(ctx, ref)
	}
	if id, err := uuid.Parse(ref); err == nil {
		return r.idLink(ctx, id)
	}
	if strings.Contains(ref, PathSeparator) {
		page, err := r.Page(ctx, ref)
		if err != nil {
			return Link{}, err
		}
		return r.PageLink(page.Id), nil
	}
	links, err := r.named(ctx, ref)
	if err != nil {
		return Link{}, err
	}
	if len(links) == 0 {
		return Link{}, exitcode.New(
			exitcode.NotFound,
			loc.Errorf(
				"nothing named %s in %s: give a task number, a project or group slug, a channel, an email or an id",
				ref,
				r.ws.Host,
			),
		)
	}
	if len(links) > 1 {
		others := make([]string, 0, len(links)-1)
		for _, l := range links[1:] {
			others = append(others, r.kindName(l.Kind, ref))
		}
		if err = r.st.Printer.Notice(loc.Get("%s is also %s: add its prefix to open it", ref,
			strings.Join(others, ", "))); err != nil {
			return Link{}, err
		}
	}
	return links[0], nil
}

// notFound tells whether err is an object that does not exist.
func notFound(err error) bool {
	e, ok := errors.AsType[*exitcode.Error](err)
	return ok && e.ExitCode() == exitcode.NotFound
}

// isTaskRef tells whether ref is a task number: 124 or #124.
func isTaskRef(ref string) bool {
	_, ok := TaskNumber(ref)
	return ok
}

// directChat is the link of the direct chat with the member ref names:
// me, an email, an id, or a name or nickname only one member has.
func (r *Resolver) directChat(ctx context.Context, ref string) (Link, error) {
	m, err := r.Member(ctx, ref)
	if err != nil {
		return Link{}, err
	}
	return Link{Kind: KindChat, ID: m.ID.String(), URL: r.WebLink("/chats/with/" + m.ID.String())}, nil
}

// channel is the link of the channel name, or exits 4.
func (r *Resolver) channel(ctx context.Context, name string) (Link, error) {
	link, ok, err := r.channelLink(ctx, name)
	if err == nil && !ok {
		err = exitcode.New(exitcode.NotFound, r.st.Locale.Errorf("no channel #%s in %s", name, r.ws.Host))
	}
	return link, err
}

// named are the links of the project, project group and channel named
// name, in that order, those that exist.
func (r *Resolver) named(ctx context.Context, name string) ([]Link, error) {
	var links []Link
	p, err := r.Project(ctx, name)
	switch {
	case err == nil:
		links = append(links, r.ProjectLink(p.Slug))
	case !notFound(err):
		return nil, err
	}
	g, err := r.ProjectGroup(ctx, name)
	switch {
	case err == nil:
		links = append(links, r.ProjectGroupLink(g.Slug))
	case !notFound(err):
		return nil, err
	}
	link, ok, err := r.channelLink(ctx, name)
	if err != nil {
		return nil, err
	}
	if ok {
		links = append(links, link)
	}
	return links, nil
}

// kindName says what a link of kind is, with the prefixed ref naming it.
func (r *Resolver) kindName(kind, name string) string {
	loc := r.st.Locale
	switch kind {
	case KindProject:
		return loc.Get("a project (%s)", PrefixProject+name)
	case KindProjectGroup:
		return loc.Get("a project group (%s)", PrefixProjectGroup+name)
	default:
		return loc.Get("a channel (%s)", PrefixChannel+name)
	}
}

// channelLink is the link of the channel name, case ignored; ok is false
// when there is none.
func (r *Resolver) channelLink(ctx context.Context, name string) (Link, bool, error) {
	res, err := r.c.ChatsGetWithResponse(ctx, &api.ChatsGetParams{
		XBusypeopleWorkspace: r.id, Kind: new(api.ChatsGetParamsKindChannel), WithArchived: new(true),
	})
	if err != nil {
		return Link{}, false, r.st.APIError(r.ws, err)
	}
	if res.JSON200 != nil {
		for _, c := range res.JSON200.List {
			if c.Name != nil && strings.EqualFold(*c.Name, name) {
				return r.ChatLink(c.Id), true, nil
			}
		}
	}
	return Link{}, false, nil
}

// idLink is the link of the page, event or chat whose id is id, tried in
// that order.
func (r *Resolver) idLink(ctx context.Context, id uuid.UUID) (Link, error) {
	page, err := r.c.DocumentsDocumentIdGetWithResponse(ctx, id,
		&api.DocumentsDocumentIdGetParams{XBusypeopleWorkspace: r.id})
	switch {
	case err == nil && page.JSON200 != nil:
		return r.PageLink(id), nil
	case err != nil && !errors.Is(err, api.ErrNotFound):
		return Link{}, r.st.APIError(r.ws, err)
	}
	event, err := r.c.CalendarsEventsIdGetWithResponse(ctx, id,
		&api.CalendarsEventsIdGetParams{XBusypeopleWorkspace: r.id})
	switch {
	case err == nil && event.JSON200 != nil:
		return r.EventLink(id, event.JSON200.Calendar), nil
	case err != nil && !errors.Is(err, api.ErrNotFound):
		return Link{}, r.st.APIError(r.ws, err)
	}
	chat, err := r.c.ChatsIdGetWithResponse(ctx, id, &api.ChatsIdGetParams{XBusypeopleWorkspace: r.id})
	switch {
	case err == nil && chat.JSON200 != nil:
		return r.ChatLink(id), nil
	case err != nil && !errors.Is(err, api.ErrNotFound):
		return Link{}, r.st.APIError(r.ws, err)
	}
	return Link{}, exitcode.New(exitcode.NotFound,
		r.st.Locale.Errorf("no page, event or chat %s in %s", id, r.ws.Host))
}
