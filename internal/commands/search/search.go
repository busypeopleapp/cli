// Package search is bp search (s): tasks, pages and messages found by
// words, together, grouped by kind.
package search

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
)

// The flags of bp search.
const (
	flagIn   = "in"
	flagOpen = "open"
)

// The kinds --in takes.
const (
	inTasks    = "tasks"
	inDocs     = "docs"
	inMessages = "messages"
)

// The marks around the words found in an excerpt.
const (
	markStart = "\u0002"
	markEnd   = "\u0003"
)

// Command is bp search.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "search",
		Aliases:   []string{"s"},
		Usage:     loc.Get("Search tasks, pages and messages together"),
		ArgsUsage: loc.Get("<words...>"),
		Description: loc.Get(
			"Finds what holds words starting with each word given, case and accents ignored: tasks (title and description, or #123), pages (name and text) and messages of the channels and topics I can read (private chats are never searched). --limit applies to each kind. In interactive mode, it searches as you type: the arrows move among the results, Enter opens one, Esc quits.",
		),
		Flags: append([]cli.Flag{
			&cli.StringSliceFlag{
				Name:  flagIn,
				Usage: loc.Get("the `kinds` to search: tasks, docs, messages (all without it)"),
			},
			&cli.BoolFlag{Name: flagOpen, Usage: loc.Get("only the open tasks")},
		}, app.ListFlags(loc)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return run(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{flagIn: complete.Static(
		complete.Value{Value: inTasks, Description: loc.Get("tasks")},
		complete.Value{Value: inDocs, Description: loc.Get("pages")},
		complete.Value{Value: inMessages, Description: loc.Get("messages")},
	)}})
}

// found is what bp search finds, by kind; a kind not searched is left
// out of the JSON.
type found struct {
	Tasks    *[]api.ProjectsFoundTaskOutput     `json:"tasks,omitempty"`
	Docs     *[]api.DocumentsSearchResultOutput `json:"docs,omitempty"`
	Messages *[]api.ChatsSearchResultOutput     `json:"messages,omitempty"`

	names map[uuid.UUID]string
	// excerpts are the excerpts of the tasks and pages, with the names of
	// what they refer to, by excerpt.
	excerpts map[string]string
}

func run(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	words := strings.TrimSpace(strings.Join(cmd.Args().Slice(), " "))
	kinds, err := kindsOf(st, cmd)
	if err != nil {
		return err
	}
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	env, views := st.Printer.Views()
	if !views && words == "" {
		return app.UsageError{Err: loc.Errorf("give words to search")}
	}
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return err
	}
	s := &searcher{st: st, r: refs.New(st, ws, c), kinds: kinds, open: cmd.Bool(flagOpen), opts: opts.Options}
	if views {
		return s.view(ctx, env, words)
	}
	f, err := find(ctx, s.r, kinds, words, s.open, s.opts)
	if err != nil {
		return st.APIError(ws, err)
	}
	if m := st.Printer.Mode(); m != output.JSON && m != output.JSONL {
		f.excerpts = f.excerptNames(ctx, s.r)
	}
	return st.Printer.Markdown(ctx, f, text(loc, words, f))
}

// excerptNames are the excerpts with the names of what they refer to, all
// read at once.
func (f found) excerptNames(ctx context.Context, r *refs.Resolver) map[string]string {
	var excerpts []string
	if f.Tasks != nil {
		for _, t := range *f.Tasks {
			if t.Excerpt != nil {
				excerpts = append(excerpts, *t.Excerpt)
			}
		}
	}
	if f.Docs != nil {
		for _, d := range *f.Docs {
			excerpts = append(excerpts, d.Excerpt)
		}
	}
	names := make(map[string]string, len(excerpts))
	for i, named := range r.Excerpts(ctx, excerpts) {
		names[excerpts[i]] = named
	}
	return names
}

// find searches the kinds given, and names the authors of the messages
// found and the members they mention.
func find(
	ctx context.Context,
	r *refs.Resolver,
	kinds []string,
	words string,
	open bool,
	opts paging.Options,
) (found, error) {
	var (
		f   found
		err error
	)
	if slices.Contains(kinds, inTasks) {
		if f.Tasks, err = tasks(ctx, r, words, open, opts); err != nil {
			return f, err
		}
	}
	if slices.Contains(kinds, inDocs) {
		if f.Docs, err = docs(ctx, r, words, opts); err != nil {
			return f, err
		}
	}
	if slices.Contains(kinds, inMessages) {
		list, errMessages := r.FoundMessages(ctx, opts, api.ChatsSearchGetParams{Q: words})
		if errMessages != nil {
			return f, errMessages
		}
		f.Messages = &list
		people := make([]uuid.UUID, 0, len(list))
		for _, m := range list {
			if m.Author != nil {
				people = append(people, *m.Author)
			}
			if m.Body != nil {
				people = append(people, refs.MentionedIDs(*m.Body)...)
			}
		}
		f.names, err = r.MemberNames(ctx, nil, people...)
	}
	return f, err
}

// kindsOf reads --in: the kinds to search, all without it.
func kindsOf(st *app.State, cmd *cli.Command) ([]string, error) {
	all := []string{inTasks, inDocs, inMessages}
	if !cmd.IsSet(flagIn) {
		return all, nil
	}
	var kinds []string
	for _, v := range cmd.StringSlice(flagIn) {
		for k := range strings.SplitSeq(v, ",") {
			k = strings.TrimSpace(k)
			if !slices.Contains(all, k) {
				return nil, app.UsageError{Err: st.Locale.Errorf("--in takes tasks, docs or messages, not %s", k)}
			}
			kinds = append(kinds, k)
		}
	}
	return kinds, nil
}

func tasks(
	ctx context.Context,
	r *refs.Resolver,
	words string,
	open bool,
	opts paging.Options,
) (*[]api.ProjectsFoundTaskOutput, error) {
	list := []api.ProjectsFoundTaskOutput{}
	params := api.ProjectsTasksSearchGetParams{XBusypeopleWorkspace: r.Workspace(), Q: words}
	if open {
		params.Open = new(true)
	}
	err := paging.Fetch(ctx, opts,
		func(ctx context.Context, rng string) (paging.Page[api.ProjectsFoundTaskOutput], error) {
			params.Range = &rng
			res, err := r.Client().ProjectsTasksSearchGetWithResponse(ctx, &params)
			if err != nil {
				return paging.Page[api.ProjectsFoundTaskOutput]{}, err
			}
			return paging.Page[api.ProjectsFoundTaskOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(t api.ProjectsFoundTaskOutput) error {
			list = append(list, t)
			return nil
		})
	return &list, err
}

// docs finds pages; descriptions and comments, which the same search
// finds too, are left to the tasks found.
func docs(
	ctx context.Context,
	r *refs.Resolver,
	words string,
	opts paging.Options,
) (*[]api.DocumentsSearchResultOutput, error) {
	list := []api.DocumentsSearchResultOutput{}
	params := api.DocumentsSearchGetParams{XBusypeopleWorkspace: r.Workspace(), Q: words}
	err := paging.Fetch(ctx, opts,
		func(ctx context.Context, rng string) (paging.Page[api.DocumentsSearchResultOutput], error) {
			params.Range = &rng
			res, err := r.Client().DocumentsSearchGetWithResponse(ctx, &params)
			if err != nil {
				return paging.Page[api.DocumentsSearchResultOutput]{}, err
			}
			return paging.Page[api.DocumentsSearchResultOutput]{
				Items:        paging.Body(res.JSON200, res.JSON206).List,
				ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
			}, nil
		},
		func(d api.DocumentsSearchResultOutput) error {
			if d.Profile == api.DocumentsSearchResultOutputProfilePage {
				list = append(list, d)
			}
			return nil
		})
	return &list, err
}

// text is what bp search found, as Markdown: a section per kind
// searched.
func text(loc i18n.Locale, words string, f found) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", loc.Get("Search: %s", words))
	if f.Tasks != nil {
		f.tasksText(&b, loc)
	}
	if f.Docs != nil {
		f.docsText(&b, loc)
	}
	if f.Messages != nil {
		f.messagesText(&b, loc)
	}
	return b.String()
}

func (f found) tasksText(b *strings.Builder, loc i18n.Locale) {
	list := *f.Tasks
	fmt.Fprintf(b, "\n## %s\n\n", loc.GetN("%d task", "%d tasks", len(list), len(list)))
	for _, t := range list {
		done := ""
		if t.CompletedAt != nil {
			done = " · " + loc.Get("done")
		}
		fmt.Fprintf(b, "- #%d %s · %s%s\n", t.Number, t.Name, t.Project.Slug, done)
		if t.Excerpt != nil && *t.Excerpt != "" {
			fmt.Fprintf(b, "  %s\n", excerpt(f.excerpts[*t.Excerpt]))
		}
	}
}

func (f found) docsText(b *strings.Builder, loc i18n.Locale) {
	list := *f.Docs
	fmt.Fprintf(b, "\n## %s\n\n", loc.GetN("%d page", "%d pages", len(list), len(list)))
	for _, d := range list {
		name := d.Name
		if name == "" {
			name = loc.Get("Untitled page")
		}
		fmt.Fprintf(b, "- %s · `%s`\n", name, d.Id)
		if d.Excerpt != "" {
			fmt.Fprintf(b, "  %s\n", excerpt(f.excerpts[d.Excerpt]))
		}
	}
}

func (f found) messagesText(b *strings.Builder, loc i18n.Locale) {
	list := *f.Messages
	fmt.Fprintf(b, "\n## %s\n\n", loc.GetN("%d message", "%d messages", len(list), len(list)))
	for _, m := range list {
		fmt.Fprintf(b, "- %s · %s · %s\n", chatName(loc, m), f.author(loc, m),
			m.CreatedAt.Local().Format("2006-01-02 15:04"))
		fmt.Fprintf(b, "  %s\n", f.body(loc, m))
	}
}

// excerpt is an excerpt on one line, as text: the Markdown it may
// hold cut anywhere is escaped, and its words found are in bold.
func excerpt(s string) string {
	s = markdownEscaper.Replace(strings.Join(strings.Fields(s), " "))
	return strings.NewReplacer(markStart, "**", markEnd, "**").Replace(s)
}

// markdownEscaper escapes what Markdown reads as syntax.
var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "]", `\]`, "(", `\(`, ")", `\)`,
	"#", `\#`, "<", `\<`, ">", `\>`, "~", `\~`, "|", `\|`, "!", `\!`, "=", `\=`,
)

func chatName(loc i18n.Locale, m api.ChatsSearchResultOutput) string {
	if m.ChatName != nil && *m.ChatName != "" {
		return "#" + *m.ChatName
	}
	return loc.Get("a chat")
}

func (f found) author(loc i18n.Locale, m api.ChatsSearchResultOutput) string {
	if m.Author == nil {
		return loc.Get("BusyPeople")
	}
	if name, ok := f.names[*m.Author]; ok {
		return name
	}
	return loc.Get("Former member")
}

// body is the first line of a message's text, its words found in bold
// when the server marks them.
func (f found) body(loc i18n.Locale, m api.ChatsSearchResultOutput) string {
	if m.Body == nil {
		return loc.Get("(encrypted)")
	}
	return excerpt(f.firstLine(loc, m))
}

// text is the text of a message, with the names of the members it
// mentions.
func (f found) text(loc i18n.Locale, m api.ChatsSearchResultOutput) string {
	if m.Body == nil {
		return loc.Get("(encrypted)")
	}
	return refs.MentionNames(*m.Body, f.names)
}

// firstLine is the first line of a message's text.
func (f found) firstLine(loc i18n.Locale, m api.ChatsSearchResultOutput) string {
	line, _, _ := strings.Cut(strings.TrimSpace(f.text(loc, m)), "\n")
	return line
}
